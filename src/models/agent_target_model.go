package models

import "github.com/shopspring/decimal"

// AgentTarget is an agent's target for one calendar month, in kilograms.
// Kept per month (not one value on the user) so changing this month's
// target never rewrites past months' achievement. Compared against the kg
// of the agent's coconut_meat items only (see ReportGroupCoconutMeat).
type AgentTarget struct {
	BaseModel

	UserID int   `json:"userId" gorm:"column:user_id;not null;uniqueIndex:idx_agent_targets_user_period;"`
	User   *User `json:"-" gorm:"foreignKey:UserID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// Period is the month, "YYYY-MM".
	Period string `json:"period" gorm:"column:period;size:7;not null;uniqueIndex:idx_agent_targets_user_period;"`

	// TargetKg is the month's target in kilograms of coconut meat. nil on
	// rows from when targets were in baht (the old target_amount column is
	// ignored) — those count as "no target set".
	TargetKg *decimal.Decimal `json:"targetKg" gorm:"column:target_kg;type:numeric(12,3);null;"`

	CreatedBy *int `json:"createdBy" gorm:"column:created_by;null;"`
	UpdatedBy *int `json:"updatedBy" gorm:"column:updated_by;null;"`
}
