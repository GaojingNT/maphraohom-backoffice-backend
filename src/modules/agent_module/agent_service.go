package agent_module

import (
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// periodLayout is a target/dashboard month, e.g. "2026-12".
const periodLayout = "2006-01"

var errInvalidPeriod = errors.New("period must be YYYY-MM")

// parsePeriod validates a "YYYY-MM" month and returns its [from, to) bounds
// in local (Asia/Bangkok) time plus the previous month's period. An empty
// period means the current month.
func parsePeriod(period string, now time.Time) (string, time.Time, time.Time, string, error) {
	if period == "" {
		period = now.In(time.Local).Format(periodLayout)
	}
	from, err := time.ParseInLocation(periodLayout, period, time.Local)
	if err != nil || from.Format(periodLayout) != period {
		return "", time.Time{}, time.Time{}, "", errInvalidPeriod
	}
	return period, from, from.AddDate(0, 1, 0), from.AddDate(0, -1, 0).Format(periodLayout), nil
}

var hundred = decimal.NewFromInt(100)

// achievement is meat / target × 100 rounded to 2 places, nil without a
// (positive) target.
func achievement(meat decimal.Decimal, target *decimal.Decimal) *decimal.Decimal {
	if target == nil || !target.IsPositive() {
		return nil
	}
	pct := meat.Mul(hundred).Div(*target).Round(2)
	return &pct
}

// buildDashboard assembles one row per agent, in the given order. Inactive
// agents with neither sales nor a target that month are left out, so a
// deactivated agent drops off once they stop mattering.
func buildDashboard(period string, agents []models.User, targets map[int]decimal.Decimal, sales map[int]salesRow) DashboardResponse {
	resp := DashboardResponse{Period: period, Agents: make([]DashboardRow, 0, len(agents))}
	totalTarget := decimal.Zero
	hasTarget := false

	for _, agent := range agents {
		row := DashboardRow{
			AgentID:            agent.ID,
			FirstName:          agent.FirstName,
			LastName:           agent.LastName,
			IsActive:           agent.IsActive,
			CoconutMeatAmount:  decimal.Zero,
			CoconutWaterAmount: decimal.Zero,
			OtherAmount:        decimal.Zero,
		}
		if t, ok := targets[agent.ID]; ok {
			t := t
			row.TargetAmount = &t
			totalTarget = totalTarget.Add(t)
			hasTarget = true
		}
		s, sold := sales[agent.ID]
		if sold {
			row.CoconutMeatAmount = s.CoconutMeat
			row.CoconutWaterAmount = s.CoconutWater
			row.OtherAmount = s.Other
			row.BillCount = s.BillCount
		}
		if !agent.IsActive && !sold && row.TargetAmount == nil {
			continue
		}
		row.AchievementPercent = achievement(row.CoconutMeatAmount, row.TargetAmount)

		resp.Totals.CoconutMeatAmount = resp.Totals.CoconutMeatAmount.Add(row.CoconutMeatAmount)
		resp.Totals.CoconutWaterAmount = resp.Totals.CoconutWaterAmount.Add(row.CoconutWaterAmount)
		resp.Totals.OtherAmount = resp.Totals.OtherAmount.Add(row.OtherAmount)
		resp.Totals.BillCount += row.BillCount
		resp.Agents = append(resp.Agents, row)
	}

	if hasTarget {
		resp.Totals.TargetAmount = &totalTarget
		resp.Totals.AchievementPercent = achievement(resp.Totals.CoconutMeatAmount, &totalTarget)
	}
	return resp
}

// makeAgentResponse shapes an agent with their (single) store.
func makeAgentResponse(agent models.User) AgentResponse {
	resp := AgentResponse{
		ID:        agent.ID,
		FirstName: agent.FirstName,
		LastName:  agent.LastName,
		Email:     agent.Email,
		IsActive:  agent.IsActive,
	}
	if len(agent.Stores) > 0 {
		resp.Store = &AgentStoreRef{ID: agent.Stores[0].ID, Name: agent.Stores[0].Name}
	}
	return resp
}
