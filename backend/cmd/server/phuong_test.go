package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestDailyPhuongCommitmentsAndMCPBudget(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10000000
	d.Preferences.Essentials = 3000000
	d.Preferences.Reserve = 1000000
	d.PhuongGroups = []finance.PhuongGroup{{ID: "day", Name: "Dây phường ngày", Role: "member", Contribution: 200000, Cycle: "daily",
		StartDate: "2026-10-12", Rounds: 30, PayoutRound: 12, Status: "active"}}
	d.PhuongEntries = []finance.PhuongEntry{{ID: "first", GroupID: "day", Date: "2026-10-12", Round: 1, Kind: "contribution", Amount: 200000}}
	d.AgentChat = []finance.AgentMessage{{ID: "a", Role: "user", Content: "Tôi chơi phường ngày", CreatedAt: "2026-10-12"}}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 12, 12, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	if n := monthlyPhuongCommitment(d, now); n != 4000000 {
		t.Fatalf("October needs 20 rounds, got %v", n)
	}
	result := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
	if result["phuongCommitmentThisMonth"].(float64) != 4000000 {
		t.Fatal(result)
	}
	if result["discretionaryMonthlyBudget"].(float64) != 2000000 {
		t.Fatal(result)
	}
	d.PhuongGroups[0].Cycle = "invalid"
	if err := d.Validate(); err == nil {
		t.Fatal("illegal cycle accepted")
	}
}
func TestPhuongJournalRecordsNotChat(t *testing.T) {
	d := finance.Empty()
	d.PhuongGroups = []finance.PhuongGroup{{ID: "group", Name: "Dây A", Role: "member", Contribution: 100000, Cycle: "daily", StartDate: "2026-10-12", Rounds: 30, Status: "active"}}
	d.AgentChat = []finance.AgentMessage{{ID: "secret", Role: "user", Content: "Private chat text", CreatedAt: "2026-10-12"}}
	changes := financeStateChanges(finance.Empty(), d)
	if len(changes) != 1 || changes[0].Kind != "phuong_group" {
		t.Fatal(changes)
	}
}
func TestCustomPhuongIntervalsAndShares(t *testing.T) {
	d := finance.Empty()
	g := finance.PhuongGroup{ID: "g", Name: "Test shares", Role: "member", Contribution: 10000000, Cycle: "monthly", IntervalMonths: 3, ShareCount: 2, StartDate: "2026-10-20", Rounds: 16, Status: "active"}
	d.PhuongGroups = []finance.PhuongGroup{g}
	loc := time.FixedZone("ICT", 7*3600)
	date, err := phuongDate(g, 2, loc)
	if err != nil || date.Format("2006-01-02") != "2027-01-20" {
		t.Fatal(date, err)
	}
	daily := g
	daily.IntervalMonths = 0
	daily.IntervalDays = 10
	daily.StartDate = "2026-12-02"
	date, err = phuongDate(daily, 4, loc)
	if err != nil || date.Format("2006-01-02") != "2027-01-01" {
		t.Fatal(date, err)
	}
	if got := phuongRoundAmount(g, d.PhuongEntries, 3); got != 20000000 {
		t.Fatal(got)
	}
	inc := 3000000.0
	d.PhuongEntries = []finance.PhuongEntry{{ID: "p", GroupID: "g", Round: 2, Date: "2027-01-20", Kind: "payout", Amount: 140000000, ShareIndex: 1, PostPayoutIncrement: &inc, WithheldContribution: 20000000}}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := phuongRoundRemaining(g, d.PhuongEntries, 2); got != 0 {
		t.Fatal(got)
	}
	if got := phuongRoundAmount(g, d.PhuongEntries, 3); got != 23000000 {
		t.Fatal(got)
	}
	if got := monthlyPhuongCommitment(d, time.Date(2027, 4, 1, 0, 0, 0, 0, loc)); got != 23000000 {
		t.Fatal(got)
	}
	duplicate := d.PhuongEntries[0]
	duplicate.ID = "other"
	d.PhuongEntries = append(d.PhuongEntries, duplicate)
	if err := d.Validate(); err == nil {
		t.Fatal("duplicate share payout accepted")
	}
}
