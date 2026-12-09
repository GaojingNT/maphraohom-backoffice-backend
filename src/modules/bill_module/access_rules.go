package bill_module

import (
	"context"

	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
)

// DeletedFilterOnly is the GET /bills?deleted= value that lists cancelled
// bills instead of live ones (bill:view_deleted only).
const DeletedFilterOnly = "only"

// applyCreateFieldRules overwrites the fields of a new bill the user may not
// choose (agents): without bill.type:update the bill is a receipt; without
// bill.store:update it's issued for the user's own store; without
// bill.platform:update it has no platform. Returns ErrNoStoreAssigned when
// the store must come from the user but they don't belong to exactly one.
func applyCreateFieldRules(dto *dtos.CreateBill, a *access.Access) error {
	if !a.Can(models.PermBillTypeUpdate) {
		dto.Type = models.BillTypeReceipt
	}
	if !a.Can(models.PermBillStoreUpdate) {
		if a.StoreID == nil {
			return exception.ErrNoStoreAssigned
		}
		dto.StoreID = *a.StoreID
	}
	if !a.Can(models.PermBillPlatformEdit) {
		dto.PlatformTypeID = nil
	}
	if !a.Can(models.PermBillFulfillment) {
		dto.Fulfillment = dtos.Fulfillment{}
	}
	return nil
}

// applyUpdateFieldRules keeps the bill's current values for the fields the
// user may not change — including a platform an admin set on an agent's
// bill, which the agent's edits must not clear.
func applyUpdateFieldRules(dto *dtos.UpdateBill, current models.Bill, a *access.Access) {
	if !a.Can(models.PermBillTypeUpdate) {
		dto.Type = current.Type
	}
	if !a.Can(models.PermBillStoreUpdate) {
		dto.StoreID = current.StoreID
	}
	if !a.Can(models.PermBillPlatformEdit) {
		dto.PlatformTypeID = current.PlatformTypeID
	}
	if !a.Can(models.PermBillFulfillment) {
		dto.Fulfillment = dtos.Fulfillment{
			FulfillmentType:       current.FulfillmentType,
			FulfillmentSupplierID: current.FulfillmentSupplierID,
			SettlesSupplierPeriod: current.SettlesSupplierPeriod,
		}
	}
}

// listScope turns the user's access into GET /bills filters: owner is set
// when they may only see their own bills; createdBy ("issued by") and
// deleted are honoured only with bill.creator:filter / bill:view_deleted.
func listScope(a *access.Access, createdBy int, deleted string) (owner int, creator int, deletedFilter string, ok bool) {
	ownerID, ok := a.Owner(models.PermBillViewAny, models.PermBillViewOwn)
	if !ok {
		return 0, 0, "", false
	}
	if ownerID != nil {
		owner = *ownerID
	}
	if a.Can(models.PermBillCreatorFilt) {
		creator = createdBy
	}
	if a.Can(models.PermBillViewDeleted) && deleted == DeletedFilterOnly {
		deletedFilter = DeletedFilterOnly
	}
	return owner, creator, deletedFilter, true
}

// checkBillEditable returns ErrRecordNotFound unless the bill is live and
// within the user's bill:update scope.
func (s Service) checkBillEditable(ctx context.Context, billID int, a *access.Access) error {
	owner, ok := a.Owner(models.PermBillUpdateAny, models.PermBillUpdateOwn)
	if !ok {
		return exception.ErrRecordNotFound
	}
	return s.billRepository().BillVisible(ctx, billID, owner)
}
