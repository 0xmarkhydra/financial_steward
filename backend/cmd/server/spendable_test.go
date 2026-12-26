package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestDailyPriorRecurringInstallment(t *testing.T) {
	now := time.Date(2028, 3, 2, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2028-03-02", Amount: 12e6}
	d.Preferences.MonthlyIncome = 15e6
	d.Preferences.Essentials = 3e6
	d.Debts = []finance.Debt{{ID: "a", Name: "Bank", Kind: "bank", CreatedAt: "2028-02-01", Minimum: 2e6, Balance: 9e6, RepaymentType: "installment", DueDay: 31}}
	d.Payments = []finance.Payment{
		{DebtID: "a", Date: "2028-03-01", Period: "2028-02", Principal: 500000, Interest: 100000},
		{DebtID: "a", Date: "2028-03-03", Period: "2028-02", Principal: 1400000},
	}
	q := installmentQuestion("Bank", "29/02/2028", 1400000)
	if p := dailyReply(d, now); p.report != nil || p.Message != q {
		t.Fatal(p)
	}
	if got := installmentFollowUp(d, now, q, "unpaid", ""); !strings.Contains(got, "1.400.000") {
		t.Fatal(got)
	}
	// 12m cash - 3m essentials - 2m this month - 1.4m previous, over 30 days.
	c := dailyWithArrears(d, now, []string{q}, nil).report
	if c == nil || c.Amount == nil || *c.Amount != 186666 || c.Rows[0].Amount != 1400000 || !strings.HasSuffix(c.Detail, installmentReminder) {
		t.Fatal(c)
	}
	if d.Debts[0].RepaymentType != "installment" || d.Preferences.Reserve != 0 || dailyWithArrears(d, now.AddDate(0, 0, 1), []string{q}, nil).report != nil {
		t.Fatal("trial mutated the ledger or reused a settled amount")
	}
	if p := dailyReply(d, now.AddDate(0, 0, 1)); p.report == nil {
		t.Fatal(p)
	}
	d.Debts[0].CreatedAt = "2028-03-01"
	d.Payments = nil
	if q := missingPaymentQuestion(d, now); q != "" {
		t.Fatal(q)
	}
}

func TestDailyTrialAroundArrears(t *testing.T) {
	now := time.Date(2027, 3, 2, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "a", Name: "An", CreatedAt: "2027-01-01", DueDay: 28, Balance: 10e6, Minimum: 2e6, RepaymentType: "installment"}}
	q := installmentQuestion("An", "28/02/2027", 2e6)
	h := []aiMessage{{"user", "Mỗi ngày nên chi bao nhiêu?"}, {"assistant", paceCashPrompt}, {"user", "13 triệu"}, {"assistant", trialNotice + q}, {"user", "Chưa trả"}}
	step := func() aiProposal {
		prompts, inputs := dailyArrearsThread(h)
		return dailyWithArrears(d, now, prompts, inputs)
	}
	if got := step().Message; got != dailyIncomePrompt {
		t.Fatal(got)
	}
	h = append(h, aiMessage{"assistant", dailyIncomePrompt}, aiMessage{"user", "15 triệu"})
	p := step()
	if !strings.HasSuffix(p.Message, dailyLivingPrompt) {
		t.Fatal(p.Message)
	}
	h = append(h, aiMessage{"assistant", p.Message}, aiMessage{"user", "3 triệu"})
	if c := step().report; c == nil || *c.Amount != 200000 || d.CashOpening != nil || d.Preferences.MonthlyIncome != 0 {
		t.Fatal(c)
	}
	for _, text := range []string{"Ghi chi 3 triệu", "3 triệu?"} {
		h[len(h)-1].Content = text
		if prompts, _ := dailyArrearsThread(h); len(prompts) != 0 {
			t.Fatal(text)
		}
	}
}

func TestDailyArrearsProjection(t *testing.T) {
	now := time.Date(2027, 3, 2, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2027-03-02", Amount: 12e6}
	d.Preferences.MonthlyIncome, d.Preferences.Essentials = 20e6, 3e6
	d.Debts = []finance.Debt{{ID: "a", Name: "An", Kind: "bank", CreatedAt: "2027-02-01", DueDay: 28, Balance: 2e6, Original: 26e5, Minimum: 2e6, InterestFree: true, RepaymentType: "installment"}}
	d.Payments = []finance.Payment{{DebtID: "a", Date: "2027-03-01", Period: "2027-02", Principal: 6e5}}
	prompts := []string{installmentQuestion("An", "28/02/2027", 14e5)}
	check := func(room float64) {
		t.Helper()
		p := dailyWithArrears(d, now, prompts, nil)
		if p.report == nil || *p.report.Amount != float64(int(room/30)) || d.Debts[0].Balance != 2e6 {
			t.Errorf("want %.0f left this month; got %s", room, p.Message)
		}
	}
	// The outstanding 2m principal includes the 1.4m overdue, leaving just 600k this cycle.
	check(7e6)
	// A later obligation still belongs in the projection, but is not an active namesake.
	d.Debts = append(d.Debts, finance.Debt{ID: "b", Name: "An", Kind: "bank", CreatedAt: "2027-03-15", DueDay: 28, Balance: 4e6, Original: 4e6, Minimum: 1e6, RepaymentType: "installment"})
	check(6e6)
	d.Debts[1].CreatedAt = "2027-03-01"
	if p := dailyWithArrears(d, now, prompts, nil); p.report != nil || !strings.Contains(p.Message, "cùng tên") {
		t.Fatal(p.Message)
	}
}

func TestDailyMultipleArrears(t *testing.T) {
	now := time.Date(2027, 3, 2, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2027-03-02", Amount: 15e6}
	d.Preferences.MonthlyIncome, d.Preferences.Essentials = 20e6, 3e6
	d.Debts = []finance.Debt{
		{ID: "a", Name: "An", CreatedAt: "2027-01-01", DueDay: 31, Balance: 5e6, Minimum: 2e6, FixedPlan: &finance.FixedPlan{Months: 3, FirstDueDate: "2027-01-31", LastPayment: 1e6}},
		{ID: "b", Name: "Bình", CreatedAt: "2027-02-01", DueDay: 15, Balance: 2e6, Installments: []finance.Installment{
			{Date: "2027-02-15", Principal: 1e6, Interest: 2e5}, {Date: "2027-03-15", Principal: 1e6},
		}},
	}
	d.Payments = []finance.Payment{{Date: "2027-02-15", DebtID: "b", Interest: 2e5}}
	turns := []aiMessage{{"user", "Mỗi ngày nên chi bao nhiêu?"}}
	p := dailyReply(d, now)
	for _, q := range []string{installmentQuestion("An", "01/2027", 2e6), installmentQuestion("An", "02/2027", 2e6), installmentQuestion("Bình", "15/02/2027", 1e6)} {
		if p.Message != q {
			t.Fatal(p.Message)
		}
		turns = append(turns, aiMessage{"assistant", q}, aiMessage{"user", "Chưa trả"})
		prompts, trial := dailyArrearsThread(turns)
		p = dailyWithArrears(d, now, prompts, trial)
	}
	// 15m - 3m essentials - 5m arrears - 2m current dues, divided by 30 days.
	if p.report == nil || *p.report.Amount != 166666 || len(p.report.Rows) != 3 || d.Debts[0].FixedPlan.Months != 3 || len(d.Debts[1].Installments) != 2 {
		t.Fatal(p)
	}
	d.Payments[0].Principal = 1e6
	prompts, trial := dailyArrearsThread(turns)
	if dailyWithArrears(d, now, prompts, trial).report != nil {
		t.Fatal("stale payment history")
	}
}

func TestMonthlyPlanArrears(t *testing.T) {
	now := time.Date(2027, 3, 2, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "a", Name: "An", CreatedAt: "2027-01-01", DueDay: 31, Balance: 5e6, Minimum: 2e6, FixedPlan: &finance.FixedPlan{Months: 3, FirstDueDate: "2027-01-31", LastPayment: 1e6}},
	}
	var h []aiMessage
	step := func(text string) aiProposal {
		t.Helper()
		h = append(h, aiMessage{"user", text})
		answers, prompts := monthlyPlanThread(h)
		if answers == nil {
			t.Fatal("lost plan", text)
		}
		p := monthlyPlanReply(d, now, answers, prompts...)
		h = append(h, aiMessage{"assistant", p.Message})
		return p
	}
	for _, turn := range [][2]string{
		{"Tính lại ngân sách với số liệu mới", planIncome},
		{"15 triệu", planLiving},
		{"3 triệu", planReserve},
		{"20% thu nhập", installmentQuestion("An", "01/2027", 2e6)},
		{"Chưa trả", installmentQuestion("An", "02/2027", 2e6)},
	} {
		if p := step(turn[0]); p.Message != turn[1] {
			t.Fatal(p.Message)
		}
	}
	for _, answer := range []string{"Trả một phần", "Đã trả", "Chưa trả?", "Ghi chi 50k"} {
		if a, _ := monthlyPlanThread(append(h, aiMessage{"user", answer})); a != nil {
			t.Fatal("misread as unpaid", answer)
		}
	}
	// 15m income - 3m essentials - 3m reserve - 4m arrears - 1m current.
	p := step("Chưa trả")
	if p.report == nil || !strings.HasSuffix(p.Message, planUnlisted) {
		t.Fatal(p.Message)
	}
	p = step("Không có")
	if p.report == nil || *p.report.Amount != 4e6 || p.report.Rows[2].Amount != 3e6 || !strings.HasSuffix(p.Message, planCash) {
		t.Fatal(p.Message)
	}
	p = step("14 triệu")
	if p.report == nil || p.report.Rows[len(p.report.Rows)-1].Amount != 100000 {
		t.Fatal(p.Message)
	}
	p = step("Tính thử thu nhập dự kiến 20 triệu")
	if p.report == nil || *p.report.Amount != 8e6 || p.report.Rows[2].Amount != 4e6 || p.report.Rows[3].Amount != 2e6 || p.report.Rows[4].Amount != 2e6 {
		t.Fatal(p.Message)
	}
	if d.Preferences.Reserve != 0 || d.Debts[0].FixedPlan.Months != 3 || d.CashOpening != nil {
		t.Fatal("monthly plan changed the ledger")
	}
	d.Payments = []finance.Payment{{DebtID: "a", Date: "2027-03-01", Period: "2027-02", Principal: 1e6}}
	if p := step("Tính thử dự phòng 1 triệu"); p.report != nil || !strings.Contains(p.Message, "đã thay đổi") {
		t.Fatal("stale trial", p.Message)
	}
}

func TestEstimatedExtraDebt(t *testing.T) {
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 10e6}
	d.Preferences.Essentials = 1e6
	d.Debts = []finance.Debt{{ID: "b", Name: "Vay", Balance: 8e6, Original: 8e6, Minimum: 1e6, DueDay: 20, CreatedAt: "2026-12-26", APR: 12}}
	d.CashPlans = []finance.CashPlan{{ID: "p", Title: "Học phí (ngày và mức trả tạm tính)", Direction: "out", Status: "planned", DueDate: "2027-01-02", Amount: 2e6}}
	for _, now := range []time.Time{time.Date(2026, 12, 30, 8, 0, 0, 0, spendZone), time.Date(2027, 1, 1, 8, 0, 0, 0, spendZone)} {
		r := spendingRoom(d, now)
		if r.Estimated+r.EarlyEstimated != 2e6 || r.FullPlanGap == nil || extraDebtRoom(r, true) != nil {
			t.Fatalf("%+v", r)
		}
		if got := extraDebtPlan(d, now.Format(time.DateOnly), r, true).Message; !strings.Contains(got, "Học phí: 2.000.000 ₫ (Tạm tính · 02/01/2027)") {
			t.Fatal(got)
		}
	}
	for i, date := range []string{"2026-11-28", "2026-11-01"} {
		d.CashPlans = append(d.CashPlans, finance.CashPlan{Title: "Tiền nhà", Direction: "out", Status: "planned", DueDate: date, Amount: float64(i+1) * 1e6})
	}
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, spendZone)
	got := extraDebtPlan(d, "2026-12-30", spendingRoom(d, now), true)
	if !strings.Contains(got.Message, "Tiền nhà: 2.000.000 ₫ (Quá hạn theo sổ · 01/11/2026)") || !strings.Contains(got.Message, "Các khoản quá hạn khác: 1.000.000 ₫") || !strings.Contains(got.Message, "đã thanh toán") {
		t.Fatal(got.Message)
	}

}

func TestEstimatedPayment(t *testing.T) {
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, spendZone)
	const name = "Flexi (ngày và mức trả tạm tính)"
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "bank", Name: name, Original: 30e6, Balance: 30e6, Minimum: 1.9e6, DueDay: 21, CreatedAt: "2026-12-01", RepaymentType: "installment"}}
	for _, verb := range []string{"đến hạn", "dự kiến trả"} {
		prompt := "Theo lịch, " + name + " " + verb + " ngày 21/12/2026 · 1.900.000 ₫" + dueCheckIn
		if got := dueReply(d, now, prompt, "unpaid", 0, ""); !strings.Contains(got, "chỉ là dự kiến") {
			t.Fatal(got)
		}
	}
	room := calculateRoom(d, now)
	if room.Due != 1.9e6 || room.Estimated != room.Due || room.Overdue != 0 {
		t.Fatalf("%+v", room)
	}
	if got := priorityReply(d, now, false, nil, 1).Message; !strings.Contains(got, "Tạm tính") || strings.Contains(got, "Quá hạn") {
		t.Fatal(got)
	}
	if got := monthlyReply(d, now, nil); !strings.Contains(got, "chưa xác minh") {
		t.Fatal(got)
	}
}

func TestDueCheckIn(t *testing.T) {
	t.Run("prior year paid late", func(t *testing.T) {
		now := time.Date(2027, 1, 7, 8, 0, 0, 0, spendZone)
		d := finance.Empty()
		d.Debts = []finance.Debt{{ID: "bank", Name: "Bank", Balance: 9e6, Minimum: 2e6, DueDay: 31, CreatedAt: "2026-12-01", RepaymentType: "installment"}}
		d.Payments = []finance.Payment{{DebtID: "bank", Date: "2027-01-02", Period: "2026-12", Principal: 5e5}}
		const prompt = "Theo lịch, Bank đến hạn ngày 31/12/2026 · 1.500.000 ₫" + dueCheckIn
		if got := dueReply(d, now, prompt, "partial", 0, ""); !strings.Contains(got, "31/12/2026") {
			t.Fatal(got)
		}
		d.Payments[0].Principal = 2e6
		if got := dueReply(d, now, prompt, "paid", 0, ""); !strings.Contains(got, "kiểm tra lại lịch") {
			t.Fatal(got)
		}
	})
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, spendZone)
	d := finance.Empty()
	debt := finance.Debt{ID: "bank", Name: "Shinhan", Original: 50e6, Balance: 49.5e6, Minimum: 2e6, DueDay: 1, CreatedAt: "2026-12-12", RepaymentType: "installment"}
	d.Debts = []finance.Debt{debt}
	d.Payments = []finance.Payment{{DebtID: debt.ID, Date: "2026-12-30", Period: "2027-01", Principal: 5e5, Interest: 2e5}}
	const prompt = "Theo lịch, Shinhan đến hạn ngày mai · 1.300.000 ₫. Bạn đã thanh toán khoản này chưa?"
	for answer, want := range map[string]string{"paid": "bao nhiêu", "partial": "Phần đã chuyển", "unpaid": installmentReminder, "unsure": "sao kê", "amount_only": "hay dự kiến"} {
		var amount float64
		if answer == "amount_only" {
			amount = 2e6
		}
		got := dueReply(d, now, prompt, answer, amount, "")
		if !strings.Contains(got, "01/01/2027") || !strings.Contains(got, want) {
			t.Fatal(answer, got)
		}
	}
	early := strings.NewReplacer("ngày mai", "sau 3 ngày", "1.300.000", "2.000.000").Replace(prompt)
	if got := dueReply(d, now.AddDate(0, 0, -2), early, "unpaid", 0, ""); !strings.Contains(got, "01/01/2027") {
		t.Fatal(got)
	}
	const follow = "Bạn chuyển hôm nào?"
	if got := dueReply(d, now, prompt, "partial", 0, follow); !strings.Contains(got, follow) || strings.Contains(got, "bao nhiêu") {
		t.Fatal(got)
	}
	debt.ID, debt.Minimum = "second", 1.3e6
	d.Debts = append(d.Debts, debt)
	if got := dueReply(d, now, prompt, "paid", 0, ""); !strings.Contains(got, "trùng tên") {
		t.Fatal(got)
	}
	d.Debts = d.Debts[:1]
	d.Payments[0].Principal = 1.8e6
	if got := dueReply(d, now, prompt, "unpaid", 0, ""); !strings.Contains(got, "kiểm tra lại lịch") {
		t.Fatal(got)
	}
}

func TestNetWorth(t *testing.T) {
	now := time.Date(2026, 12, 18, 17, 0, 0, 0, time.UTC)
	const day = "2026-12-19"
	d := finance.Empty()
	d.WalletOpenings = []finance.WalletOpening{{Name: "VCB", Date: day, Amount: 50e6}}
	if p := worthReply(d, day); p.Message != askWorthCash || p.report != nil {
		t.Fatal(p)
	}
	if amount, save, _ := contextualCash([]aiMessage{{"user", "Tài sản ròng?"}, {"assistant", askWorthCash}, {"user", "10 triệu"}}); !save || amount != 10e6 {
		t.Fatal(amount, save)
	}
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 10e6}
	d.Transfers = []finance.Transfer{{Date: day, From: "VCB", To: "Tiền mặt", Amount: 1e6, Fee: 3000}}
	d.Receivables = []finance.Receivable{{Date: day, Amount: 3e6, Receipts: []finance.LoanReceipt{{Date: day, Amount: 1e6, Interest: 5e4}, {Date: "2026-12-20", Amount: 1e6}}}}
	d.Debts = []finance.Debt{
		{ID: "loan", CreatedAt: day, Origin: "new_cash", CashReceived: 5e6, Balance: 3e6, Original: 5e6},
		{ID: "cc", Kind: "card", CreatedAt: day, Balance: 9e6},
		{ID: "future", CreatedAt: "2026-12-20", Balance: 80e6},
	}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: day, Principal: 1e6, Interest: 1e5}, {DebtID: "loan", Date: "2026-12-20", Principal: 1e6}}
	d.Transactions = []finance.Transaction{{CardID: "cc", Date: day, Amount: 12e6, Type: "expense"}, {CardID: "cc", Date: "2026-12-20", Type: "income", RefundOf: "x", Amount: 3e6}}
	out := mcpFinanceOutputAt(d, "query_net_worth", now).(map[string]any)
	card := cardResult("query_net_worth", out, &d).(map[string]any)["structuredContent"].(map[string]any)["card"].(financeCard)
	if card.Date != day || *card.Amount != -2053000 || len(card.Rows) != 4 || card.Rows[0].Amount != 11947000 || card.Rows[1].Amount != 2e6 || card.Rows[2].Amount != -4e6 || card.Rows[3].Amount != -12e6 {
		t.Fatal(card)
	}
	if p := worthReply(d, day); p.report == nil || *p.report.Amount != *card.Amount || !strings.Contains(p.Message, "2.053.000") {
		t.Fatal(p)
	}
	for _, q := range []string{"Tài sản ròng của tôi là bao nhiêu?", "Tính tài sản ròng", "Net worth", "Tài sản thuần hiện tại"} {
		if !worthQuestion.MatchString(normalizedQuestion(q)) {
			t.Fatal(q)
		}
	}
	for _, q := range []string{"Tài sản ròng là gì?", "Tài sản ròng tháng trước", "Nếu vay 5 triệu thì tài sản ròng bao nhiêu?"} {
		if worthQuestion.MatchString(normalizedQuestion(q)) {
			t.Fatal(q)
		}
	}
}

func TestSavingsGoals(t *testing.T) {
	const day = "2026-12-19"
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 10e6}
	d.Preferences.Reserve = 1e6
	change := func(op string, args map[string]any, want bool) {
		t.Helper()
		before, _ := json.Marshal(d)
		args["requestKey"] = "goal-key"
		args["operation"] = op
		args["name"] = "Du lịch"
		_, err := applyMCPWrite(&d, "manage_savings_goal", args, "goal", day)
		after, _ := json.Marshal(d)
		if (err == nil) != want || !want && string(before) != string(after) {
			t.Fatal(op, err, string(after))
		}
		if len(d.Transactions) != 0 || *netWorth(d, day)["netWorthRecorded"].(*float64) != 10e6 || *calculateRoom(d, now).Forecast != 10e6 {
			t.Fatal("allocation moved money")
		}
	}
	change("create", map[string]any{"target": 5e6, "amount": 2e6, "dueDate": "2026-12-21"}, true)
	change("create", map[string]any{"target": 6e6}, false)
	change("withdraw", map[string]any{"amount": 3e6}, false)
	change("add", map[string]any{"amount": 1e6}, true)
	c := savingsCard(d.SavingsGoals, day)
	if *c.Amount != 3e6 || !strings.Contains(c.Rows[0].Detail, "60%") || !strings.Contains(c.Rows[0].Detail, "666.667 ₫/ngày") || *calculateRoom(d, now).Spendable != 6e6 {
		t.Fatal(c)
	}
	if text := roomReply(d, now, "mình còn chi được bao nhiêu").Message; !strings.Contains(text, "Còn chi nếu giữ tiến độ: 4.000.000 ₫") {
		t.Fatal(text)
	}
	change("withdraw", map[string]any{"amount": 1e6}, true)
	change("edit", map[string]any{"target": 2e6}, true)
	if !strings.Contains(goalProgress(d.SavingsGoals[0], day), "Đã đạt") {
		t.Fatal(d)
	}
	change("delete", map[string]any{}, false)
	change("delete", map[string]any{"confirmed": true}, true)
	if len(d.SavingsGoals) != 0 || *calculateRoom(d, now).Spendable != 9e6 {
		t.Fatal(d)
	}
}

func TestDebtCashCutoff(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Amount: 10e6, Date: "2026-12-01"}
	d.Debts = []finance.Debt{{ID: "loan", Original: 2e6, Minimum: 2e6, DueDay: 25, CreatedAt: "2026-12-01"}}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2026-12-20", Principal: 2e6}}
	before := calculateRoom(d, now)
	after := calculateRoom(d, now.AddDate(0, 0, 1))
	if before.Due != 2e6 || *before.Cash != 10e6 || *before.Spendable != 8e6 || after.Due != 0 || *after.Cash != 8e6 || *after.Spendable != 8e6 {
		t.Fatal(before, after)
	}
	if d.Debts[0].Balance != 0 || len(d.Payments) != 1 || !strings.Contains(monthlyReply(d, now, nil), "2.000.000 ₫") {
		t.Fatal("changed source or inconsistent chat")
	}
}

func TestUnreconciledLastInstallment(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Amount: 5e6, Date: "2026-12-01"}
	d.Debts = []finance.Debt{{ID: "loan", Name: "Bank", Original: 2e6, Balance: 2e6, DueDay: 31, CreatedAt: "2026-11-01", Installments: []finance.Installment{{Date: "2026-12-31", Principal: 2e6}}}}
	if r := calculateRoom(d, now.AddDate(0, 0, -1)); r.Spendable == nil || *r.Spendable != 3e6 {
		t.Fatal(r)
	}
	for _, q := range []string{"còn bao nhiêu tiền tiêu được", "cuối tháng"} {
		reply := roomReply(d, now, q)
		if reply.report == nil || reply.report.Amount != nil || !strings.Contains(reply.Message, "lịch trả mới") || strings.Contains(reply.Message, "Còn phải trả: 0") {
			t.Fatal(reply)
		}
	}
	if strings.Contains(monthlyReply(d, now, nil), "**0 ₫**") {
		t.Fatal("missing schedule shown as zero")
	}
	if r := calculateRoom(d, now); r.Spendable != nil || !strings.Contains(r.question, "lịch trả mới") {
		t.Fatal(r)
	}
}

func TestPriorInstallmentNeedsReconciliation(t *testing.T) {
	now := time.Date(2027, 2, 15, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 10e6}
	for _, fixed := range []bool{true, false} {
		debt := finance.Debt{ID: "a", Name: "An", Kind: "bank", CreatedAt: "2026-12-01", DueDay: 31, Original: 3e6, Balance: 2e6, Minimum: 2e6}
		if fixed {
			debt.FixedPlan = &finance.FixedPlan{Months: 2, FirstDueDate: "2027-01-31", LastPayment: 1.5e6}
		} else {
			debt.Installments = []finance.Installment{{Date: "2027-01-31", Principal: 1.7e6, Interest: 3e5}, {Date: "2027-02-28", Principal: 1.3e6, Interest: 2e5}}
		}
		d.Debts = []finance.Debt{debt}
		d.Payments = []finance.Payment{
			{DebtID: "a", Date: "2026-12-28", Period: "2027-01", Principal: 1e6, Interest: 3e5},
			{DebtID: "a", Date: "2027-02-16", Period: "2027-01", Principal: 7e5},
		}
		d.Debts[0].Balance -= 7e5
		r := calculateRoom(d, now)
		if r.Spendable != nil || r.Forecast != nil || r.Due != 1.5e6 || !strings.Contains(r.question, "01/2027") || !strings.Contains(r.question, "700.000 ₫") {
			t.Fatal(r)
		}
		snapshot := currentDebts(d, "2027-02-15")
		if got := paymentProgress(snapshot.Debts[0], snapshot.Payments[0], snapshot.Payments); got != "Kỳ 01/2027 · Còn 700.000 ₫ theo lịch" {
			t.Fatal(got)
		}
		if got := paymentProgress(d.Debts[0], d.Payments[1], d.Payments); got != "Kỳ 01/2027 · Đủ theo lịch" {
			t.Fatal(got)
		}
		if !fixed {
			mismatch := finance.Payment{DebtID: "a", Period: "2027-01", Principal: 1.6e6, Interest: 4e5}
			if got := paymentProgress(debt, mismatch, []finance.Payment{mismatch}); !strings.Contains(got, "lệch lịch") {
				t.Fatal(got)
			}
		}
		prompt := monthlyReply(d, now, nil)
		for answer, want := range map[string]string{"paid": "thực trả", "partial": "lãi và phí", "unpaid": "700.000 ₫", "unsure": "sao kê"} {
			got := installmentFollowUp(d, now, prompt, answer, "")
			if !strings.Contains(got, want) || !strings.Contains(got, "01/2027") {
				t.Fatal(answer, got)
			}
		}
		pending := installmentFollowUp(d, now, prompt, "unpaid", "")
		for answer, want := range map[string]bool{"mai lúc 8h": true, "8:30 sáng mai": true, "8h ăn sáng 50k": false, "trả 700k": false} {
			active, _ := reminderThread([]aiMessage{{"user", "chưa"}, {"assistant", pending}, {"user", answer}})
			if active != want {
				t.Fatal(answer, active)
			}
		}
		if got := installmentFollowUp(d, now.AddDate(0, 0, 1), prompt, "paid", ""); !strings.Contains(got, "thay đổi") {
			t.Fatal(got)
		}
		if r = calculateRoom(d, now.AddDate(0, 0, 1)); r.Incomplete || *r.Spendable != 6.5e6 {
			t.Fatal(r)
		}
	}
}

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
	if text := monthlyReply(d, now, r.Cash); !strings.Contains(text, "1.800.000 ₫") || !strings.Contains(text, "300.000 ₫") || !strings.Contains(text, "6.900.000 ₫") {
		t.Fatal(text)
	}
	d.Preferences.Reserve = 9e6
	if r := calculateRoom(d, now); *r.Spendable != 0 || *r.Left != -3.3e6 {
		t.Fatal(r)
	}
	d.Debts = append(d.Debts, finance.Debt{ID: "card", Name: "secretName", Kind: "card", Balance: 4e6})
	out := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
	upcoming := mcpFinanceOutputAt(d, "list_upcoming_payments", now).(map[string]any)
	if upcoming["missingStatementCount"] != 1 || out["cashRoom"].(cashRoom).Forecast != nil {
		t.Fatal(upcoming, out)
	}
	raw, _ := json.Marshal(cardResult("suggest_spending_budget", out, &d))
	if out["cashRoom"].(cashRoom).Spendable != nil || strings.Contains(string(raw), "secretName") || !strings.Contains(roomReply(d, now, q).Message, "sao kê") {
		t.Fatal(string(raw))
	}
	d.Debts[1].CardStatements = []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-24", MinimumDue: 1e6, Method: "rollover", RolloverFee: 5e4}}
	if r := calculateRoom(d, now); r.Due != 1.85e6 || r.Spendable != nil {
		t.Fatal(r)
	}
	if text := monthlyReply(d, now, r.Cash); !strings.Contains(text, "1.550.000 ₫") || !strings.Contains(text, "Ngân hàng") || strings.Contains(text, "bạn dư") {
		t.Fatal(text)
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

func TestSavingsNotice(t *testing.T) {
	now := time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC)
	d := finance.Empty()
	d.Preferences.PlanConfigured = true
	d.SavingsGoals = []finance.SavingsGoal{
		{Name: "Đủ", Target: 1e6, Saved: 1e6, DueDate: "2026-12-31"},
		{Name: "Du lịch", Target: 4e6, Saved: 1e6, DueDate: "2027-01-07"},
		{Name: "Xe", Target: 3e6, DueDate: "2026-12-31"},
		{Name: "Nhà", Target: 50e6, DueDate: "2027-01-08"},
	}
	if c := savingsNotice(d, now); c == nil || !strings.Contains(c.Detail, "số dư tổng") {
		t.Fatal(c)
	}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-31", Amount: 8e6}
	d.Preferences.Reserve = 1e6
	c := savingsNotice(d, now)
	if c == nil || c.Date != "2026-12-31" || !strings.Contains(c.Title, "Xe") || len(c.Rows) != 3 || c.Rows[1].Amount != 6e6 || c.Rows[2].Amount != 5e6 || !strings.Contains(c.Detail, "1.000.000") {
		t.Fatal(c)
	}
	if c.Status != "Có nguy cơ trễ · 07/01" || !strings.Contains(c.Detail, "Du lịch là mục tiêu đầu tiên") {
		t.Fatal(c)
	}
	d.SavingsGoals[1].DueDate = "2026-12-31"
	if tied := savingsNotice(d, now); !strings.Contains(tied.Detail, "cùng hạn 31/12") || strings.Contains(tied.Detail, "đầu tiên") {
		t.Fatal(tied)
	}
	d.SavingsGoals = d.SavingsGoals[:1]
	if savingsNotice(d, now) != nil {
		t.Fatal("completed")
	}
	d.SavingsGoals[0].Saved = 0
	if savingsNotice(d, now.AddDate(0, 0, 1)).Status != "Đã quá hạn" || savingsNotice(d, now.AddDate(0, 0, 2)) != nil {
		t.Fatal("overdue cadence")
	}
}

func TestScheduledCashGap(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{
		{Direction: "in", Amount: 9e6, Status: "planned", DueDate: "2026-12-25"},
		{Direction: "out", Amount: 2e6, Status: "planned", DueDate: "2026-12-22"},
		{Direction: "out", Amount: 3e6, Status: "planned", DueDate: "2026-12-25"},
		{Direction: "out", Amount: 1e6, Status: "planned", DueDate: "2026-12-28"},
	}
	if calculateRoom(d, now).Gap != nil {
		t.Fatal("unknown balance")
	}
	d.CashOpening = &finance.CashOpening{Amount: 1e6, Date: "2026-12-20"}
	r := calculateRoom(d, now)
	if r.Gap == nil || *r.Gap != (scheduleGap{FirstDate: "2026-12-22", First: 1e6, PeakDate: "2026-12-25", Peak: 4e6}) || *r.Forecast != 4e6 || *r.Spendable != 0 {
		t.Fatal(r)
	}
	if text := roomReply(d, now, "cuối tháng").Message; !strings.Contains(text, "22/12") || !strings.Contains(text, "25/12") {
		t.Fatal(text)
	}
	d.CashPlans[0].DueDate = "2026-12-21"
	if calculateRoom(d, now).Gap != nil {
		t.Fatal("income precedes payments")
	}
	d.CashPlans = append(d.CashPlans, finance.CashPlan{Direction: "out", Amount: 2e6, Status: "planned", DueDate: "2026-11-20"})
	if g := calculateRoom(d, now).Gap; g == nil || g.FirstDate != "2026-12-20" || g.Peak != 1e6 {
		t.Fatal(g)
	}
}

func TestScheduleChangeNotice(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, spendZone)
	before := finance.Empty()
	before.CashOpening = &finance.CashOpening{Amount: 1e6, Date: "2026-12-20"}
	after := before
	after.CashPlans = []finance.CashPlan{{Status: "planned", Direction: "out", DueDate: "2026-12-25", Amount: 3e6}}
	if msg := scheduleChangeNotice(before, after, now); !strings.Contains(msg, "2.000.000 ₫ ngày 25/12") {
		t.Fatal(msg)
	}
	if msg := scheduleChangeNotice(after, after, now); msg != "" {
		t.Fatal(msg)
	}
	if msg := scheduleChangeNotice(after, before, now); !strings.Contains(msg, "không còn") {
		t.Fatal(msg)
	}
	before.CashOpening = nil
	if msg := scheduleChangeNotice(after, before, now); msg != "" {
		t.Fatal(msg)
	}
}

func TestCashPlanLookup(t *testing.T) {
	d := finance.Empty()
	row := finance.CashPlan{ID: "rent", Title: "Tiền thuê nhà", Direction: "out", Amount: 20e6, DueDate: "2026-12-21", Status: "planned"}
	d.CashPlans = []finance.CashPlan{row}
	for _, change := range []func(*finance.CashPlan){
		func(p *finance.CashPlan) { p.Direction = "in" },
		func(p *finance.CashPlan) { p.Amount = 2e6 },
		func(p *finance.CashPlan) { p.DueDate = "2027-01-21" },
		func(p *finance.CashPlan) { p.Title = "Tiền điện" },
	} {
		other := row
		change(&other)
		other.ID = "other"
		d.CashPlans = append(d.CashPlans, other)
	}
	args := map[string]any{"kind": "cash_plan", "query": "thue nha", "amount": 20e6, "direction": "expense", "fromDate": row.DueDate, "toDate": row.DueDate}
	const tool = "list_financial_records"
	if err := validateExtra(tool, args); err != nil {
		t.Fatal(err)
	}
	result, err := readMCPRecords(d, tool, args)
	if err != nil {
		t.Fatal(err)
	}
	plans := result.(map[string]any)["records"].([]finance.CashPlan)
	if len(plans) != 1 || plans[0] != row {
		t.Fatal(plans)
	}
	args["wallet"] = "cash"
	if validateExtra(tool, args) == nil {
		t.Fatal("unsupported filter ignored")
	}
}

func TestSavingsAcrossMonth(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.PlanConfigured = true
	d.CashOpening = &finance.CashOpening{Date: "2026-12-30", Amount: 10e6}
	d.SavingsGoals = []finance.SavingsGoal{{Name: "Du lịch", Target: 5e6, DueDate: "2027-01-03"}}
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", Status: "planned", Amount: 1e6, DueDate: "2026-12-31"},
		{Direction: "in", Status: "planned", Amount: 20e6, DueDate: "2027-01-01"},
		{Direction: "out", Status: "planned", Amount: 6e6, DueDate: "2027-01-03"},
		{Direction: "out", Status: "planned", Amount: 2e6, DueDate: "2027-01-04"},
	}
	c := savingsNotice(d, now)
	if len(c.Rows) != 3 || c.Rows[1].Amount != 8e6 || c.Rows[2].Amount != 1e6 || !strings.Contains(c.Detail, "4.000.000") {
		t.Fatal(c)
	}
	// A goal due today must not consume rent due next week. Day eight is excluded.
	d.SavingsGoals[0].DueDate = "2026-12-30"
	d.CashPlans = append(d.CashPlans, finance.CashPlan{Direction: "out", Status: "planned", Amount: 9e6, DueDate: "2027-01-07"})
	if c = savingsNotice(d, now); c.Rows[2].Amount != 1e6 || !strings.Contains(c.Rows[2].Detail, "06/01") {
		t.Fatal(c)
	}
}

func TestSavingsNoticeWithCard(t *testing.T) {
	now := time.Date(2026, 12, 30, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.PlanConfigured = true
	d.CashOpening = &finance.CashOpening{Date: "2026-12-30", Amount: 8e6}
	d.SavingsGoals = []finance.SavingsGoal{{Name: "Học phí", Target: 3e6, DueDate: "2027-01-02"}}
	d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "planned", DueDate: "2027-01-01", Amount: 2e6}}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", DueDay: 31, Balance: 7e6, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-31", StatementBalance: 7e6, MinimumDue: 5e5, Method: "minimum"}}}}
	c := savingsNotice(d, now)
	if c.Rows[2].Amount != 55e5 || c.Rows[3].Amount != 0 || !strings.Contains(c.Detail, "đã thiếu 1.000.000") || !strings.Contains(c.Detail, "còn thiếu 4.000.000") {
		t.Fatal(c)
	}
	d.Debts[0].Balance = 5e6
	if c = savingsNotice(d, now); !strings.Contains(c.Detail, "đối chiếu") || len(c.Rows) != 1 {
		t.Fatal(c)
	}
}

func TestFullStatementRoom(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-20", Amount: 6e6}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Balance: 6e6, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-25", StatementBalance: 7e6, MinimumDue: 5e5, Method: "minimum"}}}}
	d.Payments = []finance.Payment{{DebtID: "card", Period: "2026-12", Date: "2026-12-10", Principal: 15e5}, {DebtID: "card", Period: "2026-12", Date: "2026-12-30", Principal: 2e5}}
	r := calculateRoom(d, now)
	if r.Due != 0 || r.StatementExtra != 55e5 || r.StatementRoom == nil || *r.StatementRoom != 5e5 {
		t.Fatal(r)
	}
	d.Debts[0].Balance = 4e6
	r = calculateRoom(d, now)
	if !r.StatementCheck || r.StatementRoom != nil {
		t.Fatal(r)
	}
	d.Preferences.MonthlyIncome = 20e6
	result := spendingBehaviorMCP(d, now, 0).(map[string]any)
	priceComparison(result, map[string]any{"purchasePrice": 5e5}, d.Preferences)
	advice := result["purchaseAdvice"].(map[string]any)
	if advice["roomAfterPurchase"] != nil || advice["oneTimeFlexibleCap"].(*float64) != nil || result["dailyLimitAfterDatedGoals"].(*float64) != nil {
		t.Fatal(advice)
	}
}

func TestPaydayReserveMatrix(t *testing.T) {
	now := time.Date(2028, 2, 1, 10, 0, 0, 0, spendZone)
	hidden, total := 0, 0
	for _, cash := range []int{2, 6, 12, 19} {
		for _, rent := range []int{3, 5, 8, 11} {
			for _, salary := range []int{6, 12, 20} {
				for _, payday := range []int{3, 10, 20} {
					for _, bill := range []int{2, 4, 7, 13} {
						for _, reserve := range []int{1, 3} {
							total++
							d := finance.Empty()
							d.CashOpening = &finance.CashOpening{Date: "2028-02-01", Amount: float64(cash) * 1e6}
							d.Preferences.Reserve = float64(reserve) * 1e6
							d.CashPlans = []finance.CashPlan{
								{Direction: "out", Amount: float64(rent) * 1e6, Status: "planned", DueDate: "2028-02-05"},
								{Direction: "out", Amount: float64(bill) * 1e6, Status: "planned", DueDate: "2028-02-15"},
								{Direction: "in", Amount: float64(salary) * 1e6, Status: "planned", DueDate: now.AddDate(0, 0, payday-1).Format(time.DateOnly)},
							}
							room := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)["cashRoom"].(cashRoom)
							end := cash + salary - rent - bill
							low := min(cash, end)
							if payday > 5 {
								low = min(low, cash-rent)
							}
							if payday > 15 {
								low = min(low, cash-rent-bill)
							}
							check := func(g *scheduleGap, want int) bool {
								return want <= 0 && g == nil || want > 0 && g != nil && g.Peak == float64(want)*1e6
							}
							if room.Forecast == nil || *room.Forecast != float64(end)*1e6 || !check(room.Gap, -low) || !check(room.ProtectedGap, reserve-low) {
								t.Fatal(d, room)
							}
							if end >= reserve && room.ProtectedGap != nil {
								hidden++
							}
						}
					}
				}
			}
		}
	}
	if total != 1152 || hidden != 294 {
		t.Fatal(total, hidden)
	}
}

func TestPriorityReply(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-21", Amount: 2e6}
	d.Preferences.Reserve = 1e6
	for _, day := range []string{"2026-12-31", "2026-12-25", "2026-11-30", "2026-12-28", "2026-12-22", "2027-01-01"} {
		d.CashPlans = append(d.CashPlans, finance.CashPlan{Title: day, Status: "planned", Direction: "out", Amount: 1e6, DueDate: day})
	}
	reply := priorityReply(d, now, false, nil, 1)
	c := reply.report
	if !strings.Contains(reply.Message, "Riêng hóa đơn, thiếu tối đa 3.000.000 ₫") || !strings.Contains(reply.Message, "không cộng lại") {
		t.Fatal(reply.Message)
	}
	if c == nil || *c.Amount != 5e6 || len(c.Rows) != 4 || c.More != 1 || c.Rows[0].Label != "2026-11-30" || c.Rows[1].Label != "2026-12-22" || !strings.Contains(reply.Message, "4.000.000 ₫ ngày 31/12") || !strings.Contains(reply.Message, "từ 22/12") {
		t.Fatal(reply.Message)
	}
	next := priorityReply(d, now, false, c, 1)
	if next.report == nil || len(next.report.Rows) != 1 || next.report.Rows[0].Label != "2026-12-31" || *next.report.Amount != 5e6 || next.report.More != 0 {
		t.Fatal(next.Message)
	}
	if done := priorityReply(d, now, false, next.report, 1); !strings.Contains(done.Message, "đã xem hết") {
		t.Fatal(done.Message)
	}
	if reset := priorityReply(d, now, false, c, 2); !strings.Contains(reset.Message, "lại từ đầu") || reset.report.Rows[0] != c.Rows[0] {
		t.Fatal(reset.Message)
	}

}

func TestPriorityProtectOnly(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	before := finance.Empty()
	before.CashOpening = &finance.CashOpening{Date: "2026-12-21", Amount: 5e6}
	before.Preferences.Reserve = 2e6
	after := before
	after.CashPlans = []finance.CashPlan{{Title: "Thuê nhà", Status: "planned", Direction: "out", Amount: 4e6, DueDate: "2026-12-23"}}
	if msg := scheduleChangeNotice(before, after, now); !strings.HasSuffix(msg, priorityPrompt) {
		t.Fatal(msg)
	}
	msg := priorityReply(after, now, false, nil, 1).Message
	if !strings.Contains(msg, "đủ trả hóa đơn") || !strings.Contains(msg, "1.000.000 ₫ ngày 23/12") || strings.Contains(msg, "dời hạn") {
		t.Fatal(msg)
	}
}

func TestWeekNoticeAcrossYear(t *testing.T) {
	now := time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC) // 29/12 VN
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{
		{Title: "Thuê nhà", Direction: "out", Status: "planned", Amount: 7e6, DueDate: "2027-01-05"},
		{Title: "Sau tuần", Direction: "out", Status: "planned", Amount: 9e6, DueDate: "2027-01-06"},
		{Title: "Lương", Direction: "in", Status: "planned", Amount: 10e6, DueDate: "2027-01-05"},
	}
	if weekNotice(d, now) != "" {
		t.Fatal("missing cash")
	}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-29", Amount: 5e6}
	if msg := weekNotice(d, now); !strings.Contains(msg, "2.000.000 ₫ ngày 05/01") {
		t.Fatal(msg)
	}
	r, rows := weekSchedule(d, now)
	if len(rows) != 2 || r.Due != 7e6 || r.Incoming != 10e6 {
		t.Fatal(rows, r)
	}
	d.CashPlans[2].DueDate = "2027-01-04"
	if msg := weekNotice(d, now); msg != "" {
		t.Fatal(msg)
	}
}

func TestGoalContributionSchedule(t *testing.T) {
	now := time.Date(2026, 12, 30, 19, 0, 0, 0, time.UTC)
	d := finance.Empty()
	d.SavingsGoals = []finance.SavingsGoal{
		{Target: 10e6, Saved: 2e6, DueDate: "2027-01-01"},
		{Target: 1e6, DueDate: "2026-12-31"},
		{Target: 1e6, DueDate: "2026-12-31"},
		{Target: 9e6, DueDate: "2026-12-30"},
		{Target: 8e6},
		{Target: 7e6, Saved: 7e6},
	}
	c := monthlyGoalPlan(d, now, nil)
	if !strings.HasSuffix(c.Detail, goalCashPrompt) || strings.Count(c.Detail, "?") != 1 {
		t.Fatal(c.Detail)
	}
	if c.Amount == nil || *c.Amount != 5e6 || c.Rows[0].Amount != 10e6 || c.Rows[1].Amount != 2e6 || c.Rows[2].Amount != 3e6 || !strings.Contains(c.Detail, "1 mục tiêu quá hạn và 1 mục tiêu chưa có hạn") {
		t.Fatal(c)
	}
	d.SavingsGoals[1].Target = 8e6
	if got := monthlyGoalPlan(d, now, nil); *got.Amount != 9e6 {
		t.Fatal(got)
	}
	d.SavingsGoals = d.SavingsGoals[:1]
	d.SavingsGoals[0].DueDate = "2027-02-28"
	if got := monthlyGoalPlan(d, now, nil); *got.Amount != 2666667 {
		t.Fatal(got)
	}
	d.SavingsGoals[0].DueDate = ""
	if got := monthlyGoalPlan(d, now, nil); got.Amount != nil {
		t.Fatal(got)
	}
}

func TestGoalFirstPayment(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.SavingsGoals = []finance.SavingsGoal{{Target: 1e6, DueDate: "2026-12-27"}, {Target: 2e6, DueDate: "2026-12-30"}, {Target: 7e6, DueDate: "2027-01-12"}, {Target: 2e6, DueDate: "2027-03-12"}}
	for _, tc := range []struct {
		first, want float64
		label       string
	}{
		{0, 3e6, "Cần bù trong tháng này"}, {2e6, 1e6, "Cần bù trong tháng này"}, {3e6, 7e6, "Mỗi tháng từ tháng sau"}, {10e6, 666667, "Mỗi tháng từ tháng sau"}, {13e6, 0, "Mỗi tháng từ tháng sau"},
	} {
		c := monthlyGoalPlan(d, now, &tc.first)
		row := c.Rows[len(c.Rows)-1]
		if row.Label != tc.label || row.Amount != tc.want {
			t.Fatal(tc, c)
		}
	}
	prior := monthlyGoalPlan(d, now, nil)
	if goalTrial("ghi góp 1 triệu", &prior, now) != nil || goalTrial("nếu tháng này góp 1 triệu thì sao", &prior, now.AddDate(0, 0, 1)) != nil {
		t.Fatal("unexpected trial")
	}
	for _, n := range []any{-1.0, 0.5, "1 triệu", nil} {
		if _, ok := monthlyGoalArgs(map[string]any{"view": "monthly", "firstContribution": n}); ok {
			t.Fatal(n)
		}
	}
}

func TestFirstDayGapIncludesAllDebits(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Amount: 1e6, Date: "2026-12-30"}
	d.CashPlans = []finance.CashPlan{
		{Status: "planned", Direction: "out", DueDate: "2026-12-31", Amount: 2e6},
		{Status: "planned", Direction: "in", DueDate: "2026-12-31", Amount: 1e6},
		{Status: "planned", Direction: "out", DueDate: "2026-12-31", Amount: 3e6},
		{Status: "planned", Direction: "out", DueDate: "2027-01-01", Amount: 5e6},
	}
	r, _ := weekSchedule(d, now)
	if r.Gap == nil || r.Gap.First != 4e6 || r.Gap.Peak != 8e6 || r.Gap.PeakDate != "2027-01-01" {
		t.Fatal(r.Gap)
	}
	d.Preferences.Reserve = 2e6
	r, _ = weekSchedule(d, now)
	if r.ProtectedGap == nil || r.ProtectedGap.First != 1e6 || r.ProtectedGap.Peak != 10e6 {
		t.Fatal(r.ProtectedGap)
	}
}

func TestDelayedSalaryTrial(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-30", Amount: 1e6}
	d.Preferences.Reserve = 5e5
	d.CashPlans = []finance.CashPlan{
		{Title: "Tiền lương", Direction: "in", Status: "planned", Amount: 10e6, DueDate: "2026-12-31"},
		{Title: "Tiền thưởng", Direction: "in", Status: "planned", Amount: 1e6, DueDate: "2026-12-31"},
		{Title: "Tiền nhà", Direction: "out", Status: "planned", Amount: 5e6, DueDate: "2027-01-02"},
	}
	for delay, want := range map[int]string{1: "vẫn đủ trả", 2: "thiếu tối đa 3.000.000", 7: "3.500.000"} {
		r := salaryTrial(d, now, delay, salaryAssumptions{})
		if r.report == nil || !strings.Contains(r.Message, want) || d.CashPlans[0].DueDate != "2026-12-31" {
			t.Fatal(r.Message)
		}
	}
	trial := d
	trial.CashPlans = d.CashPlans[2:]
	reply, ok := salaryTool(trial, now, map[string]any{"salaryDelayDays": 3.0, "salaryDate": "2026-12-31", "salaryAmount": 10e6, "trialCash": 2e6})
	if !ok || reply.report == nil || !strings.Contains(reply.Message, "3.000.000") || !strings.Contains(reply.Message, "03/01") || d.CashOpening.Amount != 1e6 {
		t.Fatal(reply.Message)
	}
	d.CashPlans[1].Title = "Lương tháng 13"
	if r := salaryTrial(d, now, 2, salaryAssumptions{}); r.report != nil || !strings.Contains(r.Message, "kỳ nào") {
		t.Fatal(r)
	}
	for _, args := range []map[string]any{{"salaryDelayDays": 3.0, "salaryDate": "2027-01-07"}, {"salaryDelayDays": 3.0, "salaryAmount": -1.0}, {"salaryDelayDays": 1.5}, {"salaryDelayDays": 31.0}, {"salaryDelayDays": 1.0, "monthlySupport": 0.0}} {
		if _, ok := salaryTool(d, now, args); ok {
			t.Fatal(args)
		}
	}
}

func TestSalaryAssumptions(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, spendZone)
	m := []aiMessage{{"user", "Nếu lương trễ 3 ngày thì sao?"}, {"assistant", salaryMissing}, {"user", "10 triệu ngày mai"}, {"assistant", salaryCash}, {"user", "Mình còn 2 triệu"}}
	days, trial := salaryContext(m, now)
	if days != 3 || trial.amount != 10e6 || trial.date != "2027-01-01" || trial.cash == nil || *trial.cash != 2e6 {
		t.Fatal(days, trial)
	}
	if _, save, clarify := contextualCash(m); save || clarify {
		t.Fatal("simulation cannot reset balance")
	}
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{Type: "income", Amount: 1e6, Date: "2026-12-31"}}
	d.CashPlans = []finance.CashPlan{{Title: "Nhà", Direction: "out", Status: "planned", DueDate: "2027-01-02", Amount: 5e6}}
	r := salaryTrial(d, now, days, trial)
	if !strings.Contains(r.Message, "3.000.000") || len(d.CashPlans) != 1 || d.CashOpening != nil {
		t.Fatal(r.Message)
	}
	for _, q := range []string{"Ghi chi 2 triệu", "Lưu số dư 2 triệu", "2 triệu?"} {
		m[4].Content = q
		if n, _ := salaryContext(m, now); n != 0 {
			t.Fatal(q)
		}
	}
	m[1].Content, m[2].Content = salaryChoice, "ngày mai"
	if _, a := salaryContext(m[:3], now); a.date != "2027-01-01" || a.amount != 0 {
		t.Fatal(a)
	}
	m[2].Content = "10 triệu vào 01/01/2027"
	if _, a := salaryContext(m[:3], now); a.date != "2027-01-01" {
		t.Fatal(a)
	}
}

func TestSalarySplitReplies(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, spendZone)
	for _, tc := range []struct{ first, ask, second string }{
		{"10 triệu", salaryAskDate, "ngày mai"},
		{"ngày mai", salaryAskAmount, "10 triệu"},
	} {
		m := []aiMessage{{"user", "Nếu lương trễ 3 ngày thì sao?"}, {"assistant", salaryMissing}, {"user", tc.first}}
		days, trial := salaryContext(m, now)
		if days != 3 || salaryTrial(finance.Empty(), now, days, trial).Message != tc.ask {
			t.Fatal(tc, trial)
		}
		m = append(m, aiMessage{"assistant", tc.ask}, aiMessage{"user", tc.second})
		days, trial = salaryContext(m, now)
		if days != 3 || trial.amount != 10e6 || trial.date != "2027-01-01" {
			t.Fatal(tc, trial)
		}
		m[0].Content = "Công ty lùi lịch lương ba hôm thì có sao không?"
		m[1].Content = "Nếu lương trễ 3 ngày: " + salaryMissing
		if n, a := salaryContext(m, now); n != days || a != trial {
			t.Fatal(n, a)
		}
		m[4].Content = "Ghi thu 10 triệu"
		if days, _ := salaryContext(m, now); days != 0 {
			t.Fatal("new intent swallowed")
		}
	}
}

func TestStatementReviewProtectsOtherCards(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.Essentials = 1e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-21"}
	for _, id := range []string{"A", "B"} {
		d.Debts = append(d.Debts, finance.Debt{ID: id, Name: id, CreatedAt: "2026-11-01", Kind: "card", Balance: 3e6, DueDay: 23, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-23", StatementBalance: 35e5, MinimumDue: 5e5, Method: "minimum"}}})
		d.Payments = append(d.Payments, finance.Payment{DebtID: id, Date: "2026-12-19", Period: "2026-12", Principal: 5e5})
	}
	prompt := "Trong 7 ngày tới, sao kê A đến hạn ngày 23/12. Bạn đã trả đủ tối thiểu. Phần còn lại 3.000.000 ₫" + statementOffer
	for cash, want := range map[float64]float64{2e6: 0, 5e6: 1e6, 10e6: 3e6} {
		d.CashOpening.Amount = cash
		p := statementReviewReply(d, now, prompt, "", nil, nil)
		if p.report == nil || p.report.Amount == nil || *p.report.Amount != want {
			t.Fatalf("cash %v: %s", cash, p.Message)
		}
	}
	d.Debts[1].Name = "A"
	if statementReviewReply(d, now, prompt, "", nil, nil).report != nil {
		t.Fatal("ambiguous card")
	}
}

func TestBillLinksBeforeAdvice(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 12e6
	d.Preferences.Essentials = 2e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 10e6}
	d.Transactions = []finance.Transaction{
		{ID: "paid", Type: "expense", Date: "2026-12-21", Amount: 1e6},
		{ID: "refund", Type: "income", Date: "2026-12-22", Amount: 2e5, RefundOf: "paid"},
	}
	paid := finance.CashPlan{Direction: "out", SeriesID: "rent", Status: "completed", LinkedTransactionID: "paid", Amount: 1e6}
	d.CashPlans = []finance.CashPlan{paid,
		{Direction: "out", SeriesID: "rent", Status: "planned", DueDate: "2026-12-23", Amount: 3e6},
		{Direction: "in", Status: "completed"}, // Legacy record with no transaction link.
	}
	if r := spendingRoom(d, now); r.Incomplete || r.PaidBills != 8e5 || r.Spendable == nil || *r.Spendable != 4.2e6 {
		t.Fatal(r)
	}
	for _, bad := range []finance.CashPlan{
		paid,
		{Direction: "out", Status: "completed", LinkedTransactionID: "lost"},
		{Direction: "in", Status: "completed", LinkedTransactionID: "refund"},
	} {
		d.CashPlans[2] = bad
		if got := dailyReply(d, now); got.report != nil || got.Message != billLinkQuestion {
			t.Fatal(got)
		}
		if r, _ := weekSchedule(d, now); !r.Incomplete || r.question != billLinkQuestion {
			t.Fatal(r)
		}
	}
	d.CashPlans = []finance.CashPlan{{Direction: "in", Status: "completed", LinkedTransactionID: "paid"}}
	if r := calculateRoom(d, now); !r.Incomplete || r.Spendable != nil || r.Forecast != nil {
		t.Fatal(r)
	}
}

func TestGoalZeroBudgetAnswers(t *testing.T) {
	prior := &financeCard{Type: "savings", Title: monthlyGoalTitle, Detail: goalLivingPrompt}
	args := goalFollowup("0", prior, time.Now())
	if args["trialEssentials"] != float64(0) || goalBudgetQuestion(finance.Preferences{}, true, false) != goalReservePrompt {
		t.Fatal(args)
	}
	prior.Detail = goalReservePrompt
	args = goalFollowup("0 đồng", prior, time.Now())
	if args["trialReserve"] != float64(0) || goalBudgetQuestion(finance.Preferences{}, true, true) != "" {
		t.Fatal(args)
	}
}

func TestGoalPaydayAlreadyReserved(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.PlanConfigured = true
	d.Preferences.MonthlyIncome = 20e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-31", Amount: 9e6}
	d.SavingsGoals = []finance.SavingsGoal{{Target: 8e6, DueDate: "2027-01-01"}}
	d.CashPlans = []finance.CashPlan{
		{ID: "rent", Title: "Nhà", Direction: "out", Status: "planned", DueDate: "2027-01-02", Amount: 2e6},
		{ID: "salary", Title: "Lương", Direction: "in", Status: "planned", DueDate: "2027-01-10", Amount: 20e6},
	}
	c := monthlyGoalPlan(d, now, nil)
	if !strings.Contains(c.Detail, "thiếu 1.000.000 ₫ trước ngày lương") {
		t.Fatal(c)
	}
}

func TestGoalTrialCardTiming(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Reserve = 1e6
	d.Preferences.Essentials = 3e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-30", Amount: 20e6}
	d.SavingsGoals = []finance.SavingsGoal{{Name: "Học phí", Target: 8e6, DueDate: "2027-01-20"}}
	d.CashPlans = []finance.CashPlan{{Title: "Lương", Amount: 10e6, Direction: "in", DueDate: "2027-01-15", Status: "planned"}}
	d.Debts = []finance.Debt{{ID: "v", Name: "Visa", Kind: "card", Balance: 2e6, DueDay: 2, CreatedAt: "2026-01-01", CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-30", StatementBalance: 2e6, MinimumDue: 5e5, Method: "minimum"}}}}
	row := map[string]any{"card": "Visa", "month": "2027-01", "amount": 5e5}
	args := map[string]any{"view": "monthly", "cardMinimums": []any{row}}
	for _, tc := range []struct {
		date              string
		available, before float64
	}{
		{"", 13.5e6, 4e6}, {"2027-01-02", 13.5e6, 4e6}, {"2027-01-10", 14e6, 4.5e6}, {"2027-01-20", 14e6, 4e6},
	} {
		if tc.date != "" {
			row["dueDate"] = tc.date
		}
		c, ok := trialGoalPlan(d, now, nil, args)
		values := map[string]float64{}
		for _, r := range c.Rows {
			values[r.Label] = r.Amount
		}
		if !ok || values["Thu nhập cần tháng sau"] != 8.5e6 || values["Có thể dành ngay"] != tc.available || values["Cần giữ thêm trước ngày lương"] != tc.before || d.Debts[0].Name != "Visa" || len(d.CashPlans) != 1 {
			t.Fatal(tc, c)
		}
	}
	row["dueDate"] = "2027-02-01"
	if _, ok := trialGoalPlan(d, now, nil, args); ok {
		t.Fatal("accepted wrong period")
	}
}
