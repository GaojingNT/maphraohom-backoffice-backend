package product_module

import (
	"testing"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func dec(s string) *decimal.Decimal {
	d := decimal.RequireFromString(s)
	return &d
}


func errFields(dto SaveProduct) map[string]bool {
	_, errs := normalizeSave(dto)
	out := map[string]bool{}
	for _, e := range errs {
		out[e.FailedField] = true
	}
	return out
}

func TestNormalizeSaveCoconutWaterNeedsLiters(t *testing.T) {
	dto := SaveProduct{Name: "  น้ำมะพร้าว   250 ml ", Unit: "ขวด", BillScope: "all", ReportGroup: models.ReportGroupCoconutWater}
	if f := errFields(dto); !f["litersPerUnit"] {
		t.Errorf("coconut water without litres should fail: %v", f)
	}
	dto.LitersPerUnit = dec("0.25")
	product, errs := normalizeSave(dto)
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if product.Name != "น้ำมะพร้าว 250 ml" || product.LitersPerUnit == nil || !product.LitersPerUnit.Equal(*dec("0.25")) {
		t.Errorf("product = %+v", product)
	}
}

func TestNormalizeSaveCoconutMeatMustBeKg(t *testing.T) {
	dto := SaveProduct{Name: "เนื้อใหม่", Unit: "ถุง", BillScope: "all", ReportGroup: models.ReportGroupCoconutMeat}
	if f := errFields(dto); !f["unit"] {
		t.Errorf("coconut meat in bags should fail: %v", f)
	}
	dto.Unit = "กก"
	product, errs := normalizeSave(dto)
	if len(errs) != 0 || product.Unit != "กก." {
		t.Errorf("กก should be accepted and normalised to กก.: unit=%q errs=%v", product.Unit, errs)
	}
}

func TestNormalizeSaveRejectsBadValues(t *testing.T) {
	bad := SaveProduct{Name: "x", Unit: "ขวด", BillScope: "nope", ReportGroup: "nope", LitersPerUnit: dec("-1")}
	f := errFields(bad)
	for _, want := range []string{"billScope", "reportGroup", "litersPerUnit"} {
		if !f[want] {
			t.Errorf("expected an error on %s: %v", want, f)
		}
	}
	if !errFields(SaveProduct{Name: "x", Unit: "ขวด", BillScope: "all", ReportGroup: "other", LitersPerUnit: dec("0.0001")})["litersPerUnit"] {
		t.Error("more than 3 decimals should fail")
	}
	// Zero litres on a non-water product just means "not measured".
	product, errs := normalizeSave(SaveProduct{Name: "ค่าส่ง", Unit: "ครั้ง", BillScope: "payment", ReportGroup: "other", LitersPerUnit: dec("0")})
	if len(errs) != 0 || product.LitersPerUnit != nil {
		t.Errorf("zero litres should clear it: %+v %v", product.LitersPerUnit, errs)
	}
}
