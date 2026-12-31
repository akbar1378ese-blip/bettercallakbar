package job

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/sub"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/tgbot"
)

const expiredDepletedCleanupAfter = 5 * 24 * time.Hour

// ClientCleanupJob marks expired/depleted clients and deletes them only after
// they have remained in that bad state for 5 days. The marker timestamp is set
// when the panel first detects the bad state, so restored old backups do not
// cause immediate deletion.
type ClientCleanupJob struct {
	settingService service.SettingService
	clientService  service.ClientService
	inboundService service.InboundService
	tgService      tgbot.Tgbot
	xrayService    service.XrayService
}

func NewClientCleanupJob() *ClientCleanupJob {
	return &ClientCleanupJob{}
}

func shouldRunClientCleanup(enabled bool, err error) bool {
	return err == nil && enabled
}

func (j *ClientCleanupJob) Run() {
	enabled, enabledErr := j.settingService.GetClientCleanupEnabled()
	if !shouldRunClientCleanup(enabled, enabledErr) {
		if enabledErr != nil {
			logger.Warning("client cleanup: read enabled setting failed:", enabledErr)
			return
		}
		/* Keep pending markers from aging while auto-cleanup is disabled so
		   re-enabling starts a fresh 5-day grace period. */
		if err := database.GetDB().Model(&model.ClientRecord{}).
			Where("bad_state_since <> 0").
			Update("bad_state_since", 0).Error; err != nil {
			logger.Warning("client cleanup: clear disabled markers failed:", err)
		}
		return
	}

	now := time.Now()
	nowMs := now.UnixMilli()
	cutoff := now.Add(-expiredDepletedCleanupAfter).UnixMilli()

	db := database.GetDB()

	type row struct {
		model.ClientRecord
		Up    int64 `gorm:"column:traffic_up"`
		Down  int64 `gorm:"column:traffic_down"`
		Total int64 `gorm:"column:traffic_total"`
	}
	var rows []row
	// Source traffic from client_traffics (same source used by depletion logic).
	// LEFT JOIN so clients with no traffic rows are still evaluated by expiry.
	err := db.Table("clients").
		Select("clients.*, COALESCE(SUM(client_traffics.up),0) AS traffic_up, COALESCE(SUM(client_traffics.down),0) AS traffic_down, COALESCE(MAX(client_traffics.total),0) AS traffic_total").
		Joins("LEFT JOIN client_traffics ON client_traffics.email = clients.email").
		Group("clients.id").
		Scan(&rows).Error
	if err != nil {
		logger.Warning("client cleanup: load clients failed:", err)
		return
	}

	toDelete := make([]row, 0)
	clearIDs := make([]int, 0)
	markIDs := make([]int, 0)

	for _, r := range rows {
		// Auto-renew/reset clients are managed by reset logic, not cleanup.
		if r.Reset != 0 {
			if r.BadStateSince != 0 {
				clearIDs = append(clearIDs, r.Id)
			}
			continue
		}

		expiredByTime := r.ExpiryTime > 0 && r.ExpiryTime <= nowMs
		// Prefer client_traffics total when present; fall back to clients.total_gb.
		total := r.Total
		if total <= 0 && r.TotalGB > 0 {
			total = r.TotalGB
		}
		used := r.Up + r.Down
		depletedByVolume := total > 0 && used >= total
		bad := expiredByTime || depletedByVolume

		if !bad {
			if r.BadStateSince != 0 {
				clearIDs = append(clearIDs, r.Id)
			}
			continue
		}

		if r.BadStateSince == 0 {
			markIDs = append(markIDs, r.Id)
			continue
		}

		if r.BadStateSince <= cutoff {
			toDelete = append(toDelete, r)
		}
	}

	if len(markIDs) > 0 {
		if err := db.Model(&model.ClientRecord{}).Where("id IN ?", markIDs).Update("bad_state_since", nowMs).Error; err != nil {
			logger.Warning("client cleanup: mark bad-state clients failed:", err)
		} else {
			logger.Infof("client cleanup: marked %d expired/depleted client(s) for deletion in %v", len(markIDs), expiredDepletedCleanupAfter)
		}
	}
	if len(clearIDs) > 0 {
		if err := db.Model(&model.ClientRecord{}).Where("id IN ?", clearIDs).Update("bad_state_since", 0).Error; err != nil {
			logger.Warning("client cleanup: clear recovered clients failed:", err)
		}
	}

	if len(toDelete) == 0 {
		return
	}

	// Stable order for predictable logs/messages.
	sort.Slice(toDelete, func(i, j int) bool { return toDelete[i].Email < toDelete[j].Email })

	needRestart := false
	for _, r := range toDelete {
		if j.deleteAndNotify(r, now) {
			needRestart = true
		}
	}
	if needRestart {
		j.xrayService.SetToNeedRestart()
	}
}

func (j *ClientCleanupJob) deleteAndNotify(r struct {
	model.ClientRecord
	Up    int64 `gorm:"column:traffic_up"`
	Down  int64 `gorm:"column:traffic_down"`
	Total int64 `gorm:"column:traffic_total"`
}, now time.Time) bool {
	client := r.ClientRecord
	used := r.Up + r.Down
	total := r.Total
	if total <= 0 && client.TotalGB > 0 {
		total = client.TotalGB
	}

	reason := "منقضی‌شده/تمام‌شده"
	nowMs := now.UnixMilli()
	if client.ExpiryTime > 0 && client.ExpiryTime <= nowMs {
		reason = "منقضی شده (زمان)"
	}
	if total > 0 && used >= total {
		if reason == "منقضی شده (زمان)" {
			reason = "منقضی شده (زمان + حجم)"
		} else {
			reason = "تمام شده (حجم)"
		}
	}

	subLink := j.buildSubLink(client.SubID)
	inbounds := j.clientInboundLabels(client.Id)

	details := j.formatDetails(client, used, total, reason, subLink, inbounds, now)

	// Notify before delete so details are never lost.
	j.tgService.SendMsgToTgbotAdmins(details)

	needRestart, err := j.clientService.DeleteByEmail(&j.inboundService, client.Email, false)
	if err != nil {
		logger.Warningf("client cleanup: delete %q failed: %v", client.Email, err)
		fallback := fmt.Sprintf("⚠️ حذف خودکار کلاینت ناموفق بود\nنام/ایمیل: %s\nسبب: %s\nخطا: %v", client.Email, reason, err)
		j.tgService.SendMsgToTgbotAdmins(fallback)
		return false
	}
	logger.Infof("client cleanup: deleted expired/depleted client %q (reason=%s, needRestart=%v)", client.Email, reason, needRestart)
	return needRestart
}

func (j *ClientCleanupJob) clientInboundLabels(clientId int) []string {
	var rows []struct {
		Remark string
		Tag    string
	}
	err := database.GetDB().Table("client_inbounds").
		Select("inbounds.remark, inbounds.tag").
		Joins("JOIN inbounds ON inbounds.id = client_inbounds.inbound_id").
		Where("client_inbounds.client_id = ?", clientId).
		Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		label := strings.TrimSpace(r.Remark)
		if label == "" {
			label = strings.TrimSpace(r.Tag)
		}
		if label != "" {
			out = append(out, label)
		}
	}
	sort.Strings(out)
	return out
}

func (j *ClientCleanupJob) buildSubLink(subID string) string {
	subID = strings.TrimSpace(subID)
	if subID == "" {
		return ""
	}
	scheme := "http"
	if cert, err := j.settingService.GetSubCertFile(); err == nil && strings.TrimSpace(cert) != "" {
		scheme = "https"
	}
	domain, _ := j.settingService.GetSubDomain()
	port, _ := j.settingService.GetSubPort()
	path, _ := j.settingService.GetSubPath()
	if strings.TrimSpace(domain) == "" {
		domain, _ = j.settingService.GetListen()
		if strings.TrimSpace(domain) == "" || domain == "0.0.0.0" || domain == "::" {
			domain = ""
		}
	}
	host := strings.TrimSpace(domain)
	if host == "" {
		return ""
	}
	if port > 0 {
		host = fmt.Sprintf("%s:%d", host, port)
	}
	base := fmt.Sprintf("%s://%s", scheme, host)
	url, err := sub.BuildSubscriptionURL(base, subID)
	if err != nil {
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		if !strings.HasSuffix(path, "/") {
			path = path + "/"
		}
		return strings.TrimRight(base, "/") + path + subID
	}
	return url
}

func (j *ClientCleanupJob) formatDetails(c model.ClientRecord, used, total int64, reason, subLink string, inbounds []string, now time.Time) string {
	var b strings.Builder
	b.WriteString("🧹 حذف خودکار کلاینت منقضی/تمام‌شده\n")
	b.WriteString("این کلاینت بیش از ۵ روز در وضعیت غیرفعال بوده و طبق سیاست پاکسازی خودکار حذف شد.\n\n")
	b.WriteString(fmt.Sprintf("نام/ایمیل: %s\n", c.Email))
	b.WriteString(fmt.Sprintf("سبب حذف: %s\n", reason))
	b.WriteString(fmt.Sprintf("Sub ID: %s\n", valueOrDash(c.SubID)))
	b.WriteString(fmt.Sprintf("UUID: %s\n", valueOrDash(c.UUID)))
	b.WriteString(fmt.Sprintf("Password: %s\n", valueOrDash(c.Password)))
	b.WriteString(fmt.Sprintf("وضعیت فعال: %t\n", c.Enable))
	b.WriteString(fmt.Sprintf("مصرف (بایت): %d / %d\n", used, total))
	b.WriteString(fmt.Sprintf("حجم کل (GB): %d\n", c.TotalGB))
	b.WriteString(fmt.Sprintf("ExpiryTime (ms): %d\n", c.ExpiryTime))
	if c.ExpiryTime > 0 {
		b.WriteString(fmt.Sprintf("تاریخ انقضا: %s\n", time.UnixMilli(c.ExpiryTime).Local().Format("2006-01-02 15:04:05")))
	}
	b.WriteString(fmt.Sprintf("BadStateSince (ms): %d\n", c.BadStateSince))
	if c.BadStateSince > 0 {
		b.WriteString(fmt.Sprintf("اولین تشخیص وضعیت بد: %s\n", time.UnixMilli(c.BadStateSince).Local().Format("2006-01-02 15:04:05")))
	}
	b.WriteString(fmt.Sprintf("زمان حذف: %s\n", now.Local().Format("2006-01-02 15:04:05")))
	b.WriteString(fmt.Sprintf("ایجاد: %s\n", formatUnixMaybeMs(c.CreatedAt)))
	b.WriteString(fmt.Sprintf("آخرین بروزرسانی: %s\n", formatUnixMaybeMs(c.UpdatedAt)))
	b.WriteString(fmt.Sprintf("محدودیت IP: %d\n", c.LimitIP))
	b.WriteString(fmt.Sprintf("TG ID: %d\n", c.TgID))
	b.WriteString(fmt.Sprintf("گروه: %s\n", valueOrDash(c.Group)))
	b.WriteString(fmt.Sprintf("یادداشت: %s\n", valueOrDash(c.Comment)))
	b.WriteString(fmt.Sprintf("Reset: %d\n", c.Reset))
	if len(inbounds) > 0 {
		b.WriteString(fmt.Sprintf("اینباندها: %s\n", strings.Join(inbounds, ", ")))
	} else {
		b.WriteString("اینباندها: -\n")
	}
	b.WriteString(fmt.Sprintf("لینک ساب: %s\n", valueOrDash(subLink)))
	return b.String()
}

func valueOrDash(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "-"
	}
	return v
}

func formatUnixMaybeMs(v int64) string {
	if v <= 0 {
		return "-"
	}
	if v > 100_000_000_000 {
		return time.UnixMilli(v).Local().Format("2006-01-02 15:04:05")
	}
	return time.Unix(v, 0).Local().Format("2006-01-02 15:04:05")
}
