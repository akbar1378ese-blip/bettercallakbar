package panel

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func seedAdjustDataLimitFixtures(t *testing.T) (owner model.User, delegate model.User, unlimited model.User, svc AdminService) {
	t.Helper()
	initAdminRoleTestDB(t)
	db := database.GetDB()

	ownerRoleID, err := svc.ownerRoleID(db)
	mustNoErr(t, err)

	var delegateRole model.AdminRole
	mustNoErr(t, db.Where("owner_role = ?", false).Order("id ASC").First(&delegateRole).Error)

	owner = model.User{Username: "quota-owner", Password: "hash", Status: model.AdminStatusActive, RoleId: ownerRoleID}
	mustNoErr(t, db.Create(&owner).Error)
	delegate = model.User{Username: "quota-reseller", Password: "hash", Status: model.AdminStatusActive, RoleId: delegateRole.Id, DataLimit: 100 * 1024 * 1024 * 1024}
	mustNoErr(t, db.Create(&delegate).Error)
	unlimited = model.User{Username: "quota-unlimited", Password: "hash", Status: model.AdminStatusActive, RoleId: delegateRole.Id, DataLimit: 0}
	mustNoErr(t, db.Create(&unlimited).Error)
	return owner, delegate, unlimited, svc
}

func TestAdminServiceAdjustDataLimitAddsAndSubtractsVolume(t *testing.T) {
	_, delegate, _, svc := seedAdjustDataLimitFixtures(t)
	const gb = int64(1024 * 1024 * 1024)

	view, err := svc.AdjustDataLimit(delegate.Id, 25*gb)
	mustNoErr(t, err)
	mustEqual(t, delegate.Id, view.Id)
	mustEqual(t, 125*gb, view.DataLimit)
	mustEqual(t, 125*gb, view.RemainingBytes)

	view, err = svc.AdjustDataLimit(delegate.Id, -30*gb)
	mustNoErr(t, err)
	mustEqual(t, 95*gb, view.DataLimit)
	mustEqual(t, 95*gb, view.RemainingBytes)
}

func TestAdminServiceAdjustDataLimitRejectsInvalidChanges(t *testing.T) {
	owner, delegate, unlimited, svc := seedAdjustDataLimitFixtures(t)
	const gb = int64(1024 * 1024 * 1024)

	if _, err := svc.AdjustDataLimit(delegate.Id, 0); err == nil {
		t.Fatal("expected zero delta to be rejected")
	}
	if _, err := svc.AdjustDataLimit(delegate.Id, -100*gb); err == nil {
		t.Fatal("expected subtract-to-zero to be rejected")
	}
	if _, err := svc.AdjustDataLimit(delegate.Id, -101*gb); err == nil {
		t.Fatal("expected negative resulting quota to be rejected")
	}
	if _, err := svc.AdjustDataLimit(unlimited.Id, 10*gb); err == nil {
		t.Fatal("expected unlimited admin adjustment to be rejected")
	}
	if _, err := svc.AdjustDataLimit(owner.Id, 10*gb); err == nil {
		t.Fatal("expected owner quota adjustment to be rejected")
	}
	if _, err := svc.AdjustDataLimit(delegate.Id, 1<<51); err == nil {
		t.Fatal("expected out-of-range delta to be rejected")
	}

	var stored model.User
	mustNoErr(t, database.GetDB().Where("id = ?", delegate.Id).First(&stored).Error)
	mustEqual(t, 100*gb, stored.DataLimit)
	mustEqual(t, int64(0), delegate.UsedBytes)
}
