package models

import (
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// Fulfillment channels of a receipt bill (bills.fulfillment_type).
const (
	FulfillmentStock    = "stock"
	FulfillmentSupplier = "supplier"
)

// Stock movement kinds (stock_movements.kind). Bill sales aren't stored as
// movements — they're read from the bills themselves, so editing or
// cancelling a bill moves stock back on its own.
const (
	StockMoveIn     = "in"     // goods received into the warehouse (positive kg)
	StockMoveAdjust = "adjust" // correction: spoilage, recount (± kg)
)

// StockMovement is one manual change to the warehouse (coconut meat, kg):
// goods received or an adjustment. A soft delete undoes a mistaken entry.
type StockMovement struct {
	BaseModel

	ProductID int      `json:"productId" gorm:"column:product_id;not null;index;"`
	Product   *Product `json:"-" gorm:"foreignKey:ProductID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;"`

	Kind string `json:"kind" gorm:"column:kind;size:10;not null;"`
	// QuantityKg is positive for "in"; signed for "adjust".
	QuantityKg decimal.Decimal `json:"quantityKg" gorm:"column:quantity_kg;type:numeric(12,3);not null;"`
	// MovedOn is the day it happened (a date; time of day unused), set by
	// the user.
	MovedOn time.Time `json:"movedOn" gorm:"column:moved_on;type:date;not null;index;"`
	Note    string    `json:"note" gorm:"column:note;size:255;"`

	// CreatedBy, not CreatedByID: User has a CreatedByID field, and a
	// foreignKey tag naming a field that also exists on User makes GORM read
	// the relation as has-one (see gorm_relations_test.go).
	CreatedBy *int  `json:"-" gorm:"column:created_by;null;"`
	Creator   *User `json:"-" gorm:"foreignKey:CreatedBy;references:ID;constraint:OnUpdate:CASCADE,OnDelete:SET NULL;"`

	DeletedAt gorm.DeletedAt `json:"-" gorm:"column:deleted_at;index;"`
}
