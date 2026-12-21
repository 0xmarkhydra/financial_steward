package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestAIFinanceSummary(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{ID: "private-id", Type: "expense", Amount: 60000, Date: "2026-12-14", Note: "private-note", Category: "private-category"},
		{Type: "expense", Amount: 20000, Date: "2026-12-13"},
		{Type: "income", Amount: 100000, Date: "2026-12-14"},
		{Type: "expense", Amount: 500000, Date: "2026-12-15"},
		{Type: "expense", Amount: 500000, Date: "2026-11-30"},
	}
	d.Debts = []finance.Debt{{Balance: 300000, Name: "private-debt"}}
	d.Receivables = []finance.Receivable{{Amount: 50000, Receipts: []finance.LoanReceipt{{Amount: 10000}}}}
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	raw := aiFinanceSummary(d, now)
	for _, secret := range []string{"private-id", "private-note", "private-category", "private-debt"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("summary leaked %s", secret)
		}
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if got["dateVietnam"] != "2026-12-14" || got["recordedExpenseToday"] != float64(60000) ||
		got["recordedExpenseMonth"] != float64(80000) || got["recordedIncomeToday"] != float64(100000) ||
		got["recordedDebtBalance"] != float64(300000) || got["recordedReceivableBalance"] != float64(40000) {
		t.Fatalf("unexpected summary: %s", raw)
	}
}

func TestAIFinanceSummaryCosts(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	var got map[string]any
	read := func() {
		if err := json.Unmarshal([]byte(aiFinanceSummary(d, now)), &got); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if val, ok := got["cashBalanceRecorded"]; !ok || val != nil || got["configuredReserve"] != false {
		t.Fatal(got)
	}
	d.Preferences.PlanConfigured = true
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 5e6}
	d.Payments = []finance.Payment{
		{Date: "2026-12-12", Period: "2026-11", Principal: 1e6, Interest: 50000, Fee: 10000},
		{Date: "2026-12-14", CardMethod: "rollover", Fee: 30000},
		{Date: "2026-12-15", Fee: 80000}, {Date: "2026-11-30", Fee: 90000},
	}
	read()
	m := mcpFinanceOutputAt(d, "get_financial_summary", now).(map[string]any)
	costs := paymentTotals{Total: 90000, Fees: 40000, Rollover: 30000, Interest: 50000}
	if m["monthFinancingCosts"] != costs || m["monthDebtPaid"] != 1.09e6 || m["monthPrincipalPaid"] != 1e6 || *m["cashBalanceRecorded"].(*float64) != 3.91e6 {
		t.Fatal(m)
	}
	c := got["monthFinancingCosts"].(map[string]any)
	if got["configuredReserve"] != true || got["cashBalanceRecorded"] != 3.91e6 || got["recordedDebtPaymentsMonth"] != m["monthDebtPaid"] || got["monthPrincipalPaid"] != m["monthPrincipalPaid"] || c["financingCostPaid"] != costs.Total || c["rolloverFeesPaid"] != costs.Rollover || c["interestPaid"] != costs.Interest || c["feesPaid"] != costs.Fees {
		t.Fatal(got)
	}
}

func TestUpcomingOutflowsSplitByMonth(t *testing.T) {
	totals := upcomingOutflows([]mcpDeadline{
		{Date: "2026-12-19", Kind: "recurring_estimate", Amount: 10000000},
		{Date: "2026-12-21", Kind: "recurring_estimate", Amount: 2566000},
		{Date: "2026-12-22", Kind: "scheduled_payable", Amount: 1100000},
		{Date: "2026-12-26", Kind: "recurring_estimate", Amount: 3000000},
		{Date: "2027-01-01", Kind: "scheduled_payable", Amount: 8000000},
		{Date: "2026-12-22", Kind: "card_bank_minimum_check", Amount: 100000},
		{Date: "2026-12-22", Kind: "scheduled_receivable", Amount: 200000},
		{Date: "2026-12-22", Kind: "rollover", Amount: 300000},
	})
	if len(totals) != 2 || totals["2026-12"] != 16666000 || totals["2027-01"] != 8000000 {
		t.Fatal(totals)
	}
}

func TestUpcomingReply(t *testing.T) {
	if !upcomingQuestion.MatchString("sắp tới tôi mất bao tiền phải chi") || upcomingQuestion.MatchString("sắp tới tôi cần chi bao nhiêu cho tiền nhà") {
		t.Fatal("wrong expense scope")
	}
	got := upcomingReply([]mcpDeadline{
		{Name: "private", Date: "2026-12-19", Kind: "scheduled_payable", Amount: 2450000},
		{Date: "2027-01-02", Kind: "recurring_estimate", Amount: 300000},
		{Date: "2027-01-02", Kind: "scheduled_receivable", Amount: 500000},
		{Name: "private", Date: "2027-01-12", Kind: "rollover", Amount: 5e6},
	}, 1, "30 ngày tới")
	for _, want := range []string{"2.750.000 ₫", "19/12", "02/01", "Đã lên lịch", "Ước tính", "thiếu sao kê", "Không cộng vào chi", "12/01 · Mốc đáo hạn — 5.000.000 ₫"} {
		if !strings.Contains(got, want) || strings.Contains(got, "private") {
			t.Fatal(got)
		}
	}
}

func TestMonthlyRemainingAndCashFollowUp(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "partial", Minimum: 5000000, Balance: 8000000, DueDay: 4},
		{ID: "paid", Minimum: 3000000, Balance: 5000000, DueDay: 20},
		{ID: "future", Minimum: 15566000, Balance: 20000000, DueDay: 21},
	}
	d.Payments = []finance.Payment{
		{DebtID: "partial", Date: "2026-12-03", Principal: 2789550},
		{DebtID: "paid", Period: "2026-12", Date: "2026-11-29", Principal: 3000000},
	}
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", Status: "planned", DueDate: "2026-12-22", Amount: 1100000},
		{Direction: "out", Status: "planned", DueDate: "2027-01-01", Amount: 8000000},
	}
	q := []aiMessage{{Role: "user", Content: "tôi còn cần tiêu bao tiền nữa"}}
	if !monthlyQuestion.MatchString(q[0].Content) {
		t.Fatal("monthly question routed to budget")
	}
	q = append(q, aiMessage{Role: "assistant", Content: "33.714.358 ₫"}, aiMessage{Role: "user", Content: "số tiền còn lại của tôi còn lại khoảng 8tr5"})
	cash, ok := declaredCash(q[2].Content)
	if !ok || cash != 8500000 {
		t.Fatal("wrong cash")
	}
	reply := monthlyReply(d, now, &cash)
	for _, want := range []string{"18.876.450 ₫", "10.376.450 ₫", "2.210.450 ₫", "16.666.000 ₫"} {
		if !strings.Contains(reply, want) {
			t.Fatal(reply)
		}
	}
	if got := upcomingOutflows(paymentSchedule(d, now, false))["2026-12"]; got != 16666000 {
		t.Fatal(got)
	}
}

func TestMonthlyReplyUsesUpdatedCash(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-31", Amount: 20e6}
	d.Transactions = []finance.Transaction{{ID: "meal", Date: "2026-12-31", Type: "expense", Amount: 1e5}}
	d.Preferences.Essentials = 2e6
	d.Preferences.Reserve = 1e6
	d.CashPlans = []finance.CashPlan{{ID: "rent", Direction: "out", Status: "planned", DueDate: "2027-01-02", Amount: 4e6}}
	cash := 8e6
	if got := monthlyReply(d, now, &cash); !strings.Contains(got, "linh hoạt **1.000.000 ₫**") || d.CashOpening.Amount != 20e6 {
		t.Fatal(got)
	}
	cash = 6e6
	if got := monthlyReply(d, now, &cash); !strings.Contains(got, "còn thiếu **1.000.000 ₫**") {
		t.Fatal(got)
	}
}

func TestDeclaredCash(t *testing.T) {
	for _, q := range []string{"Tôi còn 8tr5", "Số dư hiện tại là 8.500.000 ₫", "số tiền còn lại của tôi còn lại khoảng 8tr5", "Mình còn 8,5 triệu", "Số tiền còn lại của tôi là 8.500.000 đồng", "Tôi còn 8,5 triệu đồng"} {
		if n, ok := declaredCash(q); !ok || n != 8500000 {
			t.Fatal(q, n, ok)
		}
	}
	for _, q := range []string{"nếu tôi còn 8tr5", "Tôi còn 8tr5?", "Tôi còn nợ 8tr5", "tôi còn 8tr5 phải trả", "hôm qua tôi còn 8tr5", "8tr5", "Tôi còn 85", "Tôi còn 8.500.000 đồng?", "Tôi còn 8.500.000 đồng phải trả"} {
		if _, ok := declaredCash(q); ok {
			t.Fatal(q)
		}
	}
}

func TestContextualCash(t *testing.T) {
	history := []aiMessage{{Role: "user", Content: "số tiền còn lại của tôi còn lại khoảng 8tr5"}}
	for _, q := range []string{"haizz", "lưu vào số dư hiện tại", "số dư hiện tại mà", "cập nhật đi"} {
		history = append(history, aiMessage{Role: "assistant", Content: "Bạn thiếu 25.214.358 ₫"}, aiMessage{Role: "user", Content: q})
		amount, save, _ := contextualCash(history)
		if q == "haizz" || q == "số dư hiện tại mà" {
			if save {
				t.Fatal("unexpected save", q)
			}
		} else if !save || amount != 8500000 {
			t.Fatal(q, amount, save)
		}
	}
	for _, q := range []string{"xong 15k bú bò húc", "nếu tôi còn 8tr5", "tôi còn nợ 8tr5", "bỏ đi"} {
		_, save, ask := contextualCash([]aiMessage{history[0], history[1], {Role: "user", Content: q}, history[1], {Role: "user", Content: "lưu vào số dư hiện tại"}})
		if save || !ask {
			t.Fatal("ambiguous reference", q)
		}
	}
}

func TestNextMonthPayments(t *testing.T) {
	if !nextMonthQuestion.MatchString("tháng sau cần trả gì") || nextMonthQuestion.MatchString("tháng sau cần trả bao nhiêu tiền nhà") {
		t.Fatal("scope")
	}
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "bank", Balance: 10e6, Minimum: 2e6, DueDay: 31}, {ID: "card", Kind: "card", Balance: 3e6}}
	d.Payments = []finance.Payment{{DebtID: "bank", Date: "2026-12-28", Period: "2027-01", Principal: 5e5}}
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", DueDate: "2026-12-31", Amount: 1e6, Status: "planned"},
		{Direction: "out", DueDate: "2027-01-01", Amount: 2e5, Status: "planned"},
		{Direction: "in", DueDate: "2027-01-27", Amount: 3e6, Status: "planned"},
		{Direction: "out", DueDate: "2027-02-01", Amount: 4e6, Status: "planned"},
	}
	d.Receivables = []finance.Receivable{{Amount: 1e6, DueDate: "2026-12-01"}}
	data := nextMonthPayments(d, now)
	card := reportCard("list_upcoming_payments", data, d)
	if card.Title != "Dự chi tháng 01/2027" || *card.Amount != 1.7e6 || card.Status != "Thiếu 1 sao kê" || len(card.Rows) != 3 || !strings.HasPrefix(card.Rows[2].Detail, "2027-01-31") {
		t.Fatal(card)
	}
	feb := nextMonthPayments(d, now.AddDate(0, 0, 31))
	rows := feb["deadlines"].([]mcpDeadline)
	if feb["plannedOutflow"] != 6e6 || len(rows) != 2 || rows[1].Date != "2027-02-28" {
		t.Fatal(feb)
	}
}

func TestLoanSnapshot(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	const day = "2026-12-14"
	const later = "2026-12-15"
	d := finance.Empty()
	d.Receivables = []finance.Receivable{
		{Borrower: "An", Date: "2026-12-01", DueDate: day, Amount: 3e6, Receipts: []finance.LoanReceipt{{Date: day, Amount: 1e6, Interest: 5e4}, {Date: later, Amount: 2e6, Interest: 8e4}}},
		{Borrower: "An", Date: day, Amount: 1e5, BillID: "shared"},
		{Borrower: "Lan", Date: day, Amount: 4e5},
		{Borrower: "Bình", Date: later, Amount: 7e6},
	}
	d.Debts = []finance.Debt{{ID: "d", Balance: 2e6, CreatedAt: day}, {Balance: 9e6, CreatedAt: later}}
	d.Payments = []finance.Payment{{Date: later, DebtID: "d", Principal: 1e6}}
	d.Transactions = []finance.Transaction{{Date: later, Type: "expense", Amount: 2e5}}
	m := mcpFinanceOutputAt(d, "get_financial_summary", now).(map[string]any)
	var a map[string]any
	if err := json.Unmarshal([]byte(aiFinanceSummary(d, now)), &a); err != nil {
		t.Fatal(err)
	}
	if m["asOf"] != day || m["receivableBalance"] != 2.5e6 || m["debtBalance"] != 3e6 || m["monthLoanRepaid"] != 1e6 || m["monthIncomeRecorded"] != 5e4 || m["monthExpenseRecorded"] != 0.0 || m["monthNetRecorded"] != -2.45e6 || a["recordedReceivableBalance"] != m["receivableBalance"] || a["recordedDebtBalance"] != m["debtBalance"] || a["recordedIncomeMonth"] != m["monthIncomeRecorded"] {
		t.Fatal(m, a)
	}
	rows := paymentSchedule(d, now.In(spendZone), false)
	if len(rows) == 0 || rows[0].Kind != "loan_receivable" || rows[0].Amount != 2e6 {
		t.Fatal(rows)
	}
	for q, want := range map[string]string{"an còn nợ tôi bao nhiêu": "2.100.000 ₫", "ai còn nợ mình": "2.500.000 ₫"} {
		match := loanQuestion.FindStringSubmatch(q)
		if match == nil {
			t.Fatal(q)
		}
		got := loanReply(d, match[1], day).Message
		if !strings.Contains(got, want) || !strings.Contains(got, "Chia hóa đơn") || strings.Contains(got, "Bình") || match[1] != "" && (!strings.Contains(got, "50.000 ₫") || strings.Contains(got, "Lan")) {
			t.Fatal(got)
		}
	}
}

func TestSharedCashFlows(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, spendZone)
	day := "2026-12-21"
	d := finance.Empty()
	d.Receivables = []finance.Receivable{
		{ID: "cash", Borrower: "Lan", Date: day, Amount: 60000, BillID: "lunch", Receipts: []finance.LoanReceipt{{Date: day, Amount: 40000}}},
		{ID: "card", Borrower: "Vy", Date: day, Amount: 20000, BillID: "taxi", CardID: "visa", Receipts: []finance.LoanReceipt{{Date: day, Amount: 20000}}},
		{ID: "loan", Borrower: "Minh", Date: day, Amount: 30000, Receipts: []finance.LoanReceipt{{Date: day, Amount: 10000, Interest: 1000}}},
	}
	out := mcpFinanceOutputAt(d, "get_financial_summary", now).(map[string]any)
	for k, want := range map[string]float64{"monthSharedAdvancedCash": 60000, "monthSharedReimbursed": 60000, "monthLoanDisbursed": 90000, "monthLoanRepaid": 70000, "monthLentCash": 30000, "monthPrincipalCollected": 10000, "monthIncomeRecorded": 1000, "monthNetRecorded": -19000} {
		if out[k] != want {
			t.Fatal(k, out[k])
		}
	}
	for _, id := range []string{"cash", "card"} {
		msg := paymentQuestion(d, "record_loan_repayment", map[string]any{"loanId": id, "amount": 30000.0}, day)
		if !strings.Contains(msg, "hóa đơn") || strings.Contains(msg, "lãi") {
			t.Fatal(msg)
		}
	}
}

func TestReceivableNames(t *testing.T) {
	const day = "2026-12-21"
	d := finance.Empty()
	d.Receivables = []finance.Receivable{{Borrower: "Hòa", Date: day, Amount: 50000}, {Borrower: "Hóa", Date: day, Amount: 20000}}
	if got := loanReply(d, "hoa", day); got.report != nil || !strings.Contains(got.Message, "có dấu") {
		t.Fatal(got)
	}
	if got := loanReply(d, "Hòa", day); got.report == nil || *got.report.Amount != 50000 {
		t.Fatal(got)
	}
	d.Receivables = d.Receivables[:1]
	if got := loanReply(d, "hoa", day); got.report == nil || *got.report.Amount != 50000 {
		t.Fatal(got)
	}
}
