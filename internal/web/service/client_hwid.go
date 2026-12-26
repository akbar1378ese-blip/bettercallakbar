package service

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type HwidRequest struct {
	Hwid        string
	UserAgent   string
	DeviceOS    string
	OsVersion   string
	DeviceModel string
}

type ClientHwidInfo struct {
	Id          int    `json:"id"`
	FirstSeen   int64  `json:"firstSeen"`
	LastSeen    int64  `json:"lastSeen"`
	UserAgent   string `json:"userAgent"`
	DeviceOS    string `json:"deviceOs"`
	OsVersion   string `json:"osVersion"`
	DeviceModel string `json:"deviceModel"`
	Fingerprint string `json:"fingerprint"`
}

const minHwidLength = 6

func hashHwid(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func shortHwidFingerprint(hash string) string {
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12]
}

func trimHwidMeta(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 512 {
		return string(r[:512])
	}
	return s
}

func normalizeHwidRequest(req HwidRequest) HwidRequest {
	return HwidRequest{
		Hwid:        strings.TrimSpace(req.Hwid),
		UserAgent:   trimHwidMeta(req.UserAgent),
		DeviceOS:    trimHwidMeta(req.DeviceOS),
		OsVersion:   trimHwidMeta(req.OsVersion),
		DeviceModel: trimHwidMeta(req.DeviceModel),
	}
}

// RecordClientHwid stores/updates device metadata for a subscription.
// It is best-effort and never blocks subscription delivery.
func (s *ClientService) RecordClientHwid(subID string, req HwidRequest) {
	subID = strings.TrimSpace(subID)
	req = normalizeHwidRequest(req)
	if subID == "" || len(req.Hwid) < minHwidLength {
		return
	}
	db := database.GetDB()
	now := time.Now().UnixMilli()
	row := model.ClientHwid{
		SubID:       subID,
		HwidHash:    hashHwid(req.Hwid),
		FirstSeen:   now,
		LastSeen:    now,
		UserAgent:   req.UserAgent,
		DeviceOS:    req.DeviceOS,
		OsVersion:   req.OsVersion,
		DeviceModel: req.DeviceModel,
	}
	_ = db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "sub_id"}, {Name: "hwid_hash"}},
		DoUpdates: clause.Assignments(map[string]any{
			"last_seen":    now,
			"user_agent":   req.UserAgent,
			"device_os":    req.DeviceOS,
			"os_version":   req.OsVersion,
			"device_model": req.DeviceModel,
		}),
	}).Create(&row).Error
}

func (s *ClientService) ListClientHwidsByEmail(email string) ([]ClientHwidInfo, error) {
	db := database.GetDB()
	var rec model.ClientRecord
	if err := db.Where("email = ?", strings.TrimSpace(email)).First(&rec).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return []ClientHwidInfo{}, nil
		}
		return nil, err
	}
	if strings.TrimSpace(rec.SubID) == "" {
		return []ClientHwidInfo{}, nil
	}
	var rows []model.ClientHwid
	if err := db.Where("sub_id = ?", rec.SubID).Order("last_seen desc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]ClientHwidInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, ClientHwidInfo{
			Id:          r.Id,
			FirstSeen:   r.FirstSeen,
			LastSeen:    r.LastSeen,
			UserAgent:   r.UserAgent,
			DeviceOS:    r.DeviceOS,
			OsVersion:   r.OsVersion,
			DeviceModel: r.DeviceModel,
			Fingerprint: shortHwidFingerprint(r.HwidHash),
		})
	}
	return out, nil
}
