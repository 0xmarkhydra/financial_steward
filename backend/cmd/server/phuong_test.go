package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestPhuongCashDateAndPrepayment(t *testing.T) {
	d := finance.Empty()
	inc, net := 50000.0, 900000.0
	d.PhuongGroups = []finance.PhuongGroup{{ID: "group", Name: "Mai", Role: "member", Status: "active", StartDate: "2026-12-10", Cycle: "daily", Rounds: 3, Contribution: 100000, ShareCount: 2, PayoutPlans: []finance.PhuongPayoutPlan{{ShareIndex: 1, Round: 1, ExpectedNet: &net, ExpectedIncrement: &inc, CoversRound: true}}}}
	d.PhuongEntries = []finance.PhuongEntry{
		{ID: "1", GroupID: "group", Kind: "payout", Round: 1, ShareIndex: 1, Date: "2026-12-10", Amount: net, PostPayoutIncrement: &inc, CoversRound: true},
		{ID: "2", GroupID: "group", Kind: "contribution", Round: 2, Date: "2026-12-09", Amount: 70000},
		{ID: "3", GroupID: "group", Kind: "contribution", Round: 2, Date: "2026-12-11", Amount: 180000},
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, spendZone)
	rows := paymentSchedule(d, now, true)
	if len(rows) != 3 || rows[0].Amount != net || rows[1].Amount != 180000 || rows[2].Amount != 250000 || monthlyPhuongCommitment(d, now) != 600000 {
		t.Fatal(rows)
	}
	now = now.AddDate(0, 0, 2)
	rows = paymentSchedule(d, now, true)
	if len(rows) != 1 || rows[0].Amount != 250000 || monthlyPhuongCommitment(d, now) != 700000 {
		t.Fatal(rows)
	}
}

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

func TestPhuongV2ForecastAndSettlement(t *testing.T) {
	d := finance.Empty()
	loc := time.FixedZone("ICT", 7*3600)
	net, inc, inc2 := 140000000.0, 3000000.0, 2000000.0
	g := finance.PhuongGroup{ID: "g", Name: "Synthetic", Role: "member", Contribution: 10000000, ShareCount: 2, Cycle: "monthly", IntervalMonths: 3, AnchorRound: 2, StartDate: "2027-01-20", Rounds: 8, Status: "active", PayoutPlans: []finance.PhuongPayoutPlan{{ShareIndex: 1, Round: 2, ExpectedNet: &net, ExpectedIncrement: &inc, CoversRound: true}}}
	d.PhuongGroups = []finance.PhuongGroup{g}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	for round, want := range map[int]string{1: "2026-10-20", 2: "2027-01-20", 3: "2027-04-20"} {
		day, err := phuongDate(g, round, loc)
		if err != nil || day.Format("2006-01-02") != want {
			t.Fatal(day, err)
		}
	}
	p := phuongProjectRound(g, nil, 2)
	if p.ExpectedIn != net || p.ExpectedOut != 0 || p.ActualRemaining != 20000000 {
		t.Fatal(p)
	}
	p = phuongProjectRound(g, nil, 3)
	if p.ExpectedOut != 23000000 || p.ConfirmedGross != 20000000 {
		t.Fatal(p)
	}
	if finance.CashMovement(d, "2027-01-01", "2027-01-31").Net != 0 {
		t.Fatal("forecast changed cash")
	}
	e := finance.PhuongEntry{ID: "p", GroupID: "g", ShareIndex: 1, Round: 2, Kind: "payout", Date: "2027-01-20", Amount: net, CoversRound: true, PostPayoutIncrement: &inc}
	d.PhuongEntries = append(d.PhuongEntries, e)
	p = phuongProjectRound(g, d.PhuongEntries, 2)
	if p.ExpectedOut != 0 || p.ExpectedIn != 0 || p.ActualRemaining != 0 {
		t.Fatal(p)
	}
	if finance.CashMovement(d, "2027-01-01", "2027-01-31").Net != net {
		t.Fatal("net payout not exactly once")
	}
	p = phuongProjectRound(g, d.PhuongEntries, 3)
	if p.ConfirmedGross != 23000000 || p.ExpectedOut != 23000000 {
		t.Fatal(p)
	}
	d.PhuongEntries = append(d.PhuongEntries, finance.PhuongEntry{ID: "p2", GroupID: "g", ShareIndex: 2, Round: 4, Kind: "payout", Date: "2027-07-20", Amount: 100000000, PostPayoutIncrement: &inc2})
	if p = phuongProjectRound(g, d.PhuongEntries, 5); p.ExpectedOut != 25000000 {
		t.Fatal(p)
	}
}

func TestPhuongV2FixedDaysAndDraft(t *testing.T) {
	d := finance.Empty()
	g := finance.PhuongGroup{ID: "g", Name: "Synthetic", Role: "member", Contribution: 1000000, Cycle: "monthly", MonthlyDays: []int{2, 12, 22}, AnchorRound: 3, StartDate: "2026-12-22", Status: "draft"}
	d.PhuongGroups = []finance.PhuongGroup{g}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	for round, want := range map[int]string{1: "2026-12-02", 2: "2026-12-12", 3: "2026-12-22", 4: "2027-01-02", 5: "2027-01-12", 6: "2027-01-22"} {
		day, err := phuongDate(g, round, time.UTC)
		if err != nil || day.Format("2006-01-02") != want {
			t.Fatal(day, err)
		}
	}
}

func TestPhuongV2MCPActivationAndActualGuards(t *testing.T) {
	d := finance.Empty()
	call := func(name, id string, args map[string]any) error {
		args["requestKey"] = "test-" + id
		_, err := applyMCPWrite(&d, name, args, id, "2027-01-20")
		return err
	}
	if err := call("create_phuong_group", "group001", map[string]any{"name": "Synthetic", "role": "member", "contribution": float64(10000000), "cycle": "monthly", "intervalMonths": float64(3), "shareCount": float64(2), "status": "draft"}); err != nil {
		t.Fatal(err)
	}
	if err := call("set_phuong_payout_plan", "plan001", map[string]any{"groupId": "group001", "shareIndex": float64(1), "round": float64(2), "expectedNet": float64(140000000), "expectedIncrement": float64(3000000), "coversRound": true}); err != nil {
		t.Fatal(err)
	}
	d.CashPlans = []finance.CashPlan{{ID: "receipt", Title: "Legacy", Direction: "in", Amount: 140000000, DueDate: "2027-01-20", Status: "planned"}, {ID: "pay", Title: "Legacy", Direction: "out", Amount: 23000000, DueDate: "2027-04-20", Status: "planned"}}
	if err := call("activate_phuong_group", "act001", map[string]any{"groupId": "group001", "startDate": "2027-01-20", "anchorRound": float64(2), "rounds": float64(8), "legacyPlanLinks": []any{map[string]any{"planId": "receipt", "round": float64(2), "shareIndex": float64(1)}, map[string]any{"planId": "pay", "round": float64(3)}}}); err != nil {
		t.Fatal(err)
	}
	for _, p := range d.CashPlans {
		if p.Status != "cancelled" {
			t.Fatal(p)
		}
	}
	if err := call("record_phuong_entry", "paid001", map[string]any{"groupId": "group001", "round": float64(2), "kind": "payout", "shareIndex": float64(1), "amount": float64(140000000), "postPayoutIncrement": float64(3000000), "coversRound": true}); err != nil {
		t.Fatal(err)
	}
	if err := call("record_phuong_entry", "paid002", map[string]any{"groupId": "group001", "round": float64(2), "kind": "payout", "shareIndex": float64(1), "amount": float64(140000000), "postPayoutIncrement": float64(3000000), "coversRound": true}); err == nil {
		t.Fatal("duplicate payout allowed")
	}
	if err := call("record_phuong_entry", "paid003", map[string]any{"groupId": "group001", "round": float64(2), "kind": "contribution", "amount": float64(20000000)}); err == nil {
		t.Fatal("double contribution allowed")
	}
	if len(d.PhuongEntries) != 1 {
		t.Fatal(d.PhuongEntries)
	}
}

func TestPhuongRateWithoutPayout(t *testing.T) {
	d := finance.Empty()
	d.PhuongGroups = []finance.PhuongGroup{{ID: "g", Name: "Mai", Status: "active", Role: "member", Contribution: 500000, ShareCount: 2, StartDate: "2026-10-22", MonthlyDays: []int{2, 12, 22}, Cycle: "monthly", Rounds: 12}}
	set := func(round, amount float64) error {
		_, err := applyMCPWrite(&d, "set_phuong_contribution", map[string]any{"requestKey": "rate-test", "groupId": "g", "round": round, "amount": amount}, "rate", "2026-12-29")
		return err
	}
	if set(13, 1e6) == nil || set(3, 0) == nil {
		t.Fatal("invalid rate")
	}
	if set(8, 12e5) != nil || set(3, 115e4) != nil || set(3, 11e5) != nil {
		t.Fatal("rate change failed")
	}
	g := d.PhuongGroups[0]
	if len(g.Rates) != 2 || len(d.PhuongEntries) != 0 || phuongRoundAmount(g, nil, 2) != 1e6 || phuongRoundAmount(g, nil, 8) != 12e5 || monthlyPhuongCommitment(d, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) != 33e5 {
		t.Fatal(g)
	}
	inc := 1e5
	entries := []finance.PhuongEntry{{GroupID: "g", Kind: "payout", Round: 2, PostPayoutIncrement: &inc}, {GroupID: "g", Kind: "contribution", Round: 3, Amount: 4e5}}
	if phuongProjectRound(g, entries, 3).ExpectedOut != 7e5 {
		t.Fatal("double increment or partial payment lost")
	}
	entries = append(entries, finance.PhuongEntry{GroupID: "g", Kind: "payout", Round: 4, ShareIndex: 2, PostPayoutIncrement: &inc})
	if phuongRoundAmount(g, entries, 5) != 12e5 {
		t.Fatal("second share increment lost")
	}
}
