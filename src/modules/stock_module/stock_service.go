package stock_module

import (
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

const periodLayout = "2006-01"

var errInvalidPeriod = errors.New("period must be YYYY-MM")

// parsePeriod validates "YYYY-MM" (empty = this month) and returns its
// local [from, to) bounds.
func parsePeriod(period string, now time.Time) (string, time.Time, time.Time, error) {
	if period == "" {
		period = now.In(time.Local).Format(periodLayout)
	}
	from, err := time.ParseInLocation(periodLayout, period, time.Local)
	if err != nil || from.Format(periodLayout) != period {
		return "", time.Time{}, time.Time{}, errInvalidPeriod
	}
	return period, from, from.AddDate(0, 1, 0), nil
}

// BalanceRow is one coconut-meat product in the warehouse. BalanceKg =
// InKg + AdjustKg − OutKg; it may be negative (sales recorded before the
// goods were) — the UI flags it.
type BalanceRow struct {
	ProductID   int             `json:"productId"`
	ProductName string          `json:"productName"`
	InKg        decimal.Decimal `json:"inKg"`
	AdjustKg    decimal.Decimal `json:"adjustKg"`
	OutKg       decimal.Decimal `json:"outKg"`
	BalanceKg   decimal.Decimal `json:"balanceKg"`
}

// buildBalances lists every live meat product (zeros when untouched) plus
// any other product that has stock history, by name.
func buildBalances(meat []models.Product, totals map[int]balanceRow, names map[int]string) []BalanceRow {
	seen := map[int]bool{}
	out := make([]BalanceRow, 0, len(meat)+len(totals))
	add := func(id int, name string) {
		if seen[id] {
			return
		}
		seen[id] = true
		t := totals[id]
		out = append(out, BalanceRow{
			ProductID:   id,
			ProductName: name,
			InKg:        t.InKg,
			AdjustKg:    t.AdjustKg,
			OutKg:       t.OutKg,
			BalanceKg:   t.InKg.Add(t.AdjustKg).Sub(t.OutKg),
		})
	}
	for _, p := range meat {
		add(p.ID, p.Name)
	}
	for id := range totals {
		add(id, names[id])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ProductName < out[j].ProductName })
	return out
}

// CreateMovement is POST /stock/movements.
type CreateMovement struct {
	ProductID int `json:"productId"`
	// Kind: "in" (goods received, kg > 0) or "adjust" (± kg, not 0).
	Kind       string          `json:"kind"`
	QuantityKg decimal.Decimal `json:"quantityKg"`
	// MovedOn: "YYYY-MM-DD".
	MovedOn string `json:"movedOn"`
	Note    string `json:"note"`
}

// validateMovement checks a movement body (the product's group is checked
// against the database by the caller). Returns the parsed date.
func validateMovement(dto CreateMovement) (time.Time, []exception.ParameterError) {
	var errs []exception.ParameterError
	if dto.ProductID <= 0 {
		errs = append(errs, exception.ParameterError{FailedField: "productId", Tag: "required", Value: ""})
	}
	switch dto.Kind {
	case models.StockMoveIn:
		if !dto.QuantityKg.IsPositive() {
			errs = append(errs, exception.ParameterError{FailedField: "quantityKg", Tag: "gt=0", Value: dto.QuantityKg.String()})
		}
	case models.StockMoveAdjust:
		if dto.QuantityKg.IsZero() {
			errs = append(errs, exception.ParameterError{FailedField: "quantityKg", Tag: "ne=0", Value: "0"})
		}
	default:
		errs = append(errs, exception.ParameterError{FailedField: "kind", Tag: "oneof=in adjust", Value: dto.Kind})
	}
	if dto.QuantityKg.Exponent() < -3 {
		errs = append(errs, exception.ParameterError{FailedField: "quantityKg", Tag: "max 3 decimals", Value: dto.QuantityKg.String()})
	}
	day, err := time.ParseInLocation("2006-01-02", dto.MovedOn, time.Local)
	if err != nil {
		errs = append(errs, exception.ParameterError{FailedField: "movedOn", Tag: "YYYY-MM-DD", Value: dto.MovedOn})
	}
	if len([]rune(strings.TrimSpace(dto.Note))) > 255 {
		errs = append(errs, exception.ParameterError{FailedField: "note", Tag: "max=255", Value: ""})
	}
	return day, errs
}

// MovementResponse is one line of the stock history.
type MovementResponse struct {
	// Kind: "in", "adjust" or "sale" (a receipt bill fulfilled from stock).
	Kind string `json:"kind"`
	// ID is the movement's id (to delete it); null for a sale.
	ID *int `json:"id"`
	// Bill fields are set for a sale only.
	BillID       *int            `json:"billId"`
	BookNo       *int            `json:"bookNo"`
	ReceiptNo    *int            `json:"receiptNo"`
	CustomerName *string         `json:"customerName"`
	ProductID    int             `json:"productId"`
	ProductName  string          `json:"productName"`
	QuantityKg   decimal.Decimal `json:"quantityKg"`
	// Date: "YYYY-MM-DD" (local).
	Date      string  `json:"date"`
	Note      string  `json:"note"`
	CreatedBy *string `json:"createdBy"`
}

func makeMovements(rows []movementRow) []MovementResponse {
	out := make([]MovementResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, MovementResponse{
			Kind:         r.Kind,
			ID:           r.ID,
			BillID:       r.BillID,
			BookNo:       r.BookNo,
			ReceiptNo:    r.ReceiptNo,
			CustomerName: r.CustomerName,
			ProductID:    r.ProductID,
			ProductName:  r.ProductName,
			QuantityKg:   r.QuantityKg,
			Date:         r.MovedAt.In(time.Local).Format("2006-01-02"),
			Note:         r.Note,
			CreatedBy:    r.CreatedBy,
		})
	}
	return out
}

// SupplierResponse is a customer flagged as a supplier.
type SupplierResponse struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

// StatementResponse is a supplier's month: what they shipped for us (per
// product and unit — the user works out the money), the bills, and the
// payment bills linked to the month.
type StatementResponse struct {
	Supplier  SupplierResponse    `json:"supplier"`
	Period    string              `json:"period"`
	Items     []StatementItemResp `json:"items"`
	TotalKg   decimal.Decimal     `json:"totalKg"`
	BillCount int                 `json:"billCount"`
	Bills     []StatementBillResp `json:"bills"`
	Payments  []StatementBillResp `json:"payments"`
	Paid      bool                `json:"paid"`
}

type StatementItemResp struct {
	ProductID   int             `json:"productId"`
	ProductName string          `json:"productName"`
	Unit        string          `json:"unit"`
	Quantity    decimal.Decimal `json:"quantity"`
}

type StatementBillResp struct {
	ID           int             `json:"id"`
	BookNo       int             `json:"bookNo"`
	ReceiptNo    int             `json:"receiptNo"`
	CreatedAt    time.Time       `json:"createdAt"`
	CustomerName string          `json:"customerName"`
	Total        decimal.Decimal `json:"total"`
}

func makeStatementBills(rows []statementBill) []StatementBillResp {
	out := make([]StatementBillResp, 0, len(rows))
	for _, r := range rows {
		out = append(out, StatementBillResp(r))
	}
	return out
}

// buildStatement assembles the statement; TotalKg sums the items billed in
// กก. (the dot ignored).
func buildStatement(supplier models.Customer, period string, items []statementItem, bills []statementBill, payments []statementBill) StatementResponse {
	resp := StatementResponse{
		Supplier:  SupplierResponse{ID: supplier.ID, Name: supplier.Name, Phone: supplier.Phone},
		Period:    period,
		Items:     make([]StatementItemResp, 0, len(items)),
		TotalKg:   decimal.Zero,
		BillCount: len(bills),
		Bills:     makeStatementBills(bills),
		Payments:  makeStatementBills(payments),
		Paid:      len(payments) > 0,
	}
	for _, it := range items {
		resp.Items = append(resp.Items, StatementItemResp(it))
		if strings.ReplaceAll(it.Unit, ".", "") == "กก" {
			resp.TotalKg = resp.TotalKg.Add(it.Quantity)
		}
	}
	return resp
}
