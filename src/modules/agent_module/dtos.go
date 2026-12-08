package agent_module

import "github.com/shopspring/decimal"

// CreateAgent is POST /agents.
type CreateAgent struct {
	FirstName string `json:"firstName" validate:"required,max=100"`
	LastName  string `json:"lastName" validate:"max=100"`
	Email     string `json:"email" validate:"required,email,max=100"`
	Password  string `json:"password" validate:"required,min=8"`
	StoreID   int    `json:"storeId" validate:"required"`
}

// UpdateAgent is PUT /agents/:id. IsActive false deactivates the agent
// (blocks sign-in) — their bills and customers stay theirs.
type UpdateAgent struct {
	FirstName string `json:"firstName" validate:"required,max=100"`
	LastName  string `json:"lastName" validate:"max=100"`
	Email     string `json:"email" validate:"required,email,max=100"`
	StoreID   int    `json:"storeId" validate:"required"`
	IsActive  *bool  `json:"isActive" validate:"required"`
}

// ResetAgentPassword is PUT /agents/:id/password.
type ResetAgentPassword struct {
	Password string `json:"password" validate:"required,min=8"`
}

// SetTarget is PUT /agents/:id/targets/:period.
type SetTarget struct {
	TargetAmount decimal.Decimal `json:"targetAmount"`
}

// AgentResponse is one agent.
type AgentResponse struct {
	ID        int            `json:"id"`
	FirstName string         `json:"firstName"`
	LastName  string         `json:"lastName"`
	Email     string         `json:"email"`
	IsActive  bool           `json:"isActive"`
	Store     *AgentStoreRef `json:"store"`
}

// AgentStoreRef is the store an agent issues bills for.
type AgentStoreRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// AgentTargetRow is one agent's target for a month (GET /agents/targets);
// TargetAmount is null when none is set.
type AgentTargetRow struct {
	AgentID      int              `json:"agentId"`
	FirstName    string           `json:"firstName"`
	LastName     string           `json:"lastName"`
	IsActive     bool             `json:"isActive"`
	Period       string           `json:"period"`
	TargetAmount *decimal.Decimal `json:"targetAmount"`
}

// DashboardRow is one agent's performance for a month.
//
// Amounts are item subtotals (before the bill-level discount, excluding
// shipping) of the agent's live receipt bills created that month:
// coconutMeatAmount is what counts toward the target, coconutWaterAmount
// and otherAmount are shown alongside. achievementPercent is
// coconutMeatAmount / targetAmount × 100 (null without a target).
type DashboardRow struct {
	AgentID            int              `json:"agentId"`
	FirstName          string           `json:"firstName"`
	LastName           string           `json:"lastName"`
	IsActive           bool             `json:"isActive"`
	TargetAmount       *decimal.Decimal `json:"targetAmount"`
	CoconutMeatAmount  decimal.Decimal  `json:"coconutMeatAmount"`
	CoconutWaterAmount decimal.Decimal  `json:"coconutWaterAmount"`
	OtherAmount        decimal.Decimal  `json:"otherAmount"`
	BillCount          int              `json:"billCount"`
	AchievementPercent *decimal.Decimal `json:"achievementPercent"`
}

// DashboardResponse is GET /dashboard/agents.
type DashboardResponse struct {
	Period string         `json:"period"`
	Agents []DashboardRow `json:"agents"`
	// Totals sums every row (targets: only rows that have one).
	Totals DashboardRow `json:"totals"`
}
