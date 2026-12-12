package models

import (
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Customer struct {
	BaseModel

	// Fields
	Name  string `json:"name" gorm:"column:name;size:255;not null;"`
	Phone string `json:"phone" gorm:"column:phone;size:50;"`

	// Latest extras entered on this customer's bills (prefill the next
	// one): shop name / branch, a backup phone, a delivery note. "" = none.
	ShopBranch string `json:"shopBranch" gorm:"column:shop_branch;size:255;not null;default:'';"`
	Phone2     string `json:"phone2" gorm:"column:phone2;size:50;not null;default:'';"`
	Note       string `json:"note" gorm:"column:note;size:500;not null;default:'';"`
	// Latest company billing details entered on this customer's bills
	// (prefill the next one): registered name and tax ID. TaxID "" = a
	// general customer, otherwise a company customer.
	CompanyName string `json:"companyName" gorm:"column:company_name;size:255;not null;default:'';"`
	TaxID       string `json:"taxId" gorm:"column:tax_id;size:13;not null;default:'';"`

	// Image is the storage key of the customer's profile photo ("" = none),
	// set by admins (customer:update) via PUT /customers/:id/image.
	Image string `json:"image" gorm:"column:image;size:500;not null;default:'';"`

	// A customer can have many addresses; CustomerAddress.IsDefault marks
	// the one used to prefill new bills. Bill.CustomerAddress holds an
	// independent snapshot taken at issue time — it is not linked here.
	Addresses []CustomerAddress `json:"addresses,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// A customer can have many phone numbers; CustomerPhone.IsDefault marks
	// the one used to prefill new bills.
	Phones []CustomerPhone `json:"phones,omitempty" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// Soft delete
	// CreatedBy is the user who created the customer. Users with only
	// customer:view:own (agents) see just their own customers; NULL (rows
	// from before this was recorded) is visible to customer:view:any only.
	CreatedBy *int `json:"createdBy" gorm:"column:created_by;null;index;"`

	// IsSupplier marks a customer who also ships goods for us (ฝากส่ง) — they
	// appear as a fulfillment channel on receipt bills and get a monthly
	// statement. Admin-only.
	IsSupplier bool `json:"isSupplier" gorm:"column:is_supplier;not null;default:false;"`
	// ShippingRate is what we pay a supplier per shipment (baht) — counted
	// on their ฝากส่ง bills whose shipping fee isn't 0. Set per supplier in
	// คลัง › ฝากส่ง; 0 = no shipping charge.
	ShippingRate decimal.Decimal `json:"shippingRate" gorm:"column:shipping_rate;type:numeric(12,2);not null;default:0;"`

	DeletedAt gorm.DeletedAt `json:"deletedAt,omitempty" gorm:"column:deleted_at;index;"`
}

// Customer searchable attributes
func CustomerSearchable() []string {
	return []string{"name", "phone", "shop_branch"}
}
