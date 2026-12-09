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
		{BaseModel: models.BaseModel{ID: 1}, FirstName: "A", IsActive: true, Avatar: "user/avatar/a.png"},
		{BaseModel: models.BaseModel{ID: 2}, FirstName: "B", IsActive: true},
		{BaseModel: models.BaseModel{ID: 3}, FirstName: "Gone", IsActive: false},
		{BaseModel: models.BaseModel{ID: 4}, FirstName: "GoneButSold", IsActive: false},
	}
	targets := map[int]decimal.Decimal{1: dec("200")}
	sales := map[int]salesRow{
		1: {AgentID: 1, MeatKg: dec("120"), MeatAmount: dec("42000"), WaterLiters: dec("30.5"), WaterAmount: dec("1500"), OtherAmount: dec("0"), BillCount: 31},
		4: {AgentID: 4, MeatKg: dec("10"), MeatAmount: dec("1000"), BillCount: 1},
	}

	resp := buildDashboard("2026-12", agents, targets, sales, func(k string) string {
		if k == "" {
			return ""
		}
		return "/files/" + k
	})

	if len(resp.Agents) != 3 {
		t.Fatalf("rows = %d, want 3 (inactive agent without sales/target dropped)", len(resp.Agents))
	}
	a := resp.Agents[0]
	if a.AchievementPercent == nil || !a.AchievementPercent.Equal(dec("60")) {
		t.Errorf("A achievement = %v, want 60 (120 kg of 200 kg; water and baht excluded)", a.AchievementPercent)
	}
	if !a.CoconutWaterLiters.Equal(dec("30.5")) || !a.CoconutWaterAmount.Equal(dec("1500")) || !a.CoconutMeatAmount.Equal(dec("42000")) {
		t.Errorf("A water/amounts = %v L %v ฿ meat %v ฿", a.CoconutWaterLiters, a.CoconutWaterAmount, a.CoconutMeatAmount)
	}
	if a.Avatar != "/files/user/avatar/a.png" || resp.Agents[1].Avatar != "" {
		t.Errorf("avatars = %q / %q", a.Avatar, resp.Agents[1].Avatar)
	}
	b := resp.Agents[1]
	if b.TargetKg != nil || b.AchievementPercent != nil || !b.CoconutMeatKg.IsZero() {
		t.Errorf("B without target/sales = %+v", b)
	}
	if resp.Agents[2].AgentID != 4 {
		t.Errorf("inactive agent with sales should stay")
	}
	if !resp.Totals.CoconutMeatKg.Equal(dec("130")) || resp.Totals.BillCount != 32 || !resp.Totals.CoconutWaterLiters.Equal(dec("30.5")) {
		t.Errorf("totals = %+v", resp.Totals)
	}
	if resp.Totals.TargetKg == nil || !resp.Totals.TargetKg.Equal(dec("200")) {
		t.Errorf("total target = %v", resp.Totals.TargetKg)
	}
}

func TestAchievementZeroTarget(t *testing.T) {
	zero := decimal.Zero
	if achievement(dec("100"), &zero) != nil {
		t.Error("zero target should have no achievement")
	}
}

func TestMakeAgentResponseHidesNationalIDUnlessAsked(t *testing.T) {
	agent := models.User{
		BaseModel:     models.BaseModel{ID: 5},
		FirstName:     "สมชาย",
		LastName:      "ใจดี",
		NationalID:    "1101700230708",
		CreatedByUser: &models.User{BaseModel: models.BaseModel{ID: 1}, FirstName: "Admin", LastName: "One"},
	}
	if got := makeAgentResponse(agent, false); got.NationalID != "" {
		t.Errorf("list response leaked the national ID: %q", got.NationalID)
	}
	full := makeAgentResponse(agent, true)
	if full.NationalID != "1101700230708" {
		t.Errorf("detail response national ID = %q", full.NationalID)
	}
	if full.CreatedBy == nil || full.CreatedBy.Name != "Admin One" {
		t.Errorf("createdBy = %+v", full.CreatedBy)
	}
	old := makeAgentResponse(models.User{BaseModel: models.BaseModel{ID: 6}}, true)
	if old.CreatedBy != nil {
		t.Errorf("agent without a recorded creator should have null createdBy")
	}
}
