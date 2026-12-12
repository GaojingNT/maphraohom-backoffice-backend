package bill_module

import (
	"testing"

	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
)

func TestValidTaxID(t *testing.T) {
	for in, want := range map[string]bool{"0105561000003": true, "0105561000000": false, "1101500000008": true, "123": false, "010556100000x": false} {
		if got := validTaxID(in); got != want {
			t.Errorf("validTaxID(%q) = %v", in, got)
		}
	}
}

func TestBillParty(t *testing.T) {
	got, errs := billParty(dtos.Party{CustomerCompanyName: " บริษัท ก จำกัด ", CustomerTaxID: "0-1055-61000-00-3", ShipAddress: " 12 อัมพวา "}, models.BillTypeReceipt)
	if len(errs) != 0 || got.TaxID != "0105561000003" || got.CompanyName != "บริษัท ก จำกัด" || got.ShipAddress != "12 อัมพวา" || !got.IsCompany() {
		t.Fatalf("company + ship: %+v %v", got, errs)
	}
	_, errs = billParty(dtos.Party{CustomerTaxID: "0105561000000"}, models.BillTypeReceipt)
	want := map[string]bool{"customerCompanyName": true, "customerTaxId": true}
	if len(errs) != 2 {
		t.Fatalf("bad company: %v", errs)
	}
	for _, e := range errs {
		if !want[e.FailedField] {
			t.Errorf("unexpected %v", e)
		}
	}
	if got, errs = billParty(dtos.Party{ShipAddress: "12 อัมพวา"}, models.BillTypeReceipt); len(errs) != 0 || got.ShipAddress != "" || got.IsCompany() {
		t.Errorf("general customer keeps a ship address: %+v %v", got, errs)
	}
	if got, _ = billParty(dtos.Party{CustomerCompanyName: "x", CustomerTaxID: "0105561000003", ShipAddress: "12 อัมพวา"}, models.BillTypePayment); got.ShipAddress != "" {
		t.Errorf("payment bill keeps ship: %+v", got)
	}
}
