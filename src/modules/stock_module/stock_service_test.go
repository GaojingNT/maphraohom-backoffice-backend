package stock_module

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestBuildBalances(t *testing.T) {
	meat := []models.Product{
		{BaseModel: models.BaseModel{ID: 1}, Name: "เนื้อพับ"},
		{BaseModel: models.BaseModel{ID: 2}, Name: "เนื้อขูด"},
	}
	totals := map[int]balanceRow{
		1: {ProductID: 1, InKg: dec("50"), AdjustKg: dec("-2.5"), OutKg: dec("30")},
		// product 3 was reclassified out of coconut meat but has history
		3: {ProductID: 3, InKg: dec("5")},
		// product 2 sold from stock with nothing received → negative
	}
	totals[2] = balanceRow{ProductID: 2, OutKg: dec("4")}
	rows := buildBalances(meat, totals, map[int]string{3: "เนื้อเก่า"})
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	by := map[int]BalanceRow{}
	for _, r := range rows {
		by[r.ProductID] = r
	}
	if !by[1].BalanceKg.Equal(dec("17.5")) {
		t.Errorf("product 1 balance = %v, want 50 - 2.5 - 30 = 17.5", by[1].BalanceKg)
	}
	if !by[2].BalanceKg.Equal(dec("-4")) {
		t.Errorf("product 2 balance = %v, want -4 (allowed, flagged in UI)", by[2].BalanceKg)
	}
	if by[3].ProductName != "เนื้อเก่า" || !by[3].BalanceKg.Equal(dec("5")) {
		t.Errorf("product with history only = %+v", by[3])
	}
}

func TestBuildBalancesEmptyProduct(t *testing.T) {
	rows := buildBalances([]models.Product{{BaseModel: models.BaseModel{ID: 9}, Name: "ใหม่"}}, map[int]balanceRow{}, nil)
	if len(rows) != 1 || !rows[0].BalanceKg.IsZero() {
		t.Errorf("an untouched meat product shows 0: %+v", rows)
	}
}

func errFields(dto CreateMovement) map[string]bool {
	_, errs := validateMovement(dto)
	out := map[string]bool{}
	for _, e := range errs {
		out[e.FailedField] = true
	}
	return out
}

func TestValidateMovement(t *testing.T) {
	ok := CreateMovement{ProductID: 1, Kind: "in", QuantityKg: dec("12.345"), MovedOn: "2026-12-09"}
	if f := errFields(ok); len(f) != 0 {
		t.Errorf("valid movement: %v", f)
	}
	if !errFields(CreateMovement{ProductID: 1, Kind: "in", QuantityKg: dec("-1"), MovedOn: "2026-12-09"})["quantityKg"] {
		t.Error("goods received must be > 0")
	}
	if len(errFields(CreateMovement{ProductID: 1, Kind: "adjust", QuantityKg: dec("-1.5"), MovedOn: "2026-12-09"})) != 0 {
		t.Error("a negative adjustment is fine")
	}
	if !errFields(CreateMovement{ProductID: 1, Kind: "adjust", QuantityKg: dec("0"), MovedOn: "2026-12-09"})["quantityKg"] {
		t.Error("a zero adjustment should fail")
	}
	if !errFields(CreateMovement{ProductID: 1, Kind: "in", QuantityKg: dec("1.0001"), MovedOn: "2026-12-09"})["quantityKg"] {
		t.Error("more than 3 decimals should fail")
	}
	f := errFields(CreateMovement{Kind: "out", QuantityKg: dec("1"), MovedOn: "09/12/2026"})
	for _, want := range []string{"productId", "kind", "movedOn"} {
		if !f[want] {
			t.Errorf("expected an error on %s: %v", want, f)
		}
	}
}

func TestBuildStatement(t *testing.T) {
	supplier := models.Customer{BaseModel: models.BaseModel{ID: 9}, Name: "นาย จักเพชร เกตุแก้ว"}
	items := []statementItem{
		{ProductID: 1, ProductName: "เนื้อพับ", Unit: "กก.", Quantity: dec("42")},
		{ProductID: 28, ProductName: "เนื้อควักเบ้า", Unit: "กก", Quantity: dec("8")},
		{ProductID: 14, ProductName: "น้ำมะพร้าว", Unit: "ขวด", Quantity: dec("10")},
	}
	bills := []statementBill{{ID: 1}, {ID: 2}}
	resp := buildStatement(supplier, "2026-12", items, bills, nil)
	if !resp.TotalKg.Equal(dec("50")) {
		t.Errorf("total kg = %v, want 42 + 8 (bottles excluded)", resp.TotalKg)
	}
	if resp.BillCount != 2 || resp.Paid || len(resp.Items) != 3 {
		t.Errorf("statement = %+v", resp)
	}
	paid := buildStatement(supplier, "2026-12", items, bills, []statementBill{{ID: 7}})
	if !paid.Paid || len(paid.Payments) != 1 {
		t.Errorf("linked payment should mark the month paid: %+v", paid)
	}
}

func TestParsePeriod(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)
	p, from, to, err := parsePeriod("", now)
	if err != nil || p != "2026-12" || !from.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)) || !to.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)) {
		t.Errorf("default period = %q %v %v %v", p, from, to, err)
	}
	if _, _, _, err := parsePeriod("2026-13", now); err == nil {
		t.Error("bad month accepted")
	}
}
