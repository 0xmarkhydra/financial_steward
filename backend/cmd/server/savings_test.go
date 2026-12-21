package main

import (
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestGoalContributionRequiresLivingCosts(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 6e6}
	d.Preferences.Reserve = 1e6
	d.SavingsGoals = []finance.SavingsGoal{{Target: 12e6, DueDate: "2027-01-01"}}
	first := 3e6
	for _, trial := range []*float64{nil, &first} {
		card := monthlyGoalPlan(d, now, trial)
		text := reportReply(card).Message
		if !strings.HasSuffix(text, goalLivingPrompt) || strings.Contains(text, "Có thể dành ngay") || card.Amount == nil || *card.Amount != 6e6 {
			t.Fatal(text)
		}
	}
	d.Preferences.PlanConfigured = true
	if text := reportReply(monthlyGoalPlan(d, now, nil)).Message; !strings.Contains(text, "Có thể dành ngay: 5.000.000 ₫") || strings.Contains(text, goalLivingPrompt) {
		t.Fatal(text)
	}
	d.Preferences.PlanConfigured = false
	d.Preferences.Essentials = 4e6
	if text := reportReply(monthlyGoalPlan(d, now, nil)).Message; !strings.Contains(text, "Có thể dành ngay: 1.000.000 ₫") {
		t.Fatal(text)
	}
}
