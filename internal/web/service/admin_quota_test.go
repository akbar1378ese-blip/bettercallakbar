package service

import (
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestFreeAllocatableQuotaMatchesHeaderExample(t *testing.T) {
	gb := int64(1024 * 1024 * 1024)
	used := int64(59.63 * float64(gb))
	allocated := 80 * gb
	cases := []struct {
		name       string
		dataLimit  int64
		used       int64
		allocated  int64
		liveUsed   int64
		wantRemain int64
	}{
		{name: "screenshot example", dataLimit: 101 * gb, used: used, allocated: allocated, liveUsed: used, wantRemain: 21 * gb},
		{name: "active usage does not shrink pool", dataLimit: 1000, used: 50, allocated: 100, liveUsed: 50, wantRemain: 900},
		{name: "deleted orphan usage shrinks pool", dataLimit: 1000, used: 100, allocated: 100, liveUsed: 40, wantRemain: 840},
		{name: "legacy ledger without live usage", dataLimit: 1000, used: 350, allocated: 0, liveUsed: 0, wantRemain: 650},
		{name: "never negative", dataLimit: 100, used: 500, allocated: 80, liveUsed: 10, wantRemain: 0},
		{name: "unlimited admin", dataLimit: 0, used: 50, allocated: 100, liveUsed: 50, wantRemain: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := freeAllocatableQuota(tc.dataLimit, tc.used, tc.allocated, tc.liveUsed)
			if got != tc.wantRemain {
				t.Fatalf("freeAllocatableQuota() = %d, want %d", got, tc.wantRemain)
			}
		})
	}
}

func TestComputeAdminQuotaUsesSamePoolAsClientSummary(t *testing.T) {
	if err := database.InitDB(filepath.Join(t.TempDir(), "x-ui.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })
	db := database.GetDB()

	gb := int64(1024 * 1024 * 1024)
	reseller := model.User{Username: "quota-reseller", Password: "hash", Status: model.AdminStatusActive, DataLimit: 101 * gb, UsedBytes: int64(64.63 * float64(gb))}
	if err := db.Create(&reseller).Error; err != nil {
		t.Fatalf("create reseller: %v", err)
	}
	clients := []model.ClientRecord{
		{Email: "quota-a", OwnerAdminId: reseller.Id, TotalGB: 10 * gb},
		{Email: "quota-b", OwnerAdminId: reseller.Id, TotalGB: 70 * gb},
		{Email: "quota-deleted-orphan-usage", OwnerAdminId: reseller.Id, TotalGB: 0},
	}
	for i := range clients {
		if err := db.Create(&clients[i]).Error; err != nil {
			t.Fatalf("create client: %v", err)
		}
	}
	traffics := []xray.ClientTraffic{
		{Email: "quota-a", Up: int64(4.80 * float64(gb)), Down: int64(5.03 * float64(gb))},
		{Email: "quota-b", Up: 20 * gb, Down: int64(29.80 * float64(gb))},
		{Email: "quota-deleted-orphan-usage", Up: 5 * gb, Down: 0},
	}
	totalLive := int64(0)
	for i := range traffics {
		totalLive += traffics[i].Up + traffics[i].Down
	}
	if totalLive != int64(64.63*float64(gb)) {
		t.Fatalf("fixture live usage = %d, want %d", totalLive, int64(64.63*float64(gb)))
	}
	for i := range traffics {
		if err := db.Create(&traffics[i]).Error; err != nil {
			t.Fatalf("create traffic: %v", err)
		}
	}

	quota, err := ComputeAdminQuota(db, reseller.Id)
	if err != nil {
		t.Fatalf("ComputeAdminQuota: %v", err)
	}
	if quota.AllocatedBytes != 80*gb {
		t.Fatalf("AllocatedBytes = %d, want %d", quota.AllocatedBytes, 80*gb)
	}
	if quota.RemainingBytes != 16*gb {
		t.Fatalf("RemainingBytes = %d, want %d", quota.RemainingBytes, 16*gb)
	}
	if quota.Unlimited {
		t.Fatal("limited admin must not be reported as unlimited")
	}

	summary := ClientsSummary{}
	applyAdminTrafficQuota(&summary, quota.DataLimit, quota.UsedBytes, quota.AllocatedBytes, quota.ActiveLiveUsedBytes)
	if summary.TrafficRemaining != quota.RemainingBytes {
		t.Fatalf("summary remaining %d != quota remaining %d", summary.TrafficRemaining, quota.RemainingBytes)
	}
}
