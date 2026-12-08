package agent_module

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func TestParsePeriod(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)

	period, from, to, prev, err := parsePeriod("", now)
	if err != nil || period != "2026-12" || prev != "2026-11" {
		t.Fatalf("default period = %q prev %q err %v", period, prev, err)
	}
	if !from.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)) || !to.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("bounds = %v .. %v", from, to)
	}

	if _, _, _, prev, err := parsePeriod("2026-01", now); err != nil || prev != "2025-12" {
		t.Fatalf("january prev = %q err %v", prev, err)
	}

	for _, bad := range []string{"2026-13", "2026-1", "26-12", "2026/12", "abc"} {
		if _, _, _, _, err := parsePeriod(bad, now); err == nil {
			t.Errorf("parsePeriod(%q) accepted", bad)
		}
	}
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestBuildDashboard(t *testing.T) {
	agents := []models.User{
		{BaseModel: models.BaseModel{ID: 1}, FirstName: "A", IsActive: true},
		{BaseModel: models.BaseModel{ID: 2}, FirstName: "B", IsActive: true},
		{BaseModel: models.BaseModel{ID: 3}, FirstName: "Gone", IsActive: false},
		{BaseModel: models.BaseModel{ID: 4}, FirstName: "GoneButSold", IsActive: false},
	}
	targets := map[int]decimal.Decimal{1: dec("50000")}
	sales := map[int]salesRow{
		1: {AgentID: 1, CoconutMeat: dec("42000"), CoconutWater: dec("12000"), Other: dec("0"), BillCount: 31},
		4: {AgentID: 4, CoconutMeat: dec("1000"), CoconutWater: dec("0"), Other: dec("0"), BillCount: 1},
	}

	resp := buildDashboard("2026-12", agents, targets, sales)

	if len(resp.Agents) != 3 {
		t.Fatalf("rows = %d, want 3 (inactive agent without sales/target dropped)", len(resp.Agents))
	}
	a := resp.Agents[0]
	if a.AchievementPercent == nil || !a.AchievementPercent.Equal(dec("84")) {
		t.Errorf("A achievement = %v, want 84 (meat only, water excluded)", a.AchievementPercent)
	}
	if !a.CoconutWaterAmount.Equal(dec("12000")) {
		t.Errorf("A water = %v", a.CoconutWaterAmount)
	}
	b := resp.Agents[1]
	if b.TargetAmount != nil || b.AchievementPercent != nil || !b.CoconutMeatAmount.IsZero() {
		t.Errorf("B without target/sales = %+v", b)
	}
	if resp.Agents[2].AgentID != 4 {
		t.Errorf("inactive agent with sales should stay")
	}
	if !resp.Totals.CoconutMeatAmount.Equal(dec("43000")) || resp.Totals.BillCount != 32 {
		t.Errorf("totals = %+v", resp.Totals)
	}
	if resp.Totals.TargetAmount == nil || !resp.Totals.TargetAmount.Equal(dec("50000")) {
		t.Errorf("total target = %v", resp.Totals.TargetAmount)
	}
}

func TestAchievementZeroTarget(t *testing.T) {
	zero := decimal.Zero
	if achievement(dec("100"), &zero) != nil {
		t.Error("zero target should have no achievement")
	}
}
