package bill_module

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/responses"
)

// FulfillmentFilterNone is the GET /bills?fulfillment= value for bills
// whose channel isn't set yet.
const FulfillmentFilterNone = "none"

var periodPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// validSettleKey reports whether v is a supplier statement key: a month
// "YYYY-MM" or an inclusive range "YYYY-MM-DD..YYYY-MM-DD" (from ≤ to).
func validSettleKey(v string) bool {
	if periodPattern.MatchString(v) {
		return true
	}
	from, to, ok := strings.Cut(v, "..")
	if !ok {
		return false
	}
	f, err1 := time.Parse(time.DateOnly, from)
	t, err2 := time.Parse(time.DateOnly, to)
	return err1 == nil && err2 == nil && f.Format(time.DateOnly) == from && t.Format(time.DateOnly) == to && !t.Before(f)
}

// validFulfillmentFilter reports whether ?fulfillment= is empty or a known
// value.
func validFulfillmentFilter(v string) bool {
	return v == "" || v == models.FulfillmentStock || v == models.FulfillmentSupplier || v == FulfillmentFilterNone
}

// supplierChecker is the database lookup the fulfillment rules need.
type supplierChecker func(ctx context.Context, id int) (bool, error)

// checkFulfillment validates and normalises the admin-only fulfillment
// fields of a bill body in place (callers without bill.fulfillment:update
// never get here — see applyCreateFieldRules / applyUpdateFieldRules):
//
//   - receipt: the channel is required — "stock" (supplier cleared) or
//     "supplier" with an existing supplier customer; no payment link;
//   - payment: no channel; an optional "YYYY-MM" link to the supplier month
//     it pays, which needs the bill's customer to be a supplier.
func checkFulfillment(ctx context.Context, billType string, customerID *int, f *dtos.Fulfillment, isSupplier supplierChecker) ([]exception.ParameterError, error) {
	var errs []exception.ParameterError

	if billType != models.BillTypeReceipt {
		f.FulfillmentType, f.FulfillmentSupplierID = nil, nil
		if f.SettlesSupplierPeriod == nil || *f.SettlesSupplierPeriod == "" {
			f.SettlesSupplierPeriod = nil
			return nil, nil
		}
		if !validSettleKey(*f.SettlesSupplierPeriod) {
			return []exception.ParameterError{{FailedField: "settlesSupplierPeriod", Tag: "YYYY-MM|YYYY-MM-DD..YYYY-MM-DD", Value: *f.SettlesSupplierPeriod}}, nil
		}
		if customerID == nil {
			return []exception.ParameterError{{FailedField: "settlesSupplierPeriod", Tag: "requires_supplier_customer", Value: *f.SettlesSupplierPeriod}}, nil
		}
		ok, err := isSupplier(ctx, *customerID)
		if err != nil {
			return nil, err
		}
		if !ok {
			errs = append(errs, exception.ParameterError{FailedField: "settlesSupplierPeriod", Tag: "requires_supplier_customer", Value: fmt.Sprintf("%d", *customerID)})
		}
		return errs, nil
	}

	f.SettlesSupplierPeriod = nil
	switch {
	case f.FulfillmentType == nil || *f.FulfillmentType == "":
		errs = append(errs, exception.ParameterError{FailedField: "fulfillmentType", Tag: "required", Value: ""})
	case *f.FulfillmentType == models.FulfillmentStock:
		f.FulfillmentSupplierID = nil
	case *f.FulfillmentType == models.FulfillmentSupplier:
		if f.FulfillmentSupplierID == nil {
			errs = append(errs, exception.ParameterError{FailedField: "fulfillmentSupplierId", Tag: "required", Value: ""})
			break
		}
		ok, err := isSupplier(ctx, *f.FulfillmentSupplierID)
		if err != nil {
			return nil, err
		}
		if !ok {
			errs = append(errs, exception.ParameterError{FailedField: "fulfillmentSupplierId", Tag: "supplier", Value: fmt.Sprintf("%d", *f.FulfillmentSupplierID)})
		}
	default:
		errs = append(errs, exception.ParameterError{FailedField: "fulfillmentType", Tag: "oneof=stock supplier", Value: *f.FulfillmentType})
	}
	return errs, nil
}

// fulfillmentFor runs checkFulfillment for users allowed to set it; for
// everyone else the fields were already decided by the field rules.
func (s Service) fulfillmentFor(ctx context.Context, a *access.Access, billType string, customerID *int, f *dtos.Fulfillment) ([]exception.ParameterError, error) {
	if !a.Can(models.PermBillFulfillment) {
		return nil, nil
	}
	return checkFulfillment(ctx, billType, customerID, f, s.billRepository().SupplierExists)
}

// HideFulfillmentDetail / HideFulfillmentList strip the fulfillment fields
// from responses for users without bill.fulfillment:update (agents never
// see anything about stock or suppliers).
func HideFulfillmentDetail(a *access.Access, r *responses.BillDetailResponse) {
	if r == nil || a.Can(models.PermBillFulfillment) {
		return
	}
	r.FulfillmentType, r.FulfillmentSupplier, r.SettlesSupplierPeriod = nil, nil, nil
}

func HideFulfillmentList(a *access.Access, items []responses.BillListItem) {
	if a.Can(models.PermBillFulfillment) {
		return
	}
	for i := range items {
		items[i].FulfillmentType, items[i].FulfillmentSupplier = nil, nil
	}
}
