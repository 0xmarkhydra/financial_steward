package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestMCPMonthEndAndSortedUpcoming(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "card", Name: "Thẻ A", Kind: "card", Original: 2000000, Balance: 2000000, Minimum: 100000, DueDay: 31, CreatedAt: "2026-01-01"}}
	d.Rollovers = []finance.Rollover{{ID: "roll1", DebtID: "card", Kind: "card", DueDate: "2026-02-02", Amount: 500000, Funding: "own", Status: "planned"}}
	now := time.Date(2026, 1, 31, 12, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	output := mcpFinanceOutputAt(d, "list_upcoming_payments", now).(map[string]any)
	raw, err := json.Marshal(output["deadlines"])
	if err != nil {
		t.Fatal(err)
	}
	var deadlines []struct {
		Name   string  `json:"name"`
		Date   string  `json:"date"`
		Amount float64 `json:"amount"`
		Kind   string  `json:"kind"`
	}
	if err := json.Unmarshal(raw, &deadlines); err != nil {
		t.Fatal(err)
	}
	if len(deadlines) != 3 {
		t.Fatalf("expected Jan 31, Feb 2 and Feb 28; got %#v", deadlines)
	}
	if deadlines[0].Date != "2026-01-31" || deadlines[1].Date != "2026-02-02" || deadlines[2].Date != "2026-02-28" {
		t.Fatalf("wrong dates/order: %#v", deadlines)
	}
	if deadlines[1].Name != "Đáo hạn: Thẻ A" {
		t.Fatalf("rollover name must not leak raw internal id: %q", deadlines[1].Name)
	}
}
func TestMCPBudgetShortfall(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10000000
	d.Preferences.Essentials = 7000000
	d.Preferences.Reserve = 1000000
	d.Debts = []finance.Debt{{ID: "loan", Name: "Vay", Kind: "bank", Original: 3000000, Balance: 3000000, Minimum: 2500000, DueDay: 10, CreatedAt: "2026-01-01"}}
	output := mcpFinanceOutputAt(d, "suggest_spending_budget", time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)).(map[string]any)
	if output["discretionaryMonthlyBudget"].(float64) != 0 || output["minimumPaymentShortfall"].(float64) != 500000 {
		t.Fatalf("wrong budget computation: %#v", output)
	}
}

func TestLoanProceedsAreNotIncome(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "a", Origin: "new_cash", CreatedAt: "2026-12-01", Original: 5e6, CashReceived: 4.8e6, InterestFree: true},
		{ID: "b", Origin: "new_cash", CreatedAt: "2026-12-21", Original: 3e6, CashReceived: 3e6},
		{ID: "c", Origin: "new_cash", CreatedAt: "2026-11-30", Original: 1e6, CashReceived: 1e6},
		{ID: "d", Origin: "opening_spent", CreatedAt: "2026-12-01", Original: 4e6},
	}
	r := mcpFinanceOutputAt(d, "get_financial_summary", time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC)).(map[string]any)
	if r["monthBorrowedPrincipal"] != 8e6 || r["monthBorrowedCash"] != 7.8e6 || r["monthDisbursementDifference"] != 2e5 || r["monthIncomeRecorded"] != 0.0 || r["monthNetRecorded"] != 7.8e6 {
		t.Fatal(r)
	}
}

func TestIncomeQuestionScope(t *testing.T) {
	for _, q := range []string{"Tháng này mình kiếm được bao nhiêu?", "Thu nhập tháng này", "Vậy thu nhập thật tháng này là bao nhiêu?"} {
		if !incomeQuestion.MatchString(normalizedQuestion(q)) {
			t.Error(q)
		}
	}
	for _, q := range []string{"Thu nhập tháng này 12 triệu", "Thu nhập tháng này dự kiến bao nhiêu?", "Thu nhập tháng này tăng bao nhiêu so với tháng trước?", "Lương tháng này bao nhiêu?"} {
		if incomeQuestion.MatchString(normalizedQuestion(q)) {
			t.Error(q)
		}
	}
}

func TestPreviousIncomeAtMonthBoundary(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{Type: "income", Date: "2024-02-29", Amount: 7e6},
		{Type: "income", Date: "2024-03-01", Amount: 9e6},
	}
	for _, day := range []int{1, 31} {
		now := time.Date(2024, 3, day, 0, 0, 0, 0, spendZone)
		c := monthSummaryReply(d, now, incomeTitle, true).report
		if c.Date != "2024-02-29" || *c.Amount != 7e6 {
			t.Fatal(c)
		}
	}
}

func TestFlowBridge(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{Type: "income", Date: "2026-12-01", Amount: 1e6},
		{Type: "expense", Date: "2026-12-02", Amount: 500000, CardID: "card", ID: "order"},
		{Type: "income", Date: "2026-12-03", Amount: 200000, CardID: "card", RefundOf: "order"},
	}
	d.Transfers = []finance.Transfer{{Date: "2026-12-04", Amount: 1e6, Fee: 5000}}
	d.Payments = []finance.Payment{{Date: "2026-12-05", DebtID: "card", Principal: 300000, Interest: 10000, Fee: 5000}}
	c := monthSummaryReply(d, time.Date(2026, 12, 21, 0, 0, 0, 0, spendZone), flowTitle, false).report
	var total float64
	for _, row := range c.Rows[2:] {
		total += row.Amount
	}
	if *c.Amount != 680000 || c.Rows[1].Amount != 320000 || c.Rows[2].Amount != 680000 || total != *c.Amount {
		t.Fatal(c)
	}
}

func TestMCPBudgetUnknownVsZero(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-15", Amount: 5e6}
	for _, tc := range []struct {
		income, living, reserve float64
		configured              bool
		question                string
	}{
		{0, 0, 0, false, planIncome},
		{12e6, 0, 0, false, planLiving},
		{12e6, 2e6, 0, false, planReserve},
		{12e6, 2e6, 1e6, false, planUnlisted},
		{0, 0, 0, true, planUnlisted},
	} {
		p := &d.Preferences
		p.MonthlyIncome, p.Essentials, p.Reserve, p.PlanConfigured = tc.income, tc.living, tc.reserve, tc.configured
		out := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
		card := reportCard("suggest_spending_budget", out, d)
		if out["configuredIncome"] != (tc.income > 0 || tc.configured) || out["configuredEssentials"] != (tc.living > 0 || tc.configured) || out["configuredReserve"] != (tc.reserve > 0 || tc.configured) || out["monthlyPlanQuestion"] != tc.question {
			t.Fatal(tc, out)
		}
		if card.Amount == nil || *card.Amount != 5e6-tc.living-tc.reserve || (card.Status == "Tạm tính") != (tc.question != "") || !strings.Contains(card.Detail, tc.question) {
			t.Fatal(tc, card)
		}
	}
}
