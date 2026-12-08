package bill_module

import (
	"testing"

	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
)

func intPtr(v int) *int { return &v }

func agentAccess(storeID *int) *access.Access {
	return access.New(7, models.RoleAgent, storeID, models.AgentPermissions...)
}

func adminAccess() *access.Access {
	return access.New(1, models.RoleAdmin, nil, models.AllPermissions...)
}

func TestApplyCreateFieldRulesAgent(t *testing.T) {
	dto := &dtos.CreateBill{Type: models.BillTypePayment, StoreID: 99, PlatformTypeID: intPtr(3)}
	if err := applyCreateFieldRules(dto, agentAccess(intPtr(5))); err != nil {
		t.Fatal(err)
	}
	if dto.Type != models.BillTypeReceipt || dto.StoreID != 5 || dto.PlatformTypeID != nil {
		t.Errorf("agent create = type %q store %d platform %v, want receipt/5/nil", dto.Type, dto.StoreID, dto.PlatformTypeID)
	}
}

func TestApplyCreateFieldRulesAgentWithoutStore(t *testing.T) {
	dto := &dtos.CreateBill{}
	if err := applyCreateFieldRules(dto, agentAccess(nil)); err != exception.ErrNoStoreAssigned {
		t.Errorf("err = %v, want ErrNoStoreAssigned", err)
	}
}

func TestApplyCreateFieldRulesAdminKeepsRequest(t *testing.T) {
	dto := &dtos.CreateBill{Type: models.BillTypePayment, StoreID: 99, PlatformTypeID: intPtr(3)}
	if err := applyCreateFieldRules(dto, adminAccess()); err != nil {
		t.Fatal(err)
	}
	if dto.Type != models.BillTypePayment || dto.StoreID != 99 || dto.PlatformTypeID == nil {
		t.Errorf("admin create changed = %+v", dto)
	}
}

func TestApplyUpdateFieldRulesAgentKeepsAdminPlatform(t *testing.T) {
	current := models.Bill{Type: models.BillTypeReceipt, StoreID: 5, PlatformTypeID: intPtr(4)}
	dto := &dtos.UpdateBill{Type: models.BillTypePayment, StoreID: 99, PlatformTypeID: nil}
	applyUpdateFieldRules(dto, current, agentAccess(intPtr(5)))
	if dto.Type != models.BillTypeReceipt || dto.StoreID != 5 || dto.PlatformTypeID == nil || *dto.PlatformTypeID != 4 {
		t.Errorf("agent update = %+v, want bill's own type/store/platform", dto)
	}
}

func TestListScope(t *testing.T) {
	owner, creator, deleted, ok := listScope(agentAccess(intPtr(5)), 3, DeletedFilterOnly)
	if !ok || owner != 7 || creator != 0 || deleted != "" {
		t.Errorf("agent scope = owner %d creator %d deleted %q ok %v", owner, creator, deleted, ok)
	}

	owner, creator, deleted, ok = listScope(adminAccess(), 3, DeletedFilterOnly)
	if !ok || owner != 0 || creator != 3 || deleted != DeletedFilterOnly {
		t.Errorf("admin scope = owner %d creator %d deleted %q ok %v", owner, creator, deleted, ok)
	}

	if _, _, _, ok := listScope(access.New(9, "", nil), 0, ""); ok {
		t.Error("no permissions should be refused")
	}
}
