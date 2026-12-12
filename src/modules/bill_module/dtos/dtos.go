package dtos

import (
	"time"

	"github.com/shopspring/decimal"
)

// CreateBillItem is one line item of a create/update-bill request. Price is
// entered by the user — there is no price list to look up. Server computes
// Subtotal; anything the client sends for it is ignored.
//
// An item either picks a catalog product (ProductID) — its unit comes from
// the product and Unit is ignored — or, on a payment bill only, is typed in
// (ProductID 0, ProductName + Unit). A typed-in item is matched to the
// existing product with that name, or saved as a new payment-only product.
type CreateBillItem struct {
	ProductID   int             `json:"productId"`
	ProductName string          `json:"productName,omitempty"`
	Unit        string          `json:"unit,omitempty"`
	Quantity    decimal.Decimal `json:"quantity"`
	Price       decimal.Decimal `json:"price"`
}

// CreateBill is the JSON body of POST /api/v1/bills. Type, StoreID, and
// Items are required; CustomerID/Discount/ShippingFee default to
// nil/0/0 when omitted. Server computes Unit/Subtotal/Total/BookNo/ReceiptNo
// — anything the client sends for those fields is ignored.
type CreateBill struct {
	Type            string `json:"type"`
	StoreID         int    `json:"storeId"`
	CustomerID      *int   `json:"customerId,omitempty"`
	CustomerName    string `json:"customerName"`
	CustomerAddress string `json:"customerAddress"`
	CustomerPhone   string `json:"customerPhone"`
	// Optional: shop name / branch, backup phone, delivery note.
	CustomerShopBranch string           `json:"customerShopBranch"`
	CustomerPhone2     string           `json:"customerPhone2"`
	CustomerNote       string           `json:"customerNote"`
	Discount           decimal.Decimal  `json:"discount"`
	ShippingFee        decimal.Decimal  `json:"shippingFee"`
	Items              []CreateBillItem `json:"items"`
	// PlatformTypeID tags the sale's channel (GET /platform-types) —
	// optional, receipt bills only (400 on a payment bill).
	PlatformTypeID *int `json:"platformTypeId,omitempty"`
	// Note: optional free text printed on the bill (≤ 500 characters).
	Note string `json:"note"`

	Party
	Fulfillment
	// CreatedAt lets the client back- or post-date a bill (e.g. entering one
	// for a sale that actually happened earlier) — RFC3339, e.g.
	// "2026-09-20T14:30:00+07:00". Optional; defaults to the time the
	// request is processed when omitted. Only book/receipt numbering's
	// calendar-year rollover uses the real server clock — this field never
	// affects that.
	CreatedAt *time.Time `json:"createdAt,omitempty"`
}

// UpdateBill is the JSON body of PUT /api/v1/bills/:id — same shape as
// CreateBill. StoreID and Type must match the existing bill's values (the
// service rejects the request with 400 otherwise); Items replace the bill's
// entire line-item set. BookNo/ReceiptNo and the slip are never touched.
// PlatformTypeID replaces the bill's platform — omit/null clears it.
type UpdateBill struct {
	Type            string `json:"type"`
	StoreID         int    `json:"storeId"`
	CustomerID      *int   `json:"customerId,omitempty"`
	CustomerName    string `json:"customerName"`
	CustomerAddress string `json:"customerAddress"`
	CustomerPhone   string `json:"customerPhone"`
	// Optional: shop name / branch, backup phone, delivery note.
	CustomerShopBranch string           `json:"customerShopBranch"`
	CustomerPhone2     string           `json:"customerPhone2"`
	CustomerNote       string           `json:"customerNote"`
	Discount           decimal.Decimal  `json:"discount"`
	ShippingFee        decimal.Decimal  `json:"shippingFee"`
	Items              []CreateBillItem `json:"items"`
	PlatformTypeID     *int             `json:"platformTypeId,omitempty"`
	Note               string           `json:"note"`

	Party
	Fulfillment
}

// Party is the company part of a bill body. A company bill sends
// customerCompanyName + customerTaxId (13 digits, dashes/spaces ignored)
// together; both "" = a general customer. shipAddress "" = ship to
// customerAddress; it is ignored unless this is a company receipt bill.
type Party struct {
	CustomerCompanyName string `json:"customerCompanyName"`
	CustomerTaxID       string `json:"customerTaxId"`
	ShipAddress         string `json:"shipAddress"`
}

// Fulfillment is the admin-only part of a bill body (permission
// bill.fulfillment:update); for anyone else it's ignored (create) or the
// bill keeps its current values (update).
//
//   - receipt bill: FulfillmentType "stock" (from our warehouse) or
//     "supplier" with FulfillmentSupplierID (a customer flagged
//     is_supplier) — required when an admin saves a receipt bill;
//   - payment bill: SettlesSupplierPeriod optionally links it to the
//     supplier statement it pays for — "YYYY-MM" or
//     "YYYY-MM-DD..YYYY-MM-DD" (the bill's customerId must be that
//     supplier).
type Fulfillment struct {
	FulfillmentType       *string `json:"fulfillmentType,omitempty"`
	FulfillmentSupplierID *int    `json:"fulfillmentSupplierId,omitempty"`
	SettlesSupplierPeriod *string `json:"settlesSupplierPeriod,omitempty"`
	// ShipDate ("YYYY-MM-DD", today or later) is the day a receipt
	// bill ships, chosen when it's approved (POST .../approve) or created by
	// an admin; omitted = the proposed date (GET /deliveries/proposal).
	// Ignored by PUT.
	ShipDate *string `json:"shipDate,omitempty"`
}

// DecideBill is the JSON body of POST /bills/:id/{approve,return,reject}.
// Note is the reason — required to return or reject, optional to approve.
// Approving a receipt bill also needs its fulfillment channel
// (fulfillmentType, + fulfillmentSupplierId for "supplier").
type DecideBill struct {
	Note string `json:"note"`
	Fulfillment
}
