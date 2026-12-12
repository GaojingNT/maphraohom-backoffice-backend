package models

import "time"

// CustomerShipAddress is a place a company customer's goods were sent that
// differs from the bill's registered address, remembered from their bills
// so the next one can pick it. One row per customer and address;
// LastUsedAt orders them, most recent first.
type CustomerShipAddress struct {
	BaseModel

	CustomerID int       `json:"customerId" gorm:"column:customer_id;not null;uniqueIndex:idx_customer_ship_address,priority:1;"`
	Customer   *Customer `json:"-" gorm:"foreignKey:CustomerID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`
	Address    string    `json:"address" gorm:"column:address;size:255;not null;uniqueIndex:idx_customer_ship_address,priority:2;"`
	LastUsedAt time.Time `json:"lastUsedAt" gorm:"column:last_used_at;not null;"`
}
