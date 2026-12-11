package models

import "time"

// Delivery status of a receipt bill (bills.delivery_status). nil = the bill
// isn't tracked: payment bills, bills not approved yet, and every bill
// approved before delivery rounds existed. A cancelled (soft-deleted) bill
// simply leaves the round. "Postponed" and "overdue" aren't statuses: they're
// a waiting bill with a delivery note / with a past ship date.
const (
	DeliveryWaiting = "waiting" // รอจัดส่ง
	DeliveryShipped = "shipped" // จัดส่งแล้ว
	DeliveryFailed  = "failed"  // ส่งไม่สำเร็จ — needs a new ship date
)

// Delivery history actions (bill_delivery_events.action).
const (
	DeliveryEventScheduled   = "scheduled"   // ship date set when the bill was approved
	DeliveryEventShipped     = "shipped"     // marked shipped
	DeliveryEventReopened    = "reopened"    // shipped undone, waiting again
	DeliveryEventRescheduled = "rescheduled" // new ship date, with the reason
	DeliveryEventFailed      = "failed"      // not delivered, with the reason
)

// BillDeliveryEvent is one step of a bill's delivery history, oldest first.
// Never edited or deleted.
type BillDeliveryEvent struct {
	ID     int    `json:"id" gorm:"column:id;primaryKey;autoIncrement;"`
	BillID int    `json:"billId" gorm:"column:bill_id;not null;index;"`
	Bill   *Bill  `json:"-" gorm:"foreignKey:BillID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Action string `json:"action" gorm:"column:action;size:20;not null;"`
	// FromDate/ToDate are the ship dates before and after a rescheduling;
	// the other actions only set ToDate (the ship date at that moment).
	FromDate  *time.Time `json:"fromDate" gorm:"column:from_date;type:date;null;"`
	ToDate    *time.Time `json:"toDate" gorm:"column:to_date;type:date;null;"`
	Note      string     `json:"note" gorm:"column:note;size:500;not null;default:'';"`
	ActorID   *int       `json:"actorId" gorm:"column:actor_id;null;"`
	Actor     *User      `json:"-" gorm:"foreignKey:ActorID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`
	CreatedAt time.Time  `json:"createdAt" gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP;"`
}

// DeliverySettings is the single row (id 1) of delivery round settings.
// Missing = the defaults in package delivery. Changing it never moves a ship
// date that's already set.
type DeliverySettings struct {
	ID int `json:"id" gorm:"column:id;primaryKey;autoIncrement:false;"`
	// Cutoff times "HH:MM", Bangkok. Supplier: decides the ship date.
	// Stock: only the date proposed to the admin.
	SupplierCutoff string `json:"supplierCutoff" gorm:"column:supplier_cutoff;size:5;not null;"`
	StockCutoff    string `json:"stockCutoff" gorm:"column:stock_cutoff;size:5;not null;"`
	// ClosedWeekdays are the weekly closed days, comma-separated, 0 = Sunday.
	ClosedWeekdays string    `json:"closedWeekdays" gorm:"column:closed_weekdays;size:20;not null;default:'';"`
	UpdatedAt      time.Time `json:"updatedAt" gorm:"column:updated_at;not null;default:CURRENT_TIMESTAMP;"`
	UpdatedBy      *int      `json:"updatedBy" gorm:"column:updated_by;null;"`
}

// DeliveryHoliday is an extra day with no shipping.
type DeliveryHoliday struct {
	Day       time.Time `json:"day" gorm:"column:day;type:date;primaryKey;"`
	CreatedAt time.Time `json:"createdAt" gorm:"column:created_at;not null;default:CURRENT_TIMESTAMP;"`
}
