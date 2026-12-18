package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestCashRoom(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 30e6
	d.Preferences.Essentials = 2e6
	d.Preferences.Reserve = 1e6
	q := "còn bao nhiêu tiền tiêu được"
	if reply := roomReply(d, now, q); reply.Message != askCash || reply.report != nil {
		t.Fatal(reply)
	}
	d.CashOpening = &finance.CashOpening{Amount: 10e6, Date: "2026-12-01"}
	d.Transactions = []finance.Transaction{
		{Date: "2026-12-10", ID: "x", Type: "expense", Need: "essential", Amount: 1e6},
		{Date: "2026-12-12", RefundOf: "x", Type: "income", Need: "essential", Amount: 2e5},
	}
	d.Debts = []finance.Debt{{ID: "d", Minimum: 2e6, DueDay: 15, Balance: 5e6, Original: 5.5e6, CreatedAt: "2026-12-01"}}
	d.Payments = []finance.Payment{{DebtID: "d", Date: "2026-12-15", Principal: 5e5}}
	d.CashPlans = []finance.CashPlan{
		{Status: "planned", Direction: "out", DueDate: "2026-11-30", Amount: 3e5},
		{Status: "planned", Direction: "in", DueDate: "2026-12-31", Amount: 4e6},
		{Status: "planned", Direction: "in", DueDate: "2026-12-01", Amount: 9e6},
		{Status: "planned", Direction: "out", DueDate: "2027-01-01", Amount: 8e6},
	}
	r := calculateRoom(d, now)
	if *r.Cash != 8.7e6 || r.Due != 1.8e6 || r.Overdue != r.Due || r.Essentials != 1.2e6 || *r.Spendable != 4.7e6 || *r.Forecast != 10.9e6 {
		t.Fatal(r)
	}
	if *roomReply(d, now, "cuối tháng").report.Amount != 10.9e6 {
		t.Fatal("wrong forecast")
	}
	d.Preferences.Reserve = 9e6
	if r := calculateRoom(d, now); *r.Spendable != 0 || *r.Left != -3.3e6 {
		t.Fatal(r)
	}
	d.Debts = append(d.Debts, finance.Debt{ID: "card", Name: "secretName", Kind: "card", Balance: 4e6})
	out := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
	raw, _ := json.Marshal(cardResult("suggest_spending_budget", out, &d))
	if out["cashRoom"].(cashRoom).Spendable != nil || strings.Contains(string(raw), "secretName") || !strings.Contains(roomReply(d, now, q).Message, "sao kê") {
		t.Fatal(string(raw))
	}
	d.Debts[1].CardStatements = []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-24", MinimumDue: 1e6, Method: "rollover", RolloverFee: 5e4}}
	if r := calculateRoom(d, now); r.Due != 1.85e6 || r.Spendable != nil {
		t.Fatal(r)
	}
}

func TestRoomIntent(t *testing.T) {
	for _, q := range []string{"Còn bao nhiêu tiền tiêu được?", "Tháng này tôi còn có thể chi bao nhiêu?", "Cuối tháng còn bao nhiêu?", "Mình còn được tiêu bao nhiêu?"} {
		if !roomQuestion.MatchString(normalizedQuestion(q)) {
			t.Fatal(q)
		}
		if _, ok := spendThread([]aiMessage{{"user", q}}); ok {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"còn phải chi bao nhiêu", "nếu vay 5 triệu cuối tháng còn bao nhiêu", "còn bao nhiêu tiền", "chi 20k"} {
		if roomQuestion.MatchString(q) {
			t.Fatal(q)
		}
	}
}
