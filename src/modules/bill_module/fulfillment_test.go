package bill_module

import (
	"context"
	"testing"

	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/responses"
)

func strPtr(s string) *string { return &s }

// supplier 9 exists; anything else doesn't.
func fakeSuppliers(_ context.Context, id int) (bool, error) { return id == 9, nil }


func errFieldSet(t *testing.T, billType string, customerID *int, f dtos.Fulfillment) (map[string]bool, dtos.Fulfillment) {
	t.Helper()
	errs, err := checkFulfillment(context.Background(), billType, customerID, &f, fakeSuppliers)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, e := range errs {
		out[e.FailedField] = true
	}
	return out, f
}

func TestCheckFulfillmentReceipt(t *testing.T) {
	if e, _ := errFieldSet(t, models.BillTypeReceipt, nil, dtos.Fulfillment{}); !e["fulfillmentType"] {
		t.Error("receipt without a channel should fail")
	}
	e, f := errFieldSet(t, models.BillTypeReceipt, nil, dtos.Fulfillment{FulfillmentType: strPtr("stock"), FulfillmentSupplierID: intPtr(9), SettlesSupplierPeriod: strPtr("2026-12")})
	if len(e) != 0 || f.FulfillmentSupplierID != nil || f.SettlesSupplierPeriod != nil {
		t.Errorf("stock should clear supplier and period: errs=%v f=%+v", e, f)
	}
	if e, _ := errFieldSet(t, models.BillTypeReceipt, nil, dtos.Fulfillment{FulfillmentType: strPtr("supplier")}); !e["fulfillmentSupplierId"] {
		t.Error("supplier without an id should fail")
	}
	if e, _ := errFieldSet(t, models.BillTypeReceipt, nil, dtos.Fulfillment{FulfillmentType: strPtr("supplier"), FulfillmentSupplierID: intPtr(3)}); !e["fulfillmentSupplierId"] {
		t.Error("a customer who isn't a supplier should fail")
	}
	if e, _ := errFieldSet(t, models.BillTypeReceipt, nil, dtos.Fulfillment{FulfillmentType: strPtr("supplier"), FulfillmentSupplierID: intPtr(9)}); len(e) != 0 {
		t.Errorf("valid supplier: %v", e)
	}
	if e, _ := errFieldSet(t, models.BillTypeReceipt, nil, dtos.Fulfillment{FulfillmentType: strPtr("truck")}); !e["fulfillmentType"] {
		t.Error("unknown channel should fail")
	}
}

func TestCheckFulfillmentPayment(t *testing.T) {
	e, f := errFieldSet(t, models.BillTypePayment, intPtr(9), dtos.Fulfillment{FulfillmentType: strPtr("stock"), FulfillmentSupplierID: intPtr(9)})
	if len(e) != 0 || f.FulfillmentType != nil || f.FulfillmentSupplierID != nil {
		t.Errorf("payment bills carry no channel: %v %+v", e, f)
	}
	if e, _ := errFieldSet(t, models.BillTypePayment, intPtr(9), dtos.Fulfillment{SettlesSupplierPeriod: strPtr("2026-12")}); len(e) != 0 {
		t.Errorf("payment to a supplier linked to a month: %v", e)
	}
	if e, _ := errFieldSet(t, models.BillTypePayment, intPtr(3), dtos.Fulfillment{SettlesSupplierPeriod: strPtr("2026-12")}); !e["settlesSupplierPeriod"] {
		t.Error("linking a payment to a non-supplier should fail")
	}
	if e, _ := errFieldSet(t, models.BillTypePayment, nil, dtos.Fulfillment{SettlesSupplierPeriod: strPtr("2026-12")}); !e["settlesSupplierPeriod"] {
		t.Error("linking needs a picked customer")
	}
	if e, _ := errFieldSet(t, models.BillTypePayment, intPtr(9), dtos.Fulfillment{SettlesSupplierPeriod: strPtr("2026-13")}); !e["settlesSupplierPeriod"] {
		t.Error("bad month should fail")
	}
	if _, f := errFieldSet(t, models.BillTypePayment, intPtr(9), dtos.Fulfillment{SettlesSupplierPeriod: strPtr("")}); f.SettlesSupplierPeriod != nil {
		t.Error("empty period clears the link")
	}
}

func TestFieldRulesHideFulfillmentFromAgents(t *testing.T) {
	dto := &dtos.CreateBill{Fulfillment: dtos.Fulfillment{FulfillmentType: strPtr("supplier"), FulfillmentSupplierID: intPtr(9)}}
	if err := applyCreateFieldRules(dto, agentAccess(intPtr(5))); err != nil {
		t.Fatal(err)
	}
	if dto.FulfillmentType != nil || dto.FulfillmentSupplierID != nil {
		t.Errorf("agent create must not set a channel: %+v", dto.Fulfillment)
	}

	current := models.Bill{Type: models.BillTypeReceipt, StoreID: 5, FulfillmentType: strPtr("stock")}
	upd := &dtos.UpdateBill{Fulfillment: dtos.Fulfillment{FulfillmentType: strPtr("supplier"), FulfillmentSupplierID: intPtr(9)}}
	applyUpdateFieldRules(upd, current, agentAccess(intPtr(5)))
	if upd.FulfillmentType == nil || *upd.FulfillmentType != "stock" || upd.FulfillmentSupplierID != nil {
		t.Errorf("agent edit must keep the admin's channel: %+v", upd.Fulfillment)
	}

	detail := &responses.BillDetailResponse{FulfillmentType: strPtr("stock"), SettlesSupplierPeriod: strPtr("2026-12")}
	HideFulfillmentDetail(agentAccess(nil), detail)
	if detail.FulfillmentType != nil || detail.SettlesSupplierPeriod != nil {
		t.Errorf("agent detail leaks fulfillment: %+v", detail)
	}
	list := []responses.BillListItem{{FulfillmentType: strPtr("supplier"), FulfillmentSupplier: &responses.BillCounterpartyRef{ID: 9, Name: "เจ๊"}}}
	HideFulfillmentList(agentAccess(nil), list)
	if list[0].FulfillmentType != nil || list[0].FulfillmentSupplier != nil {
		t.Errorf("agent list leaks fulfillment: %+v", list[0])
	}
	adminDetail := &responses.BillDetailResponse{FulfillmentType: strPtr("stock")}
	HideFulfillmentDetail(adminAccess(), adminDetail)
	if adminDetail.FulfillmentType == nil {
		t.Error("admin keeps fulfillment")
	}
}

func TestValidSettleKeyFitsColumn(t *testing.T) {
	// tbl_bills.settles_supplier_period is varchar(22).
	if k := "2026-12-05..2026-12-20"; len(k) > 22 || !validSettleKey(k) {
		t.Errorf("range key %q (len %d) must fit the column", k, len(k))
	}
}

func TestValidSettleKey(t *testing.T) {
	for v, want := range map[string]bool{
		"2026-12": true, "2026-12-05..2026-12-20": true, "2026-12-05..2026-12-05": true,
		"2026-13": false, "2026-12-20..2026-12-05": false, "2026-12-05": false, "2026-12-05..": false, "2026-02-30..2026-03-01": false,
	} {
		if got := validSettleKey(v); got != want {
			t.Errorf("validSettleKey(%q) = %v, want %v", v, got, want)
		}
	}
}
