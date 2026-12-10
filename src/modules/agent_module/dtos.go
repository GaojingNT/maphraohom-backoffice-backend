package agent_module

import "github.com/shopspring/decimal"

// CreateAgent is POST /agents. The admin who creates the agent is recorded
// (users.created_by) — they sign receipts the agent issues as the
// authorised signatory.
type CreateAgent struct {
	FirstName  string `json:"firstName" validate:"required,max=100"`
	LastName   string `json:"lastName" validate:"max=100"`
	Email      string `json:"email" validate:"required,email,max=100"`
	Password   string `json:"password" validate:"required,min=8"`
	StoreID    int    `json:"storeId" validate:"required"`
	Phone      string `json:"phone" validate:"max=30"`
	Address    string `json:"address"`
	NationalID string `json:"nationalId"`
}

// UpdateAgent is PUT /agents/:id. IsActive false deactivates the agent
// (blocks sign-in) — their bills and customers stay theirs.
type UpdateAgent struct {
	FirstName  string `json:"firstName" validate:"required,max=100"`
	LastName   string `json:"lastName" validate:"max=100"`
	Email      string `json:"email" validate:"required,email,max=100"`
	StoreID    int    `json:"storeId" validate:"required"`
	IsActive   *bool  `json:"isActive" validate:"required"`
	Phone      string `json:"phone" validate:"max=30"`
	Address    string `json:"address"`
	NationalID string `json:"nationalId"`
}

// ResetAgentPassword is PUT /agents/:id/password.
type ResetAgentPassword struct {
	Password string `json:"password" validate:"required,min=8"`
}

// SetTarget is PUT /agents/:id/targets/:period — the month's target in
// kilograms of coconut meat.
type SetTarget struct {
	TargetKg decimal.Decimal `json:"targetKg"`
}

// AgentResponse is one agent. NationalID is set only on the single-agent
// responses (GET/POST/PUT /agents/:id), never in the list — and these
// routes are admin-only, so an agent never receives it.
type AgentResponse struct {
	ID         int            `json:"id"`
	FirstName  string         `json:"firstName"`
	LastName   string         `json:"lastName"`
	Email      string         `json:"email"`
	Phone      string         `json:"phone"`
	Address    string         `json:"address"`
	NationalID string         `json:"nationalId,omitempty"`
	Avatar     string         `json:"avatar"`
	IsActive   bool           `json:"isActive"`
	Store      *AgentStoreRef `json:"store"`
	// CreatedBy is the admin who created the agent (null for agents created
	// before this was recorded).
	CreatedBy *AgentCreatorRef `json:"createdBy"`
	// AgreementStatus is the agent agreement state: none, signed, verified,
	// reopened or outdated (signed an older version).
	AgreementStatus string `json:"agreementStatus"`
}

// AgentStoreRef is the store an agent issues bills for.
type AgentStoreRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// AgentCreatorRef is the admin who created an agent.
type AgentCreatorRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// AgentTargetRow is one agent's target for a month (GET /agents/targets);
// TargetKg is null when none is set.
type AgentTargetRow struct {
	AgentID   int              `json:"agentId"`
	FirstName string           `json:"firstName"`
	LastName  string           `json:"lastName"`
	Avatar    string           `json:"avatar"`
	IsActive  bool             `json:"isActive"`
	Period    string           `json:"period"`
	TargetKg  *decimal.Decimal `json:"targetKg"`
}

// DashboardRow is one agent's performance for a month, from their live
// receipt bills created that month.
//
//   - coconutMeatKg is the kilograms of coconut-meat items — the only
//     figure compared with targetKg: achievementPercent =
//     coconutMeatKg / targetKg × 100 (null without a target);
//   - coconutMeatAmount, coconutWaterAmount and otherAmount are item
//     subtotals in baht (before the bill discount, excluding shipping);
//   - coconutWaterLiters is bottles × litres per bottle.
type DashboardRow struct {
	AgentID            int              `json:"agentId"`
	FirstName          string           `json:"firstName"`
	LastName           string           `json:"lastName"`
	Avatar             string           `json:"avatar"`
	IsActive           bool             `json:"isActive"`
	TargetKg           *decimal.Decimal `json:"targetKg"`
	CoconutMeatKg      decimal.Decimal  `json:"coconutMeatKg"`
	CoconutMeatAmount  decimal.Decimal  `json:"coconutMeatAmount"`
	CoconutWaterLiters decimal.Decimal  `json:"coconutWaterLiters"`
	CoconutWaterAmount decimal.Decimal  `json:"coconutWaterAmount"`
	OtherAmount        decimal.Decimal  `json:"otherAmount"`
	BillCount          int              `json:"billCount"`
	AchievementPercent *decimal.Decimal `json:"achievementPercent"`
}

// DashboardResponse is GET /dashboard/agents.
type DashboardResponse struct {
	Period string         `json:"period"`
	Agents []DashboardRow `json:"agents"`
	// Totals sums every row (target: only rows that have one).
	Totals DashboardRow `json:"totals"`
}
