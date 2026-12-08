package models

import "github.com/shopspring/decimal"

// AgentTarget is an agent's sales target for one calendar month. Kept per
// month (not one value on the user) so changing this month's target never
// rewrites past months' achievement. Compared against the agent's
// coconut_meat item subtotals only (see ReportGroupCoconutMeat).
type AgentTarget struct {
	BaseModel

	UserID int   `json:"userId" gorm:"column:user_id;not null;uniqueIndex:idx_agent_targets_user_period;"`
	User   *User `json:"-" gorm:"foreignKey:UserID;references:ID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE;"`

	// Period is the month, "YYYY-MM".
	Period string `json:"period" gorm:"column:period;size:7;not null;uniqueIndex:idx_agent_targets_user_period;"`

	TargetAmount decimal.Decimal `json:"targetAmount" gorm:"column:target_amount;type:numeric(12,2);not null;"`

	CreatedBy *int `json:"createdBy" gorm:"column:created_by;null;"`
	UpdatedBy *int `json:"updatedBy" gorm:"column:updated_by;null;"`
}
