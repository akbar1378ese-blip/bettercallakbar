package job

import (
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/tgbot"
)

/*
BackupNotifyJob sends the panel database backup to the configured Telegram
bot admins. It is scheduled independently from the periodic stats report via
the tgBackupRunTime setting.
*/
type BackupNotifyJob struct {
	tgbotService tgbot.Tgbot
}

func NewBackupNotifyJob() *BackupNotifyJob {
	return new(BackupNotifyJob)
}

func (j *BackupNotifyJob) Run() {
	j.tgbotService.SendBackupToAdmins()
}
