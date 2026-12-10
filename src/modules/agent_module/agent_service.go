package agent_module

import (
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/auth_module/responses"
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

// achievement is meatKg / targetKg × 100 rounded to 2 places, nil without a
// (positive) target.
func achievement(meatKg decimal.Decimal, target *decimal.Decimal) *decimal.Decimal {
	if target == nil || !target.IsPositive() {
		return nil
	}
	pct := meatKg.Mul(hundred).Div(*target).Round(2)
	return &pct
}

// buildDashboard assembles one row per agent, in the given order. Inactive
// agents with neither sales nor a target that month are left out, so a
// deactivated agent drops off once they stop mattering. avatarOf turns a
// user's stored avatar key into the URL shown (nil = no avatars).
func buildDashboard(period string, agents []models.User, targets map[int]decimal.Decimal, sales map[int]salesRow, avatarOf func(string) string) DashboardResponse {
	resp := DashboardResponse{Period: period, Agents: make([]DashboardRow, 0, len(agents))}
	totalTarget := decimal.Zero
	hasTarget := false

	for _, agent := range agents {
		row := DashboardRow{
			AgentID:            agent.ID,
			FirstName:          agent.FirstName,
			LastName:           agent.LastName,
			IsActive:           agent.IsActive,
			CoconutMeatKg:      decimal.Zero,
			CoconutMeatAmount:  decimal.Zero,
			CoconutWaterLiters: decimal.Zero,
			CoconutWaterAmount: decimal.Zero,
			OtherAmount:        decimal.Zero,
		}
		if avatarOf != nil {
			row.Avatar = avatarOf(agent.Avatar)
		}
		if t, ok := targets[agent.ID]; ok {
			t := t
			row.TargetKg = &t
			totalTarget = totalTarget.Add(t)
			hasTarget = true
		}
		s, sold := sales[agent.ID]
		if sold {
			row.CoconutMeatKg = s.MeatKg
			row.CoconutMeatAmount = s.MeatAmount
			row.CoconutWaterLiters = s.WaterLiters
			row.CoconutWaterAmount = s.WaterAmount
			row.OtherAmount = s.OtherAmount
			row.BillCount = s.BillCount
		}
		if !agent.IsActive && !sold && row.TargetKg == nil {
			continue
		}
		row.AchievementPercent = achievement(row.CoconutMeatKg, row.TargetKg)

		resp.Totals.CoconutMeatKg = resp.Totals.CoconutMeatKg.Add(row.CoconutMeatKg)
		resp.Totals.CoconutMeatAmount = resp.Totals.CoconutMeatAmount.Add(row.CoconutMeatAmount)
		resp.Totals.CoconutWaterLiters = resp.Totals.CoconutWaterLiters.Add(row.CoconutWaterLiters)
		resp.Totals.CoconutWaterAmount = resp.Totals.CoconutWaterAmount.Add(row.CoconutWaterAmount)
		resp.Totals.OtherAmount = resp.Totals.OtherAmount.Add(row.OtherAmount)
		resp.Totals.BillCount += row.BillCount
		resp.Agents = append(resp.Agents, row)
	}

	if hasTarget {
		resp.Totals.TargetKg = &totalTarget
		resp.Totals.AchievementPercent = achievement(resp.Totals.CoconutMeatKg, &totalTarget)
	}
	return resp
}

// avatarURL turns a stored avatar object key into the URL the frontend
// loads ("" when unset) — the same files proxy the other images use.
func avatarURL(key string) string {
	if key == "" {
		return ""
	}
	return responses.FileURLBuilder(key)
}

// makeAgentResponse shapes an agent with their (single) store and the admin
// who created them. The national ID is left out — only the single-agent
// endpoints add it (withIdentity).
func makeAgentResponse(agent models.User, withIdentity bool) AgentResponse {
	resp := AgentResponse{
		ID:        agent.ID,
		FirstName: agent.FirstName,
		LastName:  agent.LastName,
		Email:     agent.Email,
		Phone:     agent.Phone,
		Address:   agent.Address,
		Avatar:    avatarURL(agent.Avatar),
		IsActive:  agent.IsActive,

		AgreementStatus: models.AgreementNone,
	}
	if withIdentity {
		resp.NationalID = agent.NationalID
	}
	if len(agent.Stores) > 0 {
		resp.Store = &AgentStoreRef{ID: agent.Stores[0].ID, Name: agent.Stores[0].Name}
	}
	if agent.CreatedByUser != nil {
		resp.CreatedBy = &AgentCreatorRef{
			ID:   agent.CreatedByUser.ID,
			Name: strings.TrimSpace(agent.CreatedByUser.FirstName + " " + agent.CreatedByUser.LastName),
		}
	}
	return resp
}
