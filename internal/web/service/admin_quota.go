package service

import (
	"errors"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/gorm"
)

const MaxAdminDataLimitBytes int64 = 1 << 50

type AdminQuota struct {
	AdminID                int   `json:"adminId"`
	DataLimit              int64 `json:"dataLimit"`
	UsedBytes              int64 `json:"usedBytes"`
	AllocatedBytes         int64 `json:"allocatedBytes"`
	ActiveLiveUsedBytes    int64 `json:"activeLiveUsedBytes"`
	DeletedOrphanUsedBytes int64 `json:"deletedOrphanUsedBytes"`
	RemainingBytes         int64 `json:"remainingBytes"`
	Unlimited              bool  `json:"unlimited"`
}

func freeAllocatableQuota(dataLimit, usedBytes, allocatedBytes, activeLiveUsedBytes int64) int64 {
	if dataLimit <= 0 {
		return 0
	}
	if usedBytes < 0 {
		usedBytes = 0
	}
	if allocatedBytes < 0 {
		allocatedBytes = 0
	}
	if activeLiveUsedBytes < 0 {
		activeLiveUsedBytes = 0
	}
	deletedOrphanUsed := usedBytes - activeLiveUsedBytes
	if deletedOrphanUsed < 0 {
		deletedOrphanUsed = 0
	}
	remaining := dataLimit - deletedOrphanUsed - allocatedBytes
	if remaining < 0 {
		remaining = 0
	}
	return remaining
}

func ComputeAdminQuota(db *gorm.DB, adminID int) (AdminQuota, error) {
	if db == nil {
		return AdminQuota{}, errors.New("database is not initialized")
	}
	if adminID <= 0 {
		return AdminQuota{}, errors.New("invalid admin id")
	}
	var user model.User
	if err := db.Model(&model.User{}).Select("id", "data_limit", "used_bytes").Where("id = ?", adminID).First(&user).Error; err != nil {
		return AdminQuota{}, err
	}
	return computeAdminQuotaForUser(db, &user)
}

func computeAdminQuotaForUser(db *gorm.DB, user *model.User) (AdminQuota, error) {
	quota := AdminQuota{
		AdminID:   user.Id,
		DataLimit: user.DataLimit,
		UsedBytes: user.UsedBytes,
	}
	if quota.UsedBytes < 0 {
		quota.UsedBytes = 0
	}
	if quota.DataLimit <= 0 {
		quota.Unlimited = true
	}

	var allocated int64
	if err := db.Model(&model.ClientRecord{}).
		Where("owner_admin_id = ?", user.Id).
		Select("COALESCE(SUM(total_gb), 0)").
		Scan(&allocated).Error; err != nil {
		return AdminQuota{}, err
	}
	if allocated < 0 {
		allocated = 0
	}
	quota.AllocatedBytes = allocated

	activeLiveUsed, err := adminLiveUsedBytesForOwner(db, user.Id)
	if err != nil {
		return AdminQuota{}, err
	}
	quota.ActiveLiveUsedBytes = activeLiveUsed
	if quota.UsedBytes > activeLiveUsed {
		quota.DeletedOrphanUsedBytes = quota.UsedBytes - activeLiveUsed
	}
	quota.RemainingBytes = freeAllocatableQuota(quota.DataLimit, quota.UsedBytes, quota.AllocatedBytes, quota.ActiveLiveUsedBytes)
	return quota, nil
}
