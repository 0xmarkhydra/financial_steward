package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestDebtOverviewCutoff(t *testing.T) {
	d := finance.Data{Debts: []finance.Debt{
		{ID: "a", Name: "Lan", Balance: 0, APR: 12},
		{Name: "Thẻ A", Kind: "card", Balance: 500, APR: 12},
		{Name: "Đã trả", APR: 45},
		{Name: "Chưa vay", CreatedAt: "2026-12-03", Balance: 800, APR: 55},
		{Name: "Góp", Original: 1000, Balance: 700, InterestExpected: 30},
		{Name: "Hà", Balance: 600},
	}, Payments: []finance.Payment{{DebtID: "a", Date: "2026-12-02", Principal: 300}}}
	r := debtOverview(d, "2026-12-01")
	if *r.report.Amount != 2100 || len(r.report.Rows) != 4 || !strings.Contains(r.Message, "Lan, Thẻ A (12%/năm)") || !strings.Contains(r.Message, "1 khoản chỉ có lãi ước tính") || !strings.Contains(r.Message, "1 khoản chưa rõ") {
		t.Fatal(r.Message)
	}
}

func TestExtraDebtPlan(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, spendZone)
	today := "2026-12-28"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: today, Amount: 10e6}
	d.Preferences.Essentials = 3e6
	d.Preferences.Reserve = 1e6
	d.Debts = []finance.Debt{{ID: "a", Name: "Lan", Balance: 1e6, InterestFree: true}, {ID: "b", Name: "Nam", Balance: 6e6, APR: 15}}
	d.CashPlans = []finance.CashPlan{{Title: "Nhà", Direction: "out", Status: "planned", DueDate: "2027-01-02", Amount: 2e6}, {Title: "Lương", Direction: "in", Status: "planned", DueDate: "2026-12-30", Amount: 20e6}}
	plan := func() aiProposal { return extraDebtPlan(d, today, spendingRoom(d, now), true) }
	r := plan()
	if *r.report.Amount != 4e6 || !strings.Contains(r.Message, "Nam trước") || *mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)["extraDebtRoom"].(*float64) != *r.report.Amount {
		t.Fatal(r.Message)
	}
	d.Debts[0].InterestFree = false
	if !strings.Contains(plan().Message, "Khoản Lan có lãi") {
		t.Fatal(plan().Message)
	}
	d.Preferences.Strategy = "snowball"
	if !strings.Contains(plan().Message, "Lan trước") {
		t.Fatal(plan().Message)
	}
	d.CashOpening.Amount = 5e6
	if !strings.Contains(plan().Message, "thiếu 1.000.000 ₫") || *plan().report.Amount != 0 {
		t.Fatal(plan().Message)
	}
}

func TestExtraDebtExcludesReservedStatements(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, spendZone)
	const today = "2026-12-30"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: today, Amount: 12e6}
	d.Preferences.Essentials = 1e6
	d.Debts = []finance.Debt{
		{ID: "card", Name: "Thẻ", Kind: "card", Balance: 4e6, APR: 36, DueDay: 31,
			CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-31", StatementBalance: 5e6, MinimumDue: 5e5, Method: "minimum"}}},
		{ID: "loan", Name: "Minh", Kind: "personal", Balance: 2e6, APR: 15, RepaymentType: "flexible"},
	}
	d.Payments = []finance.Payment{{DebtID: "card", Period: "2026-12", Date: today, Principal: 1e6}}
	plan := func() string { return extraDebtPlan(d, today, spendingRoom(d, now), true).Message }
	if got := plan(); !strings.Contains(got, "Minh trước") || !strings.Contains(got, "6.000.000 ₫") {
		t.Fatal(got)
	}
	d.Preferences.Strategy = "snowball"
	d.Debts[0].Balance = 5e6
	if got := plan(); !strings.Contains(got, "Thẻ trước") {
		t.Fatal(got)
	}
	d.Debts = d.Debts[:1]
	d.Debts[0].Balance = 4e6
	if got := plan(); !strings.Contains(got, "Đã giữ đủ tiền") {
		t.Fatal(got)
	}
	d.Debts[0].CardStatements[0].StatementBalance = 1e6
	d.Debts[0].CardStatements = append(d.Debts[0].CardStatements, finance.CardStatement{
		Period: "2027-01", DueDate: "2027-01-02", StatementBalance: 4e6, MinimumDue: 4e5, Method: "minimum",
	})
	if got := plan(); !strings.Contains(got, "Đã giữ đủ tiền") {
		t.Fatal(got)
	}
}

func TestExtraDebtExcludesReservedInstallmentPrincipal(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, spendZone)
	const today = "2026-12-30"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: today, Amount: 12e6}
	d.Preferences.Essentials = 1e6
	d.Debts = []finance.Debt{
		{ID: "bank", Name: "Ngân hàng", Kind: "bank", CreatedAt: "2026-11-01", Original: 2e6, Balance: 1.5e6, APR: 36, RepaymentType: "installment",
			Installments: []finance.Installment{
				{Date: today, Principal: 1e6, Interest: 1e5, Fee: 5e4},
				{Date: "2026-12-31", Principal: 1e6},
			}},
		{ID: "loan", Name: "Minh", Kind: "personal", Balance: 1.1e6, APR: 15, RepaymentType: "flexible"},
	}
	d.Payments = []finance.Payment{{DebtID: "bank", Date: today, Principal: 5e5}}
	plan := func() string { return extraDebtPlan(d, today, spendingRoom(d, now), true).Message }
	if got := plan(); !strings.Contains(got, "Minh trước") {
		t.Fatal(got)
	}
	d.Debts[0].Installments[1].Date = "2027-01-06"
	if got := plan(); !strings.Contains(got, "Minh trước") {
		t.Fatal(got)
	}
	d.Preferences.Strategy = "snowball"
	d.Debts[0].Installments[1].Date = "2027-01-07"
	if got := plan(); !strings.Contains(got, "Ngân hàng trước") {
		t.Fatal(got)
	}
	d.Debts[1].Balance = 9e5
	if got := plan(); !strings.Contains(got, "Minh trước") {
		t.Fatal(got)
	}
	d.Debts = d.Debts[:1]
	d.Debts[0].Installments[1].Date = "2026-12-31"
	if got := plan(); !strings.Contains(got, "Đã giữ đủ tiền") {
		t.Fatal(got)
	}
}

func TestExtraDebtFinalInstallmentAndPrincipalCap(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, spendZone)
	const today = "2026-12-31"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: today, Amount: 12e6}
	d.Debts = []finance.Debt{
		{ID: "a", Name: "Bank", Kind: "bank", CreatedAt: "2026-12-01", Original: 5e6, Balance: 4e6, Minimum: 5.5e6, DueDay: 7, APR: 36, RepaymentType: "installment", FixedPlan: &finance.FixedPlan{FirstDueDate: "2027-01-07", Months: 1, LastPayment: 5.5e6, Fees: 1e5}},
		{ID: "b", Name: "Loan", Kind: "personal", CreatedAt: today, Balance: 2e6, APR: 15, RepaymentType: "flexible"},
	}
	d.Payments = []finance.Payment{{DebtID: "a", Date: today, Period: "2027-01", Principal: 1e6, Interest: 1e5}}
	plan := func() aiProposal { return extraDebtPlan(d, today, spendingRoom(d, now), true) }
	if got := plan(); !strings.Contains(got.Message, "Loan trước") || !strings.Contains(got.Message, "Giới hạn trả thêm cho Loan: 2.000.000") {
		t.Fatal(got.Message)
	}
	d.Debts[0].FixedPlan.FirstDueDate = "2027-01-08"
	d.Debts[0].DueDay = 8
	if got := plan(); !strings.Contains(got.Message, "Bank trước") || strings.Contains(got.Message, "Giới hạn trả thêm") {
		t.Fatal(got.Message)
	}
	d.Payments = nil
	d.Debts[0] = finance.Debt{ID: "a", Name: "Family", Kind: "personal", CreatedAt: "2026-12-01", Original: 3e6, Balance: 3e6, Minimum: 2e6, DueDay: 31, InterestFree: true, RepaymentType: "installment"}
	d.Preferences.Strategy = "snowball"
	if got := plan(); !strings.Contains(got.Message, "Giới hạn trả thêm cho Family: 1.000.000") {
		t.Fatal(got.Message)
	}
}

func TestDebtTrialAnswers(t *testing.T) {
	h := []aiMessage{{Role: "user", Content: "Trả thêm khoản nào?"}, {Role: "assistant", Content: debtCashPrompt}, {Role: "user", Content: "8 triệu"}, {Role: "assistant", Content: debtLivingPrompt}, {Role: "user", Content: "0"}}
	cash, living := debtTrialAnswers(h)
	if cash == nil || *cash != 8e6 || living == nil || *living != 0 {
		t.Fatal(cash, living)
	}
	for _, q := range []string{"3 triệu?", "ăn trưa 70k", "chuyển 3 triệu", "3 triệu USD"} {
		h[4].Content = q
		if a, b := debtTrialAnswers(h); a != nil || b != nil {
			t.Fatal(q)
		}
	}
}
