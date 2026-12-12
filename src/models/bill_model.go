package models

import (
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const (
	// BillTypeReceipt is a receipt bill ("บิลรับเงิน") — money coming in
	// from a customer.
	BillTypeReceipt = "receipt"
	// BillTypePayment is a payment bill ("บิลจ่ายเงิน") — money going out
	// to a payee.
	BillTypePayment = "payment"
)

// IsValidBillType reports whether t is one of the whitelisted bill types.
// Validate every bills.type value (request input and query filters) against
// this rather than any other check.
func IsValidBillType(t string) bool {
	return t == BillTypeReceipt || t == BillTypePayment
}

type Bill struct {
	BaseModel

	// Relations
	StoreID int    `json:"storeId" gorm:"column:store_id;not null;"`
	Store   *Store `json:"store,omitempty" gorm:"foreignKey:StoreID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`

	// Type is 'receipt' or 'payment' — set once at creation and never
	// changed afterwards (book/receipt numbers are already tied to this
	// type's sequence). Every other field is shared by both kinds of bill.
	Type string `json:"type" gorm:"column:type;size:20;not null;default:receipt;"`

	// Optional — used for cumulative purchase reporting only.
	CustomerID *int      `json:"customerId,omitempty" gorm:"column:customer_id;null;"`
	Customer   *Customer `json:"customer,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`

	// Optional sales channel (tbl_platform_types) — receipt bills only;
	// always nil on a payment bill. nil for every bill from before the
	// column existed.
	PlatformTypeID *int          `json:"platformTypeId" gorm:"column:platform_type_id;null;index;"`
	PlatformType   *PlatformType `json:"platformType,omitempty" gorm:"foreignKey:PlatformTypeID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`

	// Fulfillment: how a receipt bill's goods reach the customer — from our
	// own stock (FulfillmentStock: its coconut-meat kg come out of the
	// warehouse) or shipped by a supplier (FulfillmentSupplier, with
	// FulfillmentSupplierID = a customer flagged is_supplier: its kg land on
	// that supplier's monthly statement). Both nil = not set (every bill from
	// before this existed). Set by admins only (bill.fulfillment:update);
	// never shown to agents.
	FulfillmentType       *string   `json:"fulfillmentType" gorm:"column:fulfillment_type;size:20;null;index;"`
	FulfillmentSupplierID *int      `json:"fulfillmentSupplierId" gorm:"column:fulfillment_supplier_id;null;index;"`
	FulfillmentSupplier   *Customer `json:"-" gorm:"foreignKey:FulfillmentSupplierID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`

	// SettlesSupplierPeriod links a payment bill to the supplier statement
	// it pays for — a month "YYYY-MM" or a date range
	// "YYYY-MM-DD..YYYY-MM-DD" (inclusive; a whole month is always stored
	// as "YYYY-MM"). The bill's counterparty (CustomerID) is the supplier.
	// Shown as paid on that statement. nil otherwise.
	SettlesSupplierPeriod *string `json:"settlesSupplierPeriod" gorm:"column:settles_supplier_period;size:22;null;"`
	// Note is free text printed on the bill (e.g. the supplier statement
	// summary on a ฝากส่ง payment bill). "" = none.
	Note string `json:"note" gorm:"column:note;size:500;not null;default:'';"`

	// Line items — one bill can carry several products.
	Items []BillItem `json:"items,omitempty" gorm:"foreignKey:BillID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// 0/0 while the bill waits for approval (see ApprovalStatus) — numbers
	// are only taken when it's approved, so pending or rejected bills leave
	// no gaps.
	BookNo    int `json:"bookNo" gorm:"column:book_no;not null;"`
	ReceiptNo int `json:"receiptNo" gorm:"column:receipt_no;not null;"`
	// NumberYear is the calendar year the number was taken in (numbering
	// restarts at book 1 / receipt 1 every year, so a number is unique per
	// store, type and year — see BillNumberIndexSQL). nil until numbered.
	NumberYear *int `json:"-" gorm:"column:number_year;null;"`

	// ApprovalStatus: pending / returned / rejected / approved (see
	// models.BillApproval*). Every bill from before this existed is
	// approved (the column default). ApprovalNote is the reason given with
	// the latest return/reject; the full history is in
	// tbl_bill_approval_events.
	ApprovalStatus string              `json:"approvalStatus" gorm:"column:approval_status;size:20;not null;default:approved;index;"`
	ApprovalNote   string              `json:"approvalNote" gorm:"column:approval_note;size:500;not null;default:'';"`
	ApprovedAt     *time.Time          `json:"approvedAt" gorm:"column:approved_at;null;"`
	ApprovedBy     *int                `json:"approvedBy" gorm:"column:approved_by;null;"`
	Approver       *User               `json:"-" gorm:"foreignKey:ApprovedBy;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	ApprovalEvents []BillApprovalEvent `json:"-" gorm:"foreignKey:BillID;references:ID;"`

	// Delivery round of a receipt bill, set when it's approved (see
	// models.Delivery*). All nil for a bill that isn't tracked — including
	// every bill approved before this existed. ShipDate is a calendar date.
	// DeliveryNote is the reason of the latest postponement or failure.
	// Changed only through the delivery endpoints, never by PUT /bills/:id.
	DeliveryStatus *string             `json:"deliveryStatus" gorm:"column:delivery_status;size:20;null;"`
	ShipDate       *time.Time          `json:"shipDate" gorm:"column:ship_date;type:date;null;index;"`
	DeliveryNote   string              `json:"deliveryNote" gorm:"column:delivery_note;size:500;not null;default:'';"`
	ShippedAt      *time.Time          `json:"shippedAt" gorm:"column:shipped_at;null;"`
	DeliveryEvents []BillDeliveryEvent `json:"-" gorm:"foreignKey:BillID;references:ID;"`

	// Snapshots taken at the time the bill was issued — intentionally not
	// kept in sync with Customer, since old bills must keep the values
	// that were valid when they were issued. "Customer" here really means
	// "counterparty": the customer on a receipt bill, or the payee on a
	// payment bill.
	CustomerName    string `json:"customerName" gorm:"column:customer_name;size:255;"`
	CustomerAddress string `json:"customerAddress" gorm:"column:customer_address;size:255;"`
	CustomerPhone   string `json:"customerPhone" gorm:"column:customer_phone;size:50;"`
	// Optional counterparty extras, snapshotted like the fields above:
	// shop name / branch, a backup phone, and a delivery note (carrier,
	// drop-off point…). "" = none.
	CustomerShopBranch string `json:"customerShopBranch" gorm:"column:customer_shop_branch;size:255;not null;default:'';"`
	CustomerPhone2     string `json:"customerPhone2" gorm:"column:customer_phone2;size:50;not null;default:'';"`
	CustomerNote       string `json:"customerNote" gorm:"column:customer_note;size:500;not null;default:'';"`
	// Billed to a company (นิติบุคคล), snapshotted like the fields above:
	// its registered name and 13-digit tax ID. Both "" = a general customer
	// — every bill from before these existed. On a company bill
	// CustomerAddress is the registered address and CustomerName the person
	// who receives the goods.
	CustomerCompanyName string `json:"customerCompanyName" gorm:"column:customer_company_name;size:255;not null;default:'';"`
	CustomerTaxID       string `json:"customerTaxId" gorm:"column:customer_tax_id;size:13;not null;default:'';"`
	// ShipAddress is where a company bill's goods go when that isn't
	// CustomerAddress. "" = ship to CustomerAddress (every general
	// customer's bill, and every bill from before this existed).
	ShipAddress string `json:"shipAddress" gorm:"column:ship_address;size:255;not null;default:'';"`

	Discount    decimal.Decimal `json:"discount" gorm:"column:discount;type:numeric(12,2);not null;default:0;"`
	ShippingFee decimal.Decimal `json:"shippingFee" gorm:"column:shipping_fee;type:numeric(12,2);not null;default:0;"`

	// Total = SUM(bill_items.subtotal) - discount + shippingFee — always
	// positive; the direction of money is read from Type.
	Total decimal.Decimal `json:"total" gorm:"column:total;type:numeric(12,2);not null;"`

	// Slips are the bill's slip images (tbl_bill_slips), added/removed only
	// through the dedicated slip endpoints, never by POST/PUT /bills.
	Slips []BillSlip `json:"slips,omitempty" gorm:"foreignKey:BillID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// Slip mirrors the first of Slips' object keys (nil when there are
	// none) — the column from before a bill could carry several slips. Kept
	// in sync in the same transaction as every slip change, so the list
	// page's hasSlip needs no join and an older build still sees a slip.
	Slip *string `json:"slip" gorm:"column:slip;size:255;"`

	// Audit fields. updated_at can't answer "when was this bill edited" —
	// it also moves when a slip is attached or removed — so edits and slip
	// changes are tracked separately. All nil for bills from before these
	// columns existed (edited_at/created_by were never recorded).
	//
	// CreatedBy is the user logged in when the bill was created. Creator is
	// preloaded with id/first_name/last_name only and never serialized
	// straight from the model (it would carry email and signature).
	CreatedBy *int  `json:"createdBy" gorm:"column:created_by;null;index;"`
	Creator   *User `json:"-" gorm:"foreignKey:CreatedBy;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	// EditedAt is set by PUT /bills/:id only.
	EditedAt *time.Time `json:"editedAt" gorm:"column:edited_at;null;"`
	// SlipUploadedAt is when the most recent of Slips was attached, nil
	// when there are none — always kept in sync together with Slip.
	SlipUploadedAt *time.Time `json:"slipUploadedAt" gorm:"column:slip_uploaded_at;null;"`
	// UpdatedBy is who last edited the bill via PUT /bills/:id (nil when
	// never edited). It never changes ownership — CreatedBy stays the
	// bill's owner for agent scoping and totals.
	UpdatedBy *int `json:"updatedBy" gorm:"column:updated_by;null;"`
	// DeletedBy is who cancelled (soft-deleted) the bill.
	DeletedBy *int  `json:"deletedBy" gorm:"column:deleted_by;null;"`
	Deleter   *User `json:"-" gorm:"foreignKey:DeletedBy;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`

	// Soft delete
	DeletedAt gorm.DeletedAt `json:"deletedAt,omitempty" gorm:"column:deleted_at;index;"`
}

// Bill searchable attributes
func BillSearchable() []string {
	return []string{"customer_name", "customer_address", "customer_company_name", "customer_tax_id"}
}
