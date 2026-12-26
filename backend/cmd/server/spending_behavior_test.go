package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPriorRefundDoesNotResetLivingPlan(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Essentials = 3e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 12e6}
	d.Transactions = []finance.Transaction{
		{ID: "old", Date: "2026-11-02", Type: "expense", Amount: 2e6, Need: "essential"},
		{ID: "new", Date: "2026-12-03", Type: "expense", Amount: 2e6, Need: "essential"},
		{RefundOf: "old", Date: "2026-12-04", Type: "income", Amount: 2e6, Need: "essential"},
		{RefundOf: "new", Date: "2026-12-04", Type: "income", Amount: 5e5, Need: "essential"},
	}
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, spendZone)
	room := spendingRoom(d, now)
	if room.Essentials != 1.5e6 || *room.Cash != 12.5e6 || *room.Spendable != 11e6 {
		t.Fatal(room)
	}
	d.Transactions[1].Amount = 5e6
	r := spendingBehaviorMCP(d, now, 0).(map[string]any)
	if r["essentialSpentRecorded"] != 2.5e6 || r["estimatedFlexibleRemaining"] != 5.5e6 {
		t.Fatal(r)
	}
}

func TestSpendingBehaviorAggregates(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 20000000
	d.Preferences.Essentials = 7000000
	d.Preferences.Reserve = 3000000
	d.Transactions = []finance.Transaction{
		{ID: "x", Type: "expense", Amount: 2000000, Category: "food", Date: "2026-10-07", Need: "essential", Trigger: "planned", Note: "private note"},
		{ID: "y", Type: "expense", Amount: 1000000, Category: "shopping", Date: "2026-10-09", Need: "flexible", Trigger: "impulse", Note: "private note"},
		{ID: "z", Type: "expense", Amount: 500000, Category: "shopping", Date: "2026-09-12", Need: "flexible", Trigger: "planned"},
	}
	result := spendingBehaviorMCP(d, time.Date(2026, 10, 11, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600)), 4000000).(map[string]any)
	if result["estimatedFlexibleMonthlyLimit"].(float64) != 6000000 {
		t.Fatal(result)
	}
	if result["estimatedFlexibleRemaining"].(float64) != 5000000 {
		t.Fatal(result)
	}
	if result["impulsiveOrEmotionDrivenSpent"].(float64) != 1000000 {
		t.Fatal(result)
	}
	if result["expenseTransactions"].(int) != 2 || result["labeledTransactions"].(int) != 2 {
		t.Fatal(result)
	}
}
func TestSpendingWithoutIncomeDoesNotRecommend(t *testing.T) {
	d := finance.Empty()
	result := spendingBehaviorMCP(d, time.Date(2026, 10, 11, 10, 0, 0, 0, time.UTC), 0).(map[string]any)
	if result["estimatedFlexibleDailyLimit"].(float64) != 0 {
		t.Fatal(result)
	}
}

func TestSpendingPatternsRespectCorrections(t *testing.T) {
	now := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	d := finance.Empty()
	for _, days := range []int{0, 30, 90, -1} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "expense", Category: "Xe", Amount: 20000, Date: now.AddDate(0, 0, -days).Format("2006-01-02")})
	}
	d.Transactions[0].Amount = 30000
	got := spendingPatterns(d, now)
	if len(got) != 1 || got[0] != (spendingPattern{"Xe", 2, 25000, 30000, 20000}) {
		t.Fatal(got)
	}
	d.Transactions = d.Transactions[1:]
	if len(spendingPatterns(d, now)) != 0 {
		t.Fatal("deleted habit retained")
	}
}

func TestDailyBudgetBoundedByCashAndPlan(t *testing.T) {
	now := time.Date(2026, 12, 30, 16, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Reserve = 1e6
	d.Transactions = []finance.Transaction{{Date: "2026-12-29", Type: "expense", Category: "Cà phê", Amount: 50000}}
	d.CashPlans = []finance.CashPlan{{Status: "planned", Direction: "in", Amount: 9e6, DueDate: "2026-12-31"}}
	report := func() map[string]any { return mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any) }
	if report()["dailyLimitWithinCashAndPlan"].(*float64) != nil {
		t.Fatal("unknown cash")
	}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 1250000}
	r := report()
	if *r["dailyLimitWithinCashAndPlan"].(*float64) != 100000 {
		t.Fatal(r)
	}
	b, _ := json.Marshal(r["categorySuggestions"])
	if r["suggestionSource"] != "currentMonthToDate" || !strings.Contains(string(b), `"suggestedMonthlyLimit":50000`) {
		t.Fatal(string(b))
	}
	d.CashOpening.Amount = 100e6
	if *report()["dailyLimitWithinCashAndPlan"].(*float64) != 4475000 {
		t.Fatal("monthly limit ignored")
	}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Balance: 4e6}}
	if report()["dailyLimitWithinCashAndPlan"].(*float64) != nil {
		t.Fatal("missing statement")
	}
}

func TestRecurringBudgetResetsAndIncludesChildren(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 100000}}
	d.Transactions = []finance.Transaction{
		{Type: "expense", Date: "2026-12-10", Category: "Cà phê", Amount: 150000},
		{Type: "income", Date: "2026-12-12", Category: "Cà phê", Amount: 20000, RefundOf: "x"},
	}
	for month, want := range map[time.Month]string{12: "-30000", 13: "100000"} {
		r := spendingBehaviorMCP(d, time.Date(2026, month, 20, 0, 0, 0, 0, spendZone), 0).(map[string]any)
		raw, _ := json.Marshal(r["recurringCategoryBudgets"])
		if !strings.Contains(string(raw), `"remaining":`+want) {
			t.Fatal(string(raw))
		}
	}
}

func TestDailyLimitAfterDatedGoals(t *testing.T) {
	now := time.Date(2026, 12, 30, 20, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 12e6
	d.SavingsGoals = []finance.SavingsGoal{
		{Target: 3e6, Saved: 2e6, DueDate: "2026-12-30"},
		{Target: 4e6, DueDate: "2027-01-02"},
		{Target: 1e6, DueDate: "2026-12-29"},
		{Target: 1e6},
		{Target: 1e6, Saved: 1e6, DueDate: "2026-12-31"},
	}
	report := func() map[string]any { return spendingBehaviorMCP(d, now, 0).(map[string]any) }
	r := report()
	if r["savingsNeededThroughMonthEnd"] != 3e6 || r["overdueGoals"] != 1 || r["undatedGoals"] != 1 || r["dailyLimitAfterDatedGoals"].(*float64) != nil || r["savingsPlanGap"].(*float64) != nil {
		t.Fatal(r)
	}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-30", Amount: 8e6}
	r = report()
	if *r["dailyLimitWithinCashAndPlan"].(*float64) != 2.5e6 || *r["dailyLimitAfterDatedGoals"].(*float64) != 1e6 || *r["savingsPlanGap"].(*float64) != 0 {
		t.Fatal(r)
	}
	d.CashOpening.Amount = 5e6
	r = report()
	if *r["dailyLimitAfterDatedGoals"].(*float64) != 0 || *r["savingsPlanGap"].(*float64) != 1e6 {
		t.Fatal(r)
	}
}

func TestBudgetCeiling(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 7e6
	d.Budgets = []finance.Budget{
		{Category: "Ăn uống > Cafe", Limit: 500000},
		{Category: "Đồ uống", Limit: 1e6},
		{Category: "Ăn uống", Limit: 5e6},
		{Category: "Đi lại", Limit: 3e6},
		{Category: "Xăng xe", Limit: 2e6},
		{Category: "Học thêm > Anh văn", Limit: 1e6},
		{Category: "Học thêm", Limit: 2e6},
	}
	for _, item := range defaultGroups[0].Items[1:6] {
		d.Budgets = append(d.Budgets, finance.Budget{Category: "Ăn uống > " + item, Limit: 10000})
	}
	r := spendingBehaviorMCP(d, time.Now(), 0).(map[string]any)
	if *r["categoryLimitTotal"].(*float64) != 10e6 || *r["categoryLimitsAboveIncome"].(*float64) != 3e6 || r["moreBudgets"] != 2 {
		t.Fatal(r)
	}
	if msg := budgetPlanWarning(d); !strings.Contains(msg, "3.000.000 ₫") {
		t.Fatal(msg)
	}
	d.Preferences.MonthlyIncome = 10e6
	if msg := budgetPlanWarning(d); msg != "" {
		t.Fatal(msg)
	}
	d.Preferences.MonthlyIncome = 0
	if msg := budgetPlanWarning(d); !strings.Contains(msg, "bao nhiêu") {
		t.Fatal(msg)
	}
	d.Preferences.PlanConfigured = true
	r = spendingBehaviorMCP(d, time.Now(), 0).(map[string]any)
	if gap := r["categoryLimitsAboveIncome"].(*float64); gap == nil || *gap != 10e6 {
		t.Fatal("confirmed zero income must be compared with all category limits", gap)
	}
	if msg := budgetPlanWarning(d); !strings.Contains(msg, "10.000.000 ₫") || strings.Contains(msg, "bao nhiêu") {
		t.Fatal(msg)
	}
	d.Transactions = []finance.Transaction{{Type: "expense", Category: "Công tác > Xăng xe"}}
	if ceiling, _ := monthlyBudgetPlan(d, nil); ceiling != nil {
		t.Fatal("ambiguous fuel budget")
	}
}

func TestDailyCategoryCapSharesParentRoom(t *testing.T) {
	caps := []finance.Budget{{Category: "Ăn uống", Limit: 1000000}, {Category: "Ăn uống > Cà phê", Limit: 300000}, {Category: "Đi lại", Limit: 400000}}
	spent := map[string]int64{}
	addBudgetSpend(spent, spendPath("Ăn uống > Ăn sáng"), 889999)
	coffee := budgetKey(caps[1].Category)
	if got := budgetDailyLimits(caps, spent, 11); got[coffee] != 10000 || got[budgetKey("Đi lại")] != 36363 {
		t.Fatal(got)
	}
	addBudgetSpend(spent, spendPath("Ăn uống > Ăn sáng"), 120001)
	if got := budgetDailyLimits(caps, spent, 1); got[coffee] != 0 {
		t.Fatal(got)
	}
	addBudgetSpend(spent, spendPath("Ăn uống > Ăn sáng"), -50000)
	if got := budgetDailyLimits(caps, spent, 1); got[coffee] != 40000 {
		t.Fatal(got)
	}
}

func TestBudgetPace(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 2500000}}
	for _, day := range []string{"2028-02-01", "2028-02-02", "2028-02-07", "2028-02-20", "2028-01-10"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "expense", Date: day, Category: "Ăn sáng", Amount: 400000})
	}
	d.Transactions = append(d.Transactions, finance.Transaction{Type: "income", Date: "2028-02-07", Category: "Ăn sáng", Amount: 200000, RefundOf: "x"})
	for _, tc := range []struct {
		day  int
		want string
	}{
		{6, `"projectedMonthSpend":null`},
		{10, `"projectedMonthSpend":2900000,"projectedOverBy":400000`},
		{29, `"projectedMonthSpend":null`},
	} {
		r := spendingBehaviorMCP(d, time.Date(2028, 2, tc.day, 12, 0, 0, 0, spendZone), 0).(map[string]any)
		raw, _ := json.Marshal(r["recurringCategoryBudgets"])
		if !strings.Contains(string(raw), tc.want) {
			t.Fatal(tc.day, string(raw))
		}
	}
	d.Transactions[2].Date = "2028-02-02"
	r := spendingBehaviorMCP(d, time.Date(2028, 2, 10, 12, 0, 0, 0, spendZone), 0).(map[string]any)
	raw, _ := json.Marshal(r["recurringCategoryBudgets"])
	if !strings.Contains(string(raw), `"projectedMonthSpend":null`) {
		t.Fatal(string(raw))
	}
}

func TestBudgetFocusOutsideTopTen(t *testing.T) {
	d := finance.Empty()
	for _, g := range defaultGroups[:12] {
		if g.Name == "Nhà cửa" || g.Name == "Sức khỏe" {
			continue
		}
		d.Budgets = append(d.Budgets, finance.Budget{Category: g.Name, Limit: 10000})
	}
	d.Budgets = append(d.Budgets, finance.Budget{Category: "Sức khỏe", Limit: 3000000}, finance.Budget{Category: "Nhà cửa", Limit: 6000000})
	for _, day := range []string{"01", "03", "05"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "expense", Category: "Y tế", Amount: 500000, Date: "2026-12-" + day})
	}
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, spendZone)
	for label, want := range map[string]string{"": "Sức khỏe", "Nhà ở": "Nhà cửa"} {
		args := map[string]any{}
		if label != "" {
			args["category"] = label
		}
		key, ok := budgetFocus(args)
		if !ok {
			t.Fatal(args)
		}
		r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, key).(map[string]any)
		raw, _ := json.Marshal(r["recurringCategoryBudgets"])
		var rows []finance.Budget
		if json.Unmarshal(raw, &rows) != nil || len(rows) != 10 || rows[0].Category != want || r["moreBudgets"] != 2 || *r["categoryLimitTotal"].(*float64) != 9100000 {
			t.Fatal(string(raw), r)
		}
	}
	for _, args := range []map[string]any{{"category": "Cafe", "purchasePrice": 1.5}, {"purchasePrice": 1000.0, "other": 1}, {"category": "Cafe", "purchasePrice": 0.0}, {"category": 42}, {"category": ""}, {"category": "Nhà cửa", "amount": 1}} {
		if _, ok := budgetFocus(args); ok {
			t.Fatal(args)
		}
	}
}

func TestOneTimeFlexibleCap(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 110001}, {Category: "Ăn uống > Cafe", Limit: 300000}}
	for _, group := range defaultGroups {
		if group.Name != "Ăn uống" {
			d.Budgets = append(d.Budgets, finance.Budget{Category: group.Name, Limit: 10000})
		}
	}
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Reserve = 500000
	d.SavingsGoals = []finance.SavingsGoal{{Target: 550000, DueDate: "2026-12-31"}}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	for _, tc := range []struct {
		cash float64
		want string
	}{{0, "null"}, {2e6, "110001"}, {1110001, "60001"}, {1e6, "0"}} {
		if tc.cash > 0 {
			d.CashOpening = &finance.CashOpening{Date: "2026-12-21", Amount: tc.cash}
		}
		r := spendingBehaviorMCP(d, now, 0, budgetKey("Ăn uống > Cafe")).(map[string]any)
		raw, _ := json.Marshal(r["recurringCategoryBudgets"])
		var rows []map[string]json.RawMessage
		if json.Unmarshal(raw, &rows) != nil || len(rows) != 10 || string(rows[0]["oneTimeFlexibleCap"]) != tc.want || string(rows[0]["remainingWithinParents"]) != "110001" || string(rows[0]["dailyCategoryCap"]) != "10000" {
			t.Fatal(tc, string(raw))
		}
	}
}

func TestPurchaseFocusOutsideTopTen(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 2e6}
	d.SavingsGoals = []finance.SavingsGoal{{Target: 15e5, DueDate: "2026-12-31"}}
	for _, group := range defaultGroups {
		if group.Name != "Ăn uống" {
			d.Budgets = append(d.Budgets, finance.Budget{Category: group.Name, Limit: 10000})
		}
	}
	d.Budgets = append(d.Budgets, finance.Budget{Category: "Ăn uống", Limit: 1e6})
	for _, want := range []string{"Ăn uống", "Ăn uống > Cafe"} {
		if want != "Ăn uống" {
			d.Budgets = append(d.Budgets, finance.Budget{Category: want, Limit: 7e5})
		}
		r := spendingBehaviorMCP(d, time.Date(2026, 12, 20, 0, 0, 0, 0, spendZone), 0, budgetKey("Cafe")).(map[string]any)
		advice := r["purchaseAdvice"].(map[string]any)
		if *advice["oneTimeFlexibleCap"].(*float64) != 5e5 || advice["sharedOnly"] != (want == "Ăn uống") {
			t.Fatal(advice)
		}
		raw, _ := json.Marshal(r["recurringCategoryBudgets"])
		var rows []struct {
			Category           string
			OneTimeFlexibleCap float64
		}
		if json.Unmarshal(raw, &rows) != nil || len(rows) != 10 || rows[0].Category != want || rows[0].OneTimeFlexibleCap != 5e5 {
			t.Fatal(want, rows)
		}
	}
	d.Budgets = append(d.Budgets, finance.Budget{Category: "Công tác > Cafe", Limit: 50000})
	r := spendingBehaviorMCP(d, time.Date(2026, 12, 20, 0, 0, 0, 0, spendZone), 0, budgetKey("Cafe")).(map[string]any)
	advice := r["purchaseAdvice"].(map[string]any)
	if advice["ambiguous"] != true || advice["oneTimeFlexibleCap"].(*float64) != nil {
		t.Fatal(advice)
	}
	advice["purchasePrice"] = 75000.0
	card := reportCard("analyze_spending_behavior", r, d)
	if !strings.Contains(card.Detail, "Ăn uống > Cafe") || !strings.Contains(card.Detail, "Công tác > Cafe") || len(card.Rows) != 0 {
		t.Fatal(card)
	}
}

func TestIrregularIncome(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{Type: "income", Date: "2026-10-01", Amount: 12e6},
		{Type: "income", Date: "2026-11-11", Amount: 7e6},
		{Type: "income", Date: "2026-11-12", Amount: 3e6, RefundOf: "expense"},
		{Type: "income", Date: "2027-01-01", Amount: 1e6},
	}
	d.Receivables = []finance.Receivable{{Receipts: []finance.LoanReceipt{{Date: "2026-11-30", Amount: 5e6, Interest: 1e6}}}}
	get := func() map[string]any {
		return spendingBehaviorMCP(d, time.Date(2027, 1, 3, 12, 0, 0, 0, spendZone), 0).(map[string]any)
	}
	r := get()
	if r["lowestRecordedMonthlyIncome"].(*float64) != nil || r["lowIncomePlanNet"].(*float64) != nil {
		t.Fatal(r)
	}
	now := time.Date(2027, 1, 31, 0, 0, 0, 0, spendZone)
	if p := incomeReference(d, now); p.report != nil || p.Message != planIncome {
		t.Fatal(p)
	}
	d.Transactions = append(d.Transactions, finance.Transaction{Type: "income", Date: "2026-12-31", Amount: 16e6})
	prompt := incomeReference(d, now)
	history := []aiMessage{{"user", "Lập ngân sách tháng này"}, {"assistant", prompt.Message}, {"user", "Cứ lấy mức đó"}}
	if a := planAnswers(history); a[planIncome] != 8e6 {
		t.Fatal(prompt.Message, a)
	}
	history[1].Content = planIncome
	if a := planAnswers(history); a != nil {
		t.Fatal("accepted a number that was not offered", a)
	}
	r = get()
	months := r["recordedIncomeByMonth"].(map[string]float64)
	if len(months) != 3 || months["2026-10"] != 12e6 || months["2026-11"] != 8e6 || months["2026-12"] != 16e6 || *r["lowestRecordedMonthlyIncome"].(*float64) != 8e6 || r["configuredIncome"] != false {
		t.Fatal(r)
	}
	d.Preferences.Essentials = 7e6
	d.Preferences.Reserve = 2e6
	if *get()["lowIncomePlanNet"].(*float64) != -1e6 {
		t.Fatal("expected low-month shortfall")
	}
	c := irregularReply(d, time.Date(2027, 1, 31, 0, 0, 0, 0, spendZone), nil).report
	if c == nil || c.Rows[len(c.Rows)-1].Label != "Thiếu theo kế hoạch" || c.Rows[len(c.Rows)-1].Amount != 1e6 {
		t.Fatal(c)
	}

}

func TestFinancingCostsCountAgainstCategoryNotPrincipal(t *testing.T) {
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2027-01-01", Amount: 20e6}
	d.Preferences.MonthlyIncome = 12e6
	d.Budgets = []finance.Budget{{Category: "Ngân hàng", Limit: 1e6}}
	d.Payments = []finance.Payment{
		{Date: "2026-12-01", Fee: 1e5},
		{Date: "2027-01-02", Principal: 5e6, Interest: 2e5},
		{Date: "2027-01-03", CardMethod: "rollover", Fee: 4e5},
		{Date: "2027-01-11", Interest: 1e6},
	}
	r := spendingBehaviorMCP(d, time.Date(2027, 1, 10, 9, 0, 0, 0, spendZone), 56e5, budgetKey("Ngân hàng")).(map[string]any)
	row := r["recurringCategoryBudgets"].([]budgetStatus)[0]
	cap := r["purchaseAdvice"].(map[string]any)["oneTimeFlexibleCap"].(*float64)
	if row.Remaining != 4e5 || row.ActiveDays != 2 || cap == nil || *cap != 4e5 || r["estimatedFlexibleRemaining"] != 64e5 {
		t.Fatal(row, cap, r["estimatedFlexibleRemaining"])
	}
	if msg := r["monthComparison"].(string); !strings.Contains(msg, "Tăng 500.000 ₫") {
		t.Fatal(msg)
	}
}

func TestMonthComparison(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2028, 3, 31, 10, 0, 0, 0, spendZone)
	d.Transactions = []finance.Transaction{
		{Date: "2028-02-29", Type: "expense", Amount: 90000, Category: "Ăn uống > Ăn sáng"},
		{Date: "2028-03-01", Type: "expense", Amount: 150000, Category: "Ăn uống > Ăn trưa"},
		{Date: "2028-03-29", Type: "income", Amount: 20000, RefundOf: "lunch", Category: "Ăn uống > Ăn trưa"},
		{Date: "2028-03-30", Type: "expense", Amount: 500000, Category: "Đi lại"},
	}
	d.Transfers = []finance.Transfer{{Date: "2028-03-10", Fee: 1000}}
	got := compareMonthSpend(d, now)
	for _, s := range []string{"29 ngày", "131.000 ₫", "Tăng 41.000 ₫", "Ăn uống · tăng 40.000 ₫"} {
		if !strings.Contains(got, s) {
			t.Fatal(got)
		}
	}
	d.Transactions = d.Transactions[1:]
	if got := compareMonthSpend(d, now); !strings.Contains(got, "Chưa đủ") || strings.Contains(got, "Tăng") {
		t.Fatal(got)
	}
}

func TestNoIncomeScenario(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, spendZone)
	scenario := func() map[string]any {
		return spendingBehaviorMCP(d, now, 2e6).(map[string]any)["noIncomeScenario"].(map[string]any)
	}
	d.Preferences.Reserve = 50e6
	d.Preferences.Essentials = 8e6
	if scenario() != nil {
		t.Fatal("reserve setting is not cash")
	}
	d.Debts = []finance.Debt{{ID: "loan", Kind: "bank", Balance: 20e6, Original: 20e6, Minimum: 2e6, DueDay: 1, CreatedAt: "2026-12-20"}}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-20", Amount: 39e6}
	d.CashPlans = []finance.CashPlan{
		{Direction: "in", Amount: 100e6, DueDate: "2026-12-25", Status: "planned"},
		{Direction: "out", Amount: 2e6, DueDate: "2026-12-25", Status: "planned"},
	}
	d.SavingsGoals = []finance.SavingsGoal{{Name: "Học phí", Target: 7e6, Saved: 4e6}}
	r := scenario()
	if r["monthEndNetIncludingReserve"] != 25e6 || r["fullMonthsAfterThisMonth"] != float64(2) || r["gapForThreeMoreMonths"] != 5e6 {
		t.Fatal(r)
	}
	d.CashPlans = append(d.CashPlans,
		finance.CashPlan{Direction: "out", Amount: 16e6, DueDate: "2027-01-31", Status: "planned"},
		finance.CashPlan{Direction: "in", Amount: 50e6, DueDate: "2027-01-01", Status: "planned"},
		finance.CashPlan{Direction: "out", Amount: 50e6, DueDate: "2027-02-01", Status: "cancelled"},
		finance.CashPlan{Direction: "out", Amount: 50e6, DueDate: "2027-04-01", Status: "planned"})
	r = scenario()
	if r["firstShortMonth"] != "2027-01" || r["firstShortfall"] != 1e6 || r["fullMonthsAfterThisMonth"] != float64(0) || r["gapForThreeMoreMonths"] != 21e6 {
		t.Fatal(r)
	}
	card := finance.Debt{ID: "card", Kind: "card", Balance: 3e6, DueDay: 15, CreatedAt: "2027-02-01"}
	d.Debts = append(d.Debts, card)
	r = scenario()
	if reply := stressProjection(d, now, stressTrial{}, false); !strings.Contains(reply.Message, "Chưa đủ dữ liệu") || strings.Contains(reply.Message, "Tổng cần bù") {
		t.Fatal(reply.Message)
	}
	if r["incompleteFrom"] != "2027-02" || r["firstShortfall"] != 1e6 || r["gapForThreeMoreMonths"] != nil {
		t.Fatal(r)
	}
	d.Debts = d.Debts[:1]
	d.CashPlans = d.CashPlans[:2]
	d.CashOpening.Amount = 13e6
	r = scenario()
	if r["monthEndNetIncludingReserve"] != -1e6 || r["fullMonthsAfterThisMonth"] != float64(0) || r["gapForThreeMoreMonths"] != 31e6 {
		t.Fatal(r)
	}
	d.Preferences.Essentials = 0
	if scenario() != nil {
		t.Fatal("unknown living costs")
	}
}

func TestInterestFreePayoffProjection(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Kind: "personal", Balance: 25e5, Original: 3e6, InterestFree: true, Minimum: 2e6, DueDay: 31, CreatedAt: "2026-12-01"}}
	d.Debts[0].RepaymentType = "installment"
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2026-12-12", Principal: 5e5, Fee: 50000}}
	if due := paymentSchedule(d, now, true); len(due) != 1 || due[0].Amount != 15e5 {
		t.Fatal(due)
	}
	if _, overdue := priorShortfall(d.Debts[0], d.Payments, now.AddDate(0, 1, 0)); overdue != 15e5 {
		t.Fatal(overdue)
	}
	if plan := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any); plan["monthlyDebtAllocation"] != 2050000.0 {
		t.Fatal(plan["monthlyDebtAllocation"])
	}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-20", Amount: 65e5}
	d.Preferences.Essentials = 1e6
	if due := nextMonthPayments(d, now)["plannedOutflow"]; due != 1e6 {
		t.Fatal(due)
	}
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)["noIncomeScenario"].(map[string]any)
	costs := r["costsByMonth"].(map[string]float64)
	if costs["2027-01"] != 2e6 || costs["2027-02"] != 1e6 || r["gapForThreeMoreMonths"] != float64(0) || d.Debts[0].Balance != 25e5 {
		t.Fatal(r)
	}
	d.Debts[0].InterestFree = false
	if due := nextMonthPayments(d, now)["plannedOutflow"]; due != 2e6 {
		t.Fatal("unknown interest treated as principal", due)
	}
}

func TestPurchaseAfterStatementAndGoals(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 20e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 10e6}
	d.SavingsGoals = []finance.SavingsGoal{{Target: 2e6, DueDate: "2026-12-31"}}
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 4e6}}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Balance: 7e6, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-25", StatementBalance: 7e6, MinimumDue: 5e5, Method: "minimum"}}}}
	for _, tc := range []struct{ cash, limit, full, daily float64 }{{10e6, 4e6, 1e6, 100000}, {8e6, 4e6, 0, 0}, {10e6, 2e5, 2e5, 100000}} {
		d.CashOpening.Amount = tc.cash
		d.Budgets[0].Limit = tc.limit
		if c := dailyReply(d, now).report; c == nil || *c.Amount != tc.daily {
			t.Fatal(tc, c)
		}
		r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, budgetKey("Cafe")).(map[string]any)
		a := r["purchaseAdvice"].(map[string]any)
		args := map[string]any{"category": "Cafe", "purchasePrice": 1e6}
		if _, ok := budgetFocus(args); !ok {
			t.Fatal(args)
		}
		priceComparison(r, args, d.Preferences)
		if a["overallDailyAfterPurchaseIfStatementsPaid"] != 0.0 {
			t.Fatal(a)
		}
		priceOnly := map[string]any{"purchasePrice": 5e5}
		key, ok := budgetFocus(priceOnly)
		if !ok || key != "" {
			t.Fatal(priceOnly)
		}
		overall := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, key).(map[string]any)
		priceComparison(overall, priceOnly, d.Preferences)
		advice := overall["purchaseAdvice"].(map[string]any)
		if advice["categoryUnchecked"] != true || advice["overallDailyAfterPurchaseIfStatementsPaid"] != max(0.0, tc.cash-9.5e6)/10 {
			t.Fatal(tc, advice)
		}
		if a["roomAfterPurchase"] != tc.limit-1e6 || a["roomAfterPurchaseIfStatementsPaid"] != tc.full-1e6 {
			t.Fatal(tc, a)
		}
		card := reportCard("analyze_spending_behavior", r, d)
		if card.Type != "spendable" || *card.Amount != 1e6 || len(card.Rows) != 3 ||
			card.Rows[0].Amount != tc.full || card.Rows[1].Amount != 1e6-tc.full ||
			card.Rows[2].Amount != 0 || !strings.Contains(card.Detail, "trả đủ sao kê") {
			t.Fatal(tc, card)
		}
		if *a["oneTimeFlexibleCap"].(*float64) != tc.limit || *a["capIfStatementsPaid"].(*float64) != tc.full || *r["dailyLimitAfterStatementsAndGoals"].(*float64) != tc.daily {
			t.Fatal(tc, a)
		}
	}
}

func TestDailyCashShortageVsPlan(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 3e6
	d.Preferences.Reserve = 1e6
	d.SavingsGoals = []finance.SavingsGoal{{Target: 3e6, DueDate: "2026-12-31"}}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 500000}
	if text := dailyReply(d, now).Message; !strings.Contains(text, "Tổng tiền còn thiếu: 3.500.000") {
		t.Fatal(text)
	}
	d.CashOpening.Amount = 10e6
	if text := dailyReply(d, now).Message; !strings.Contains(text, "Vượt ngân sách còn lại: 1.000.000") || strings.Contains(text, "Tổng tiền còn thiếu") {
		t.Fatal(text)
	}
}

func TestBudgetPaceReply(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, spendZone)
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 1e6}}
	for _, date := range []string{"2026-12-01", "2026-12-02", "2026-12-03"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Category: "Ăn sáng", Amount: 3e5, Type: "expense", Date: date})
	}
	r := budgetPaceReply(d, "ăn uống", now)
	if !strings.Contains(r.Message, paceCashPrompt) || r.report.Rows[1].Amount != 9090 || r.report.Rows[2].Amount != 328571 {
		t.Fatal(r.Message)
	}
	d.CashOpening = &finance.CashOpening{Date: "2026-12-21", Amount: 555000}
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Reserve = 5e5
	r = budgetPaceReply(d, "ăn uống", now)
	if r.report.Rows[3].Amount != 5000 {
		t.Fatal(r.Message)
	}
}

func TestRefundHistoryByPurchaseDate(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 12e6
	d.Transactions = []finance.Transaction{
		{ID: "a", Type: "expense", Category: "Cafe", Amount: 500000, Date: "2026-11-01"},
		{ID: "b", Type: "expense", Category: "Cafe", Amount: 100000, Date: "2026-11-02"},
		{ID: "c", Type: "expense", Category: "Cafe", Amount: 60000, Date: "2026-12-03"},
		{RefundOf: "a", Type: "income", Category: "Cafe", Amount: 500000, Date: "2026-12-04"},
		{RefundOf: "b", Type: "income", Category: "Cafe", Amount: 20000, Date: "2026-12-05"},
		{RefundOf: "c", Type: "income", Category: "Cafe", Amount: 60000, Date: "2026-12-21"},
	}
	p := spendingPatterns(d, now)
	if len(p) != 1 || p[0] != (spendingPattern{"Cafe", 2, 70000, 60000, 80000}) {
		t.Fatal(p)
	}
	r := spendingBehaviorMCP(d, now, 0).(map[string]any)
	raw, _ := json.Marshal(r["categorySuggestions"])
	if r["expenseTransactions"] != 1 || r["flexibleOrUnclassifiedSpent"] != -460000.0 || r["estimatedFlexibleRemaining"] != 11940000.0 || !strings.Contains(string(raw), `"suggestedMonthlyLimit":80000`) {
		t.Fatal(r)
	}
}

func TestCoachAliasesStayWithinBranch(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Transactions = []finance.Transaction{
		{Type: "expense", Category: "Cafe", Amount: 30000, Date: "2026-11-19"},
		{Type: "expense", Category: "Cà phê", Amount: 50000, Date: "2026-11-20"},
		{Type: "expense", Category: "Ăn uống > Cafe", Amount: 40000, Date: "2026-12-01"},
		{Type: "expense", Category: "Công tác > Cafe", Amount: 90000, Date: "2026-11-01"},
	}
	p := spendingPatterns(d, now)
	if len(p) != 1 || p[0] != (spendingPattern{"Ăn uống > Cafe", 3, 40000, 40000, 80000}) {
		t.Fatal(p)
	}
	r := spendingBehaviorMCP(d, now, 0).(map[string]any)
	raw, _ := json.Marshal(r["categorySuggestions"])
	var rows []struct {
		Category                              string
		SuggestedMonthlyLimit, SpentThisMonth float64
	}
	if json.Unmarshal(raw, &rows) != nil || len(rows) != 2 || rows[0].Category != "Công tác > Cafe" || rows[1].SuggestedMonthlyLimit != 80000 || rows[1].SpentThisMonth != 40000 {
		t.Fatal(string(raw))
	}
}

func TestCoachFallbackAfterFullRefund(t *testing.T) {
	now := time.Date(2026, 12, 20, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Transactions = []finance.Transaction{
		{ID: "rent", Type: "expense", Category: "Nhà", Need: "essential", Amount: 3e6, Date: "2026-10-01"},
		{ID: "old", Type: "expense", Category: "Cafe", Amount: 100000, Date: "2026-11-01"},
		{RefundOf: "old", Type: "income", Category: "Cafe", Amount: 100000, Date: "2026-12-01"},
		{ID: "new", Type: "expense", Category: "Cafe", Amount: 65000, Date: "2026-12-02"},
		{RefundOf: "new", Type: "income", Category: "Cafe", Amount: 10000, Date: "2026-12-03"},
	}
	r := spendingBehaviorMCP(d, now, 0).(map[string]any)
	raw, _ := json.Marshal(r["categorySuggestions"])
	if r["suggestionSource"] != "currentMonthToDate" || r["completeMonthsWithHistory"] != 2 || string(raw) != `[{"category":"Cafe","historicalMonthlyAverage":0,"spentThisMonth":-45000,"suggestedMonthlyLimit":50000}]` {
		t.Fatal(r)
	}
}

func TestCutOnlyRepeatFlexible(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{Type: "expense", Category: "Cafe", Amount: 40000, Need: "flexible", Date: "2026-12-21"},
		{Type: "expense", Category: "Cafe", Amount: 90000, Need: "essential", Date: "2026-12-21"},
		{Type: "expense", Category: "Cafe", Amount: 90000, Date: "2026-12-21"},
		{Type: "expense", Category: "Cafe", Amount: 90000, Need: "flexible", Date: "2026-11-21"},
	}
	if cutReply(d, now).report != nil {
		t.Fatal("included essential, untagged or old purchase")
	}
	d.Transactions[3].Date = "2026-11-22"
	if c := cutReply(d, now).report; c == nil || len(c.Rows) != 1 || c.Rows[0].Amount != 130000 {
		t.Fatal(c)
	}
}

func TestPlanAnswersOnlyWhileClarifying(t *testing.T) {
	m := []aiMessage{{"user", "Lương thất thường, lập ngân sách thế nào?"}, {"assistant", "Tháng 11/2026 chưa có khoản thu trong sổ. Bạn không có thu nhập tháng đó hay còn khoản chưa ghi?"}, {"user", "Tháng đó không có thu nhập"}, {"assistant", essentialPrompt}, {"user", "3 triệu"}}
	if a := irregularAnswers(m); len(a) != 2 || a["essentials"] != 3e6 || a["11/2026"] != 0 {
		t.Fatal(a)
	}
	for _, text := range []string{"3 triệu?", "ghi chi 3 triệu", "không", "thu 5 triệu"} {
		m[4].Content = text
		if len(irregularAnswers(m)) != 0 {
			t.Fatal(text)
		}
	}
}

func TestTrialBudgetCorrections(t *testing.T) {
	m := []aiMessage{{"user", "lập ngân sách"}, {"assistant", trialTitle + ": 8 triệu"}, {"user", "Nếu tiết kiệm thêm 20% thì sao?"}, {"assistant", trialTitle + ": 8 triệu"}, {"user", "Nhầm, chi thiết yếu là 4 triệu"}}
	if a := irregularAnswers(m); a["essentials"] != 4e6 || a["extraPercent"] != 20 {
		t.Fatal(a)
	}
	for _, q := range []string{"ghi tiết kiệm thêm 20%", "ghi tiết kiệm thêm 1 triệu", "nếu tiết kiệm thêm 1 triệu và chuyển 5 triệu", "tiết kiệm thêm 120%", "4 triệu", "chi 50k", "chi thiết yếu 3 triệu và học phí 1 triệu"} {
		m[4].Content = q
		if len(irregularAnswers(m)) != 0 {
			t.Fatal(q)
		}
	}
	m[3].Content = "Thu nhập tháng này"
	m[4].Content = "Nếu để dành thêm 20% thì sao?"
	if len(irregularAnswers(m)) != 0 {
		t.Fatal("unrelated conversation")
	}
}

func TestJobLossCashOverride(t *testing.T) {
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 12e6}
	d.Preferences.Essentials = 3e6
	d.Transactions = []finance.Transaction{{Type: "income", Date: "2026-12-22", Amount: 1e6}}
	for _, cash := range []float64{0, 8e6} {
		trial, ok := stressArgs(finance.Empty(), time.Now(), map[string]any{"jobLoss": true, "trialCash": cash})
		r := stressProjection(d, time.Date(2026, 12, 22, 12, 0, 0, 0, spendZone), trial, false)
		if !ok || r.report == nil || *r.report.Amount != cash-3e6 || d.CashOpening.Amount != 12e6 {
			t.Fatal(r.Message)
		}
	}
	for _, args := range []map[string]any{{"jobLoss": false}, {"trialCash": 0.0}, {"jobLoss": true, "trialCash": -1.0}, {"jobLoss": true, "salaryDelayDays": 3.0}} {
		if _, ok := stressArgs(finance.Empty(), time.Now(), args); ok {
			t.Fatal(args)
		}
	}
}

func TestStressWithLivingCovered(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 6e6}
	d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "planned", Amount: 9e6, DueDate: "2027-01-01"}}
	trial, ok := stressArgs(finance.Empty(), time.Now(), map[string]any{"jobLossEssentials": 2e6, "futureEssentials": 0.0, "monthlySupport": 1e6})
	if !ok {
		t.Fatal(trial)
	}
	r := stressProjection(d, now, trial, false)
	if r.report == nil || *r.report.Amount != 4e6 || !strings.Contains(r.Message, "Thiếu lần đầu 01/2027: 4.000.000") {
		t.Fatal(r.Message)
	}
	if _, ok := stressArgs(finance.Empty(), time.Now(), map[string]any{"jobLossEssentials": 0.0, "purchasePrice": 1000.0}); ok {
		t.Fatal("mixed scenarios")
	}
}

func TestStressTrial(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2028, 1, 31, 23, 59, 0, 0, spendZone)
	d.CashOpening = &finance.CashOpening{Date: "2028-01-31", Amount: 32e6}
	if stressProjection(d, now, stressTrial{}, false).Message != stressEssentials {
		t.Fatal("missing essentials")
	}
	living := 8e6
	reply := stressProjection(d, now, stressTrial{current: &living}, false)
	if !strings.Contains(reply.Message, "đủ thêm 3 tháng") || !strings.Contains(reply.Message, "Thiếu lần đầu 05/2028: 8.000.000") || !strings.Contains(reply.Message, "02/2028") || *reply.report.Amount != 24e6 || d.Preferences.Essentials != 0 {
		t.Fatal(reply.Message)
	}
}

func TestMonthlySupportMustArriveBeforeBills(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, spendZone)
	for _, tc := range []struct {
		cash, bill, want float64
		month            int
	}{
		{1e6, 10e6, 11e6, 1},
		{1e6, 10e6, 6500000, 2},
		{1e6, 10e6, 5000000, 3},
		{-1e6, 0, 2e6, 1},
		{5999999, 0, 1, 1},
		{6e6, 0, 0, 1},
	} {
		d := finance.Empty()
		if tc.bill > 0 {
			d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "planned", Amount: tc.bill, DueDate: first.AddDate(0, tc.month, 0).Format(time.DateOnly)}}
		}
		r := incomeStress(d, first, "2026-12-21", tc.cash, 2e6, stressTrial{})
		if r["minimumMonthlyTopUp"] != tc.want {
			t.Fatal(tc, r)
		}
	}
}

func TestNoIncomeCalendarMatrix(t *testing.T) {
	count := 0
	for _, today := range []string{"2027-12-31", "2028-01-31", "2028-02-29", "2028-04-30"} {
		now, err := time.ParseInLocation(time.DateOnly, today, spendZone)
		if err != nil {
			t.Fatal(err)
		}
		first := now.AddDate(0, 0, 1-now.Day())
		for _, cash := range []int64{0, 2e6, 7e6, 12000001, 23999999, 100e6} {
			for _, living := range []int64{1e6, 3000001, 8e6} {
				for pattern := 0; pattern < 64; pattern++ {
					count++
					d := finance.Empty()
					d.CashOpening = &finance.CashOpening{Date: today, Amount: float64(cash)}
					d.Preferences.Essentials = float64(living)
					d.Preferences.Reserve = 5e6
					d.SavingsGoals = []finance.SavingsGoal{{Name: "Học phí", Target: 4e6, Saved: 1e6}}
					d.CashPlans = []finance.CashPlan{
						{Direction: "in", Status: "planned", Amount: 100e6, DueDate: today},
						{Direction: "out", Status: "cancelled", Amount: 100e6, DueDate: today},
					}
					var costs [3]int64
					for i := range costs {
						bill := [4]int64{0, 1, 2e6, 17000003}[(pattern>>(2*i))&3]
						costs[i] = living + bill
						if bill > 0 {
							due := first.AddDate(0, i+1, 0)
							if bill%2 == 1 {
								due = due.AddDate(0, 1, -1)
							}
							d.CashPlans = append(d.CashPlans, finance.CashPlan{Direction: "out", Status: "planned", Amount: float64(bill), DueDate: due.Format(time.DateOnly)})
						}
					}
					plan := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)["noIncomeScenario"].(map[string]any)
					net := cash - 1e6 - living
					survives := func(monthly int64) bool {
						left := max(0, net)
						for _, cost := range costs {
							left += monthly - cost
							if left < 0 {
								return false
							}
						}
						return true
					}

					monthly := int64(plan["minimumMonthlyTopUp"].(float64))
					gap := max(0, costs[0]+costs[1]+costs[2]-net)
					if plan["monthEndNetIncludingReserve"] != float64(net) || plan["gapForThreeMoreMonths"] != float64(gap) || monthly < 0 || !survives(monthly) || monthly > 0 && survives(monthly-1) {
						t.Fatalf("%s cash=%d living=%d costs=%v plan=%v", today, cash, living, costs, plan)
					}
				}
			}
		}
	}
	t.Logf("%d cash flow scenarios", count)
}

func TestStressMinimumCardPayment(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.Essentials = 4e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 10e6}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Balance: 7e6, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-25", StatementBalance: 7e6, MinimumDue: 5e5, Method: "minimum"}}}}
	reply := stressProjection(d, now, stressTrial{}, false)
	if reply.report == nil || *reply.report.Amount != 5.5e6 || !strings.HasSuffix(reply.Message, "Theo sao kê tháng 01/2027, mức trả tối thiểu của thẻ là bao nhiêu?") || strings.Count(reply.Message, "?") != 1 || !strings.Contains(reply.Message, "phát sinh lãi") || !strings.Contains(reply.Message, "Chưa đủ dữ liệu") {
		t.Fatal(reply.Message)
	}
	for _, row := range reply.report.Rows {
		if row.Label == "Cuối tháng nếu trả hết sao kê" && row.Amount == -1e6 {
			return
		}
	}
	t.Fatal(reply.Message)
}

func TestStressTrialCardHistory(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 10e6}
	d.Debts = []finance.Debt{{ID: "card", Name: "Visa", Kind: "card", Balance: 7e6, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-25", StatementBalance: 7e6, MinimumDue: 5e5, Method: "minimum"}}}}
	history := []aiMessage{{Role: "user", Content: "Nếu mất việc, mình trụ được bao lâu?"}}
	reply := stressProjection(d, now, stressTrial{}, false)
	for i, answer := range []string{"4 triệu", "500k", "400k", "300k", "Mỗi tháng cần bù bao nhiêu?"} {
		history = append(history, aiMessage{Role: "assistant", Content: reply.Message}, aiMessage{Role: "user", Content: answer})
		trial, ok := stressAnswers(history)
		if !ok || trial.current == nil || *trial.current != 4e6 || len(trial.minimums) != min(i, 3) {
			t.Fatal(answer, trial, reply.Message)
		}
		reply = stressProjection(d, now, trial, i == 4)
	}
	if reply.report == nil || *reply.report.Amount != 2566667 || d.Preferences.Essentials != 0 || d.Debts[0].ID != "card" || len(d.Debts[0].CardStatements) != 1 {
		t.Fatal(reply.Message, d)
	}
	history[len(history)-1].Content = "500k?"
	if _, ok := stressAnswers(history); ok {
		t.Fatal("question applied as a minimum")
	}
}

func TestFutureLivingPreservesCurrentDeficit(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2028, 1, 31, 23, 0, 0, 0, spendZone)
	d.CashOpening = &finance.CashOpening{Date: "2028-01-31", Amount: 7e6}
	d.Preferences.Essentials = 8e6
	reply := stressProjection(d, now, stressTrial{}, false)
	history := []aiMessage{{Role: "user", Content: "Nếu mất việc, mình trụ được bao lâu?"}}
	for _, answer := range []string{"Nếu từ tháng sau giảm còn 6 triệu thì sao?", "Giảm chi còn 5 triệu từ tháng sau", "Mỗi tháng cần bù bao nhiêu?"} {
		history = append(history, aiMessage{Role: "assistant", Content: reply.Message}, aiMessage{Role: "user", Content: answer})
		trial, ok := stressAnswers(history)
		if !ok {
			t.Fatal(answer)
		}
		adjustment := stressAdjustment.MatchString(normalizedQuestion(answer))
		reply = stressProjection(d, now, trial, adjustment)
		if !adjustment && *reply.report.Amount != -1e6 {
			t.Fatal(reply.Message)
		}
	}
	if *reply.report.Amount != 5e6 || !strings.Contains(reply.Message, "Cần bù riêng tháng này: 1.000.000") || d.Preferences.Essentials != 8e6 {
		t.Fatal(reply.Message)
	}
}

func TestCashTrialDoesNotSetBook(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{Date: "2026-12-22", Type: "expense", Amount: 5e4}}
	h := []aiMessage{{"user", "Nếu mất việc, mình trụ được bao lâu?"}}
	for _, answer := range []string{"20 triệu", "5 triệu"} {
		trial, _ := stressAnswers(h)
		q := stressProjection(d, now, trial, false)
		h = append(h, aiMessage{"assistant", q.Message}, aiMessage{"user", answer})
	}
	trial, ok := stressAnswers(h)
	r := stressProjection(d, now, trial, false)
	if !ok || d.CashOpening != nil || r.report == nil || *r.report.Amount != 15e6 {
		t.Fatal(h, r)
	}
	if _, save, _ := contextualCash(h[:3]); save {
		t.Fatal("trial saved")
	}
}

func TestZeroDailyAnswers(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	h := []aiMessage{{"user", "Hôm nay mình nên chi bao nhiêu?"}, {"assistant", dailyIncomePrompt}, {"user", "0 đồng"}, {"assistant", dailyLivingPrompt}, {"user", "0"}}
	income, living, _ := dailyAnswers(h)
	if income == nil || *income != 0 || living == nil || *living != 0 {
		t.Fatal(income, living)
	}
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 5e6}
	d.Preferences.Reserve = 1e6
	d.SavingsGoals = []finance.SavingsGoal{{Target: 2e6, DueDate: "2026-12-31"}}
	d.Budgets = []finance.Budget{{Category: "Cafe", Limit: 1e6}}
	if c := dailyEstimate(d, now, true, true).report; c == nil || *c.Amount != 200000 || strings.Contains(c.Detail, dailyLivingPrompt) {
		t.Fatal(c)
	}
	if c := paceEstimate(d, budgetKey("Cafe"), now, true, true).report; c == nil || c.Rows[len(c.Rows)-1].Amount != 100000 || strings.Contains(c.Detail, dailyLivingPrompt) {
		t.Fatal(c)
	}
}

func TestDailyTrialAnswers(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 5e6}
	d.Preferences.Reserve = 5e5
	history := []aiMessage{{Role: "user", Content: "Hôm nay mình nên chi bao nhiêu?"}}
	for _, text := range []string{"12 triệu", "4 triệu"} {
		reply := dailyReply(d, now)
		history = append(history, aiMessage{Role: "assistant", Content: reply.Message}, aiMessage{Role: "user", Content: text})
		income, living, _ := dailyAnswers(history)
		if income != nil {
			d.Preferences.MonthlyIncome = *income
		}
		if living != nil {
			d.Preferences.Essentials = *living
		}
	}
	if d.Preferences.MonthlyIncome != 12e6 || d.Preferences.Essentials != 4e6 {
		t.Fatal(history)
	}
	if reply := dailyReply(d, now); reply.report == nil || *reply.report.Amount != 50000 {
		t.Fatal(reply.Message)
	}
	for _, text := range []string{"4 triệu?", "Ghi chi 4 triệu", "-4000000"} {
		history[len(history)-1].Content = text
		if a, b, cash := dailyAnswers(history); a != nil || b != nil || cash != nil {
			t.Fatal(text, a, b)
		}
	}
}

func TestCrossMonthPurchase(t *testing.T) {
	for year := 2026; year <= 2028; year++ {
		for month := time.January; month <= time.December; month++ {
			next := time.Date(year, month+1, 1, 9, 0, 0, 0, spendZone)
			for days := 1; days <= 8; days++ {
				now := next.AddDate(0, 0, -days)
				today := now.Format(time.DateOnly)
				d := finance.Empty()
				d.CashOpening = &finance.CashOpening{Date: today, Amount: 10e6}
				d.Preferences.MonthlyIncome = 25e6
				d.Preferences.Essentials = 1e6
				d.Preferences.Reserve = 1e6
				d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 5e6}}
				d.SavingsGoals = []finance.SavingsGoal{{Target: 1e6, DueDate: today}}
				d.CashPlans = []finance.CashPlan{
					{Title: "Hôm nay", Direction: "out", Status: "planned", Amount: 1e6, DueDate: today},
					{Title: "Nhà", Direction: "out", Status: "planned", Amount: 4e6, DueDate: next.Format(time.DateOnly)},
					{Title: "Lương", Direction: "in", Status: "planned", Amount: 25e6, DueDate: next.Format(time.DateOnly)},
					{Title: "Sau tuần", Direction: "out", Status: "planned", Amount: 5e6, DueDate: next.AddDate(0, 0, 7).Format(time.DateOnly)},
				}
				want := 6e6
				if days <= 7 {
					want -= 4e6
				}
				r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, budgetKey("Cafe")).(map[string]any)
				room := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)["cashRoom"].(cashRoom)
				reply := roomReply(d, now, "mình còn chi được bao nhiêu")
				if *room.Spendable != want+1e6 || *reply.report.Amount != *room.Spendable || *room.Forecast != 9e6 || *roomReply(d, now, "cuối tháng").report.Amount != 9e6 {
					t.Fatal(today, room, reply.Message)
				}
				a := r["purchaseAdvice"].(map[string]any)
				c := dailyReply(d, now).report
				if *a["oneTimeFlexibleCap"].(*float64) != min(want, 5e6) || c == nil || *c.Amount != float64(int(want)/days) {
					t.Fatal(today, want, a, c)
				}
			}
		}
	}
}

func TestEarlyCardUnknown(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-31", Amount: 10e6}
	d.Preferences.MonthlyIncome = 15e6
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 2e6}}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Balance: 3e6, DueDay: 2, CardStatements: []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-02", StatementBalance: 1e6, MinimumDue: 1e5, Method: "minimum"}}}}
	for _, msg := range []string{roomReply(d, now, "mình còn chi được bao nhiêu").Message, dailyReply(d, now).Message, budgetPaceReply(d, budgetKey("Ăn uống"), now).Message} {
		if !strings.Contains(msg, "kiểm tra sao kê đầu tháng") {
			t.Fatal(msg)
		}
	}
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, budgetKey("Cafe")).(map[string]any)
	room := r["cashRoom"].(cashRoom)
	if room.StatementExtra != 900000 || room.StatementRoom != nil || room.Forecast == nil || room.Spendable != nil {
		t.Fatal(room)
	}
	if r["purchaseAdvice"].(map[string]any)["oneTimeFlexibleCap"].(*float64) != nil {
		t.Fatal("unverified cap")
	}
	d.Debts[0].DueDay = 8
	if _, _, q := earlyNextMonth(d, now, "2027-01-07"); q != "" {
		t.Fatal(q)
	}
}

// Same financial grid as scripts/cu-books.mjs. Compare the actual advice and
// MCP output with the minimum opening balance required at each deadline.
func TestIncomeReplayGrid(t *testing.T) {
	now := time.Date(2027, 12, 31, 12, 0, 0, 0, spendZone)
	first := now.AddDate(0, 0, 1-now.Day())
	incomes := []float64{1e6, 3e6, 5e6, 8e6, 12e6, 20e6}
	for idx := 0; idx < 13824; idx++ {
		k := (idx*7919 + 101) % 13824
		pick := func(values []float64) float64 {
			v := values[k%len(values)]
			k /= len(values)
			return v
		}
		a, b, c := pick(incomes), pick(incomes), pick(incomes)
		living := pick([]float64{2e6, 4e6, 6e6, 9e6})
		bill := pick([]float64{500001, 2e6, 7e6, 15e6})
		due := k - 1
		d := finance.Empty()
		d.Preferences.Essentials = living
		for i, n := range []float64{a, b, c} {
			d.Transactions = append(d.Transactions, finance.Transaction{Type: "income", Amount: n, Date: first.AddDate(0, i-3, 0).Format(time.DateOnly)})
		}
		d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "planned", Amount: bill, DueDate: first.AddDate(0, due, 0).Format(time.DateOnly)}}
		need1, need2, need3 := living-a, 2*living-a-b, 3*living+bill-a-b-c
		if due <= 0 {
			need1 += bill
		}
		if due <= 1 {
			need2 += bill
		}
		want := incomeReplay{Opening: max(0, need1, need2, need3), EndNet: -need3, Closing: [3]float64{-need1, -need2, -need3}, TopUp: math.Ceil(max(0, need1, need2/2, need3/3))}
		if want.Opening > 0 {
			for i, need := range []float64{need1, need2, need3} {
				if need == want.Opening {
					want.Peak = i + 1
					break
				}
			}
		}
		r := spendingBehaviorMCP(d, now, 0).(map[string]any)
		got := r["incomeReplay"].(*incomeReplay)
		if got == nil || *got != want {
			t.Fatalf("case %d: got %+v want %+v", idx, got, want)
		}
		card := irregularReply(d, now, nil).report
		var opening float64
		for _, row := range card.Rows {
			if row.Label == "Cần có từ đầu kỳ" {
				opening = row.Amount
			}
		}
		if opening != want.Opening || *card.Amount != min(a, b, c) {
			t.Fatalf("case %d: %+v", idx, card)
		}
	}
}

func TestReplayScheduledAmounts(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2027, 12, 31, 23, 0, 0, 0, spendZone)
	d.SavingsGoals = []finance.SavingsGoal{{Target: 61001, DueDate: "2028-02-29"}}
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", Status: "planned", Amount: 100, DueDate: "2027-11-25"},
		{Direction: "out", Status: "planned", Amount: 200, DueDate: "2028-01-01"},
		{Direction: "out", Status: "planned", Amount: 300, DueDate: "2028-02-29"},
		{Direction: "out", Status: "planned", Amount: 400, DueDate: "2028-03-01"},
	}
	r := spendingBehaviorMCP(d, now, 0).(map[string]any)
	if r["billsAndGoalsByMonth"] != ([3]float64{1101, 31200, 29300}) || r["unpaidCashPlansThroughMonthEnd"] != 100.0 {
		t.Fatal(r)
	}
}

func TestReplayIncomeTiming(t *testing.T) {
	first := time.Date(2027, 1, 1, 0, 0, 0, 0, spendZone)
	months := map[string]float64{"2026-10": 0, "2026-11": 2e6, "2026-12": 18e6}
	if r := replayIncome(months, first, 4e6, [3]float64{1e6}, 10); r != (incomeReplay{Opening: 7.2e6, EndNet: 5e6, Peak: 2, Closing: [3]float64{-5e6, -7.2e6, 5e6}, TopUp: 5e6}) {
		t.Fatal(r)
	}
	months["2026-10"], months["2026-12"] = 18e6, 0
	if r := replayIncome(months, first, 4e6, [3]float64{1e6}, 10); r != (incomeReplay{EndNet: 5e6, Closing: [3]float64{11.2e6, 9e6, 5e6}}) {
		t.Fatal(r)
	}
}

func TestTrialSavingShortfall(t *testing.T) {
	d := finance.Empty()
	d.Preferences.Essentials = 3e6
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	m := []aiMessage{{"user", "lập ngân sách"}, {"assistant", trialTitle + ": 2 triệu"}, {"user", "Tiết kiệm thêm 50%"}, {"assistant", trialTitle + ": 2 triệu"}, {"user", "Nếu để dành thêm 500k mỗi tháng thì sao?"}}
	a := irregularAnswers(m)
	if len(a) != 1 || a["extraAmount"] != 500000 {
		t.Fatal(a)
	}
	for _, month := range []string{"09/2026", "10/2026", "11/2026"} {
		a[month] = 2e6
	}
	msg := irregularReply(d, now, a).Message
	if !strings.Contains(msg, "Thiếu theo kế hoạch: 1.500.000") || !strings.Contains(msg, "vẫn thiếu 1.000.000") {
		t.Fatal(msg)
	}
}

func TestNestedBudgetOverlap(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Budgets = []finance.Budget{
		{Category: "Học tập", Limit: 3e6},
		{Category: "Học tập > Ngoại ngữ", Limit: 2e6},
		{Category: "Học tập > Ngoại ngữ > Tiếng Anh", Limit: 1.5e6},
		{Category: "Học tập > Ngoại ngữ > Tiếng Trung", Limit: 1e6},
		{Category: "Học tập > Tin học > Excel", Limit: 2e6},
	}
	total, rows := monthlyBudgetPlan(d, nil)
	if total == nil || *total != 3e6 || len(rows) != 2 || rows[0].Excess != 1e6 || rows[1].Excess != 5e5 || !strings.Contains(budgetPlanWarning(d), "vượt mức chung 1.000.000") {
		t.Fatal(total, rows)
	}
}

func TestSharedBudgetSplit(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{
		{Category: "A", Limit: 3000}, {Category: "A > B", Limit: 2000}, {Category: "A > C", Limit: 2000},
		{Category: "A > B > D", Limit: 1500}, {Category: "A > B > E", Limit: 1500},
	}
	for _, tc := range []struct{ a, b, c, first, second, leaf int64 }{
		{0, 0, 0, 1500, 1500, 750},
		{1500, 1000, 0, 500, 1000, 250},
		{2500, 2500, 0, 0, 500, 0},
		{3001, 0, 0, 0, 0, 0},
		{1001, 0, 0, 999, 999, 499},
	} {
		_, rows := monthlyBudgetPlan(d, map[string]int64{"a": tc.a, "a > b": tc.b, "a > c": tc.c})
		if len(rows) != 2 || rows[0].Split[0].Amount != float64(tc.first) || rows[0].Split[1].Amount != float64(tc.second) || rows[1].Split[0].Amount != float64(tc.leaf) {
			t.Fatal(tc, rows)
		}
	}
}

func TestExtendedRunway(t *testing.T) {
	first := time.Date(2027, 12, 1, 0, 0, 0, 0, spendZone)
	for i := 4; i <= 13; i++ {
		d := finance.Empty()
		d.CashPlans = []finance.CashPlan{
			{Title: "Học phí", Direction: "out", Status: "planned", DueDate: first.AddDate(0, i, 0).Format(time.DateOnly), Amount: 15e6},
			{Title: "Lương", Direction: "in", Status: "planned", DueDate: first.AddDate(0, 4, 0).Format(time.DateOnly), Amount: 100e6},
		}
		r := incomeStress(d, first, "2027-12-31", 12e6, 1e6, stressTrial{})
		run := r["runway"].(map[string]any)
		if r["gapForThreeMoreMonths"] != float64(0) || r["minimumMonthlyTopUp"] != float64(0) || run["coveredMonths"] != float64(i-1) {
			t.Fatal(i, r)
		}
		if i == 13 {
			if run["firstShortMonth"] != nil {
				t.Fatal(run)
			}
			continue
		}
		gap := float64(3e6 + i*1e6)
		if run["firstShortfall"] != gap || run["topUpThroughShortMonth"] != float64((int(gap)+i-1)/i) {
			t.Fatal(i, r)
		}
	}
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Name: "Visa", Balance: 3e6, CreatedAt: "2028-04-01"}}
	run := incomeStress(d, first, "2027-12-31", 12e6, 1e6, stressTrial{})["runway"].(map[string]any)
	if run["incompleteFrom"] != "2028-04" || run["firstShortMonth"] != nil || run["coveredMonths"] != float64(3) {
		t.Fatal(run)
	}
}

func TestTrialSupportTiming(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "planned", Amount: 9e6, DueDate: "2027-01-02"}}
	support := 5e6
	r := incomeStress(d, first, "2026-12-31", 1e6, 1e6, stressTrial{support: &support})
	// 1 + 5 - 10 = -4, then 0, then +4. Recovery cannot pay the January bill on time.
	if r["firstShortMonth"] != "2027-01" || r["fullMonthsAfterThisMonth"] != 0.0 || r["gapForThreeMoreMonths"] != 4e6 || r["minimumMonthlyTopUp"] != 4e6 {
		t.Fatal(r)
	}
	d.CashPlans = nil
	r = incomeStress(d, first, "2026-12-31", -2e6, 1e6, stressTrial{support: &support})
	if r["gapForThreeMoreMonths"] != 2e6 || r["minimumMonthlyTopUp"] != 0.0 {
		t.Fatal(r)
	}
	for _, amount := range []any{-1.0, 1.5, "5 triệu", nil} {
		if _, ok := stressArgs(finance.Empty(), time.Now(), map[string]any{"monthlySupport": amount}); ok {
			t.Fatal(amount)
		}
	}
	history := []aiMessage{{"user", "mất việc"}, {"assistant", stressTitle + ": 1 triệu"}, {"user", "Nếu kiếm thêm 3 triệu mỗi tháng thì sao?"}, {"assistant", stressTitle + ": 1 triệu"}, {"user", "Nếu giảm còn 4 triệu thì sao?"}}
	trial, ok := stressAnswers(history)
	if !ok || trial.future == nil || *trial.future != 4e6 || trial.support == nil || *trial.support != 3e6 {
		t.Fatal(trial)
	}
	history[4].Content = "Ghi thu 3 triệu mỗi tháng"
	if _, ok := stressAnswers(history); ok {
		t.Fatal("write treated as trial")
	}
}

func TestReplayPhuongAcrossYear(t *testing.T) {
	now := time.Date(2027, 12, 31, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.Essentials = 4e6
	d.PhuongGroups = []finance.PhuongGroup{{ID: "g", Status: "active", Role: "member", Cycle: "monthly", StartDate: "2027-11-10", Rounds: 2, Contribution: 3e6}}
	for _, date := range []string{"2027-09-01", "2027-10-01", "2027-11-01"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "income", Amount: 5e6, Date: date})
	}
	r := spendingBehaviorMCP(d, now, 0).(map[string]any)
	if r["phuongByMonth"] != ([3]float64{3e6, 0, 0}) || *r["incomeReplay"].(*incomeReplay) != (incomeReplay{Opening: 2e6, Peak: 1, Closing: [3]float64{-2e6, -1e6, 0}, TopUp: 2e6}) {
		t.Fatal(r)
	}
}

func TestReplayDebtPayments(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "d", Kind: "personal", DueDay: 31, Minimum: 2e6, Balance: 2.5e6, InterestFree: true, CreatedAt: "2026-12-01"}}
	d.Payments = []finance.Payment{{DebtID: "d", Date: "2026-12-10", Principal: 5e5}}
	if got, q := replayDebt(d, first, "2026-12-31", 2e6, nil); q != "" || got != ([3]float64{2e6, 1e6, 0}) {
		t.Fatal(got, q)
	}
	d.Debts[0].FixedPlan = &finance.FixedPlan{Months: 2, LastPayment: 1.3e6, FirstDueDate: "2026-12-31"}
	d.Debts[0].InterestFree = false
	if got, q := replayDebt(d, first, "2026-12-31", 2e6, nil); q != "" || got != ([3]float64{2e6, 1.3e6, 0}) {
		t.Fatal(got, q)
	}
	d.Debts = []finance.Debt{{ID: "c", Name: "Visa", Kind: "card", Balance: 7e6, CreatedAt: "2026-12-01"}}
	answers := map[string]float64{}
	for i, month := range []string{"01/2027", "02/2027"} {
		_, q := replayDebt(d, first, "2026-12-31", 5e5, answers)
		if !strings.Contains(q, month) {
			t.Fatal(q)
		}
		answers[q] = float64(i) * 1e6
	}
	if got, q := replayDebt(d, first, "2026-12-31", 5e5, answers); q != "" || got != ([3]float64{5e5, 0, 1e6}) {
		t.Fatal(got, q)
	}
}

func TestTrialIncomeCorrection(t *testing.T) {
	d := finance.Empty()
	d.Preferences.Essentials = 4e6
	now := time.Date(2027, 2, 1, 0, 0, 0, 0, spendZone)
	for _, date := range []string{"2026-11-01", "2026-12-01", "2027-01-01"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "income", Date: date, Amount: 8e6})
	}
	m := []aiMessage{{"user", "Lập ngân sách"}}
	for i, q := range []string{"Nhầm, tháng 11 mình thu 6 triệu", "Nếu để dành thêm 10% thì sao?", "Đính chính, tháng 11/2026 là 7 triệu", "Giả sử tháng 1 không có thu nhập"} {
		m = append(m, aiMessage{"assistant", irregularReply(d, now, irregularAnswers(m)).Message}, aiMessage{"user", q})
		r := irregularReply(d, now, irregularAnswers(m)).report
		if r.Amount == nil || *r.Amount != []float64{6e6, 6e6, 7e6, 0}[i] {
			t.Fatal(q, r)
		}
	}
	if a := irregularAnswers(m); a["extraPercent"] != 10 || a["11/2026"] != 7e6 {
		t.Fatal(a)
	}
	for _, q := range []string{"Nhầm, tháng 11/2025 là 3 triệu", "Ghi thu tháng 1 3 triệu", "Tháng 1 mình thu 3 triệu", "Nếu tháng 1 là 3 triệu và chi 2 triệu"} {
		m[len(m)-1].Content = q
		if len(irregularAnswers(m)) != 0 {
			t.Fatal(q)
		}
	}
}

func TestBillsBoundBothCashAndIncome(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, spendZone)
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Essentials = 3e6
	d.Preferences.Reserve = 1e6
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", Status: "planned", Amount: 3e6, DueDate: "2026-12-31"},
		{Direction: "out", Status: "planned", Amount: 1e6, DueDate: "2026-11-20"},
		{Direction: "out", Status: "completed", Amount: 2e6, DueDate: "2026-12-10"},
		{Direction: "in", Status: "planned", Amount: 20e6, DueDate: "2026-12-31"},
		{Direction: "out", Status: "planned", Amount: 7e6, DueDate: "2027-01-30"},
	}
	for cash, want := range map[float64]float64{20e6: 1e6, 10e6: 1e6, 9e6: 5e5, 7e6: 0} {
		d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: cash}
		r := spendingBehaviorMCP(d, now, 0).(map[string]any)
		if r["estimatedFlexibleRemaining"] != 2e6 || *r["dailyLimitWithinCashAndPlan"].(*float64) != want {
			t.Fatal(cash, r)
		}
	}
	d.Preferences.MonthlyIncome = 7e6
	if r := spendingBehaviorMCP(d, now, 0).(map[string]any); r["monthlyPlanShortfall"] != 1e6 {
		t.Fatal(r)
	}
	d.SavingsGoals = []finance.SavingsGoal{{Target: 2e6, Saved: 5e5, DueDate: "2026-12-31"}}
	budget := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
	if budget["unpaidCashPlansThroughMonthEnd"] != 4e6 || budget["minimumPaymentShortfall"] != 1e6 || budget["monthlyShortfallIncludingGoals"] != 2.5e6 || budget["discretionaryMonthlyBudget"] != 0.0 {
		t.Fatal(budget)
	}
	d.CashOpening.Amount = 2e6
	r := monthlyPlanReply(d, now, nil)
	for _, want := range []string{"Thiếu theo kế hoạch: 2.500.000 ₫", "giảm phần góp mục tiêu tháng này 1.500.000 ₫", "vẫn thiếu 1.000.000 ₫", "Thiếu theo lịch 31/12: 2.000.000 ₫"} {
		if !strings.Contains(r.Message, want) {
			t.Fatal(want, r.Message)
		}
	}
	d.Preferences.MonthlyIncome = 9e6
	d.CashOpening.Amount = 20e6
	r = monthlyPlanReply(d, now, nil)
	if !strings.Contains(r.Message, "giảm phần góp mục tiêu tháng này 500.000 ₫, kế hoạch tháng sẽ cân bằng") || strings.Contains(r.Message, "Thiếu theo lịch") {
		t.Fatal(r.Message)
	}
}

func TestPartialBillReplay(t *testing.T) {
	d := finance.Empty()
	d.Preferences.Essentials = 3e6
	d.Preferences.MonthlyIncome = 10e6
	d.Transactions = []finance.Transaction{
		{ID: "a", Date: "2026-09-01", Type: "income", Amount: 10e6},
		{ID: "b", Date: "2026-10-01", Type: "income", Amount: 10e6},
		{ID: "c", Date: "2026-11-01", Type: "income", Amount: 10e6},
		{ID: "rent", Date: "2026-12-02", Type: "expense", Amount: 1e6},
		{ID: "refund", Date: "2026-12-04", Type: "income", Amount: 2e5, RefundOf: "rent"},
	}
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", Status: "completed", Amount: 4e6, LinkedTransactionID: "rent"},
		{Direction: "out", Status: "planned", Amount: 3e6, DueDate: "2026-12-10"},
	}
	for _, need := range []string{"", "essential", "flexible"} {
		d.Transactions[3].Need = need
		for _, day := range []int{3, 4} {
			now := time.Date(2026, 12, day, 0, 0, 0, 0, spendZone)
			r := spendingBehaviorMCP(d, now, 0).(map[string]any)
			want := 3e6 + float64(day-3)*2e5
			budget := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
			if budget["discretionaryMonthlyBudget"] != want {
				t.Fatal(need, day, budget)
			}
			if *r["lowIncomeAfterBillsAndGoals"].(*float64) != want || r["estimatedFlexibleMonthlyLimit"] != want || r["estimatedFlexibleRemaining"] != want || r["incomeReplay"].(*incomeReplay).Closing[0] != want {
				t.Fatal(r)
			}
			d.Preferences.MonthlyIncome = 6e6
			short := spendingBehaviorMCP(d, now, 0).(map[string]any)
			if short["monthlyPlanShortfall"] != 4e6-want || short["flexibleOverspend"] != 0.0 {
				t.Fatal(need, day, short)
			}
			d.Preferences.MonthlyIncome = 10e6
		}
	}
}

func TestExplicitZeroLivingScenarios(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2027, 1, 10, 9, 0, 0, 0, spendZone)
	d.CashOpening = &finance.CashOpening{Date: "2027-01-01", Amount: 2e6}
	d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "planned", DueDate: "2027-01-20", Amount: 1e6}}
	for _, date := range []string{"2026-10-01", "2026-11-01", "2026-12-01"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "income", Amount: 3e6, Date: date})
	}
	get := func() map[string]any { return spendingBehaviorMCP(d, now, 0).(map[string]any) }
	if r := get(); r["lowIncomeAfterBillsAndGoals"].(*float64) != nil || r["noIncomeScenario"].(map[string]any) != nil {
		t.Fatal("unconfigured living expenses were treated as zero")
	}
	d.Preferences.PlanConfigured = true
	r := get()
	priceComparison(r, map[string]any{"purchasePrice": 12e5}, d.Preferences)
	card := reportCard("analyze_spending_behavior", r, d)
	if len(card.Rows) < 2 || card.Rows[1].Amount != 2e5 || !strings.Contains(card.Detail, "Không có thu nhập") {
		t.Fatal(card)
	}
	if low := r["lowIncomeAfterBillsAndGoals"].(*float64); low == nil || *low != 2e6 || r["noIncomeScenario"].(map[string]any)["monthEndNetIncludingReserve"] != 1e6 {
		t.Fatal(r)
	}
}

func TestEmergencyFund(t *testing.T) {
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{
		{Direction: "out", Amount: 1e6, DueDate: "2026-12-31", Status: "planned"},
		{Direction: "in", Amount: 10e6, DueDate: "2027-01-01", Status: "planned"},
		{Direction: "out", Amount: 3e6, DueDate: "2027-06-30", Status: "planned"},
		{Direction: "out", Amount: 9e6, DueDate: "2027-07-01", Status: "planned"},
	}
	m := []aiMessage{{"user", "Quỹ khẩn cấp 6 tháng cần bao nhiêu?"}}
	n, living, _ := emergencyContext(m)
	prompt := emergencyFund(d, now, n, living, nil)
	m = append(m, aiMessage{"assistant", prompt.Message}, aiMessage{"user", "4 triệu"})
	n, living, _ = emergencyContext(m)
	if n != 6 || living == nil || *living != 4e6 {
		t.Fatal(m)
	}
	got := emergencyFund(d, now, n, living, nil)
	if got.report == nil || *got.report.Amount != 27e6 {
		t.Fatal(got.Message)
	}
	for _, args := range []map[string]any{{"emergencyMonths": 0.0}, {"emergencyMonths": 1.5}, {"emergencyMonths": 13.0}, {"emergencyMonths": 3.0, "monthlySupport": 1e6}} {
		if _, ok := emergencyTool(d, now, args); ok {
			t.Fatal(args)
		}
	}
	d.Debts = []finance.Debt{{Kind: "card", Name: "Visa", Balance: 7e6}}
	if a := emergencyFund(d, now, n, living, nil); a.report != nil || !strings.Contains(a.Message, "Visa") {
		t.Fatal(a.Message)
	}
}

func TestFundContribution(t *testing.T) {
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.Essentials = 4e6
	target := emergencyFund(d, now, 6, nil, nil).report
	partial := fundFollowup("mình đã để riêng 5 triệu", target, now)
	if partial.report == nil || !strings.Contains(partial.Message, "bao nhiêu tháng?") {
		t.Fatal(partial.Message)
	}
	split := fundFollowup("7 tháng", partial.report, now)
	combined := fundFollowup("đã để riêng 5 triệu, góp trong 7 tháng", target, now)
	tool, ok := emergencyTool(d, now, map[string]any{"emergencyMonths": 6.0, "emergencySaved": 5e6, "contributionMonths": 7.0})
	checkFundPlan(&split, d, now, nil, nil)
	checkFundPlan(&combined, d, now, nil, nil)
	if !ok || split.report == nil || split.Message != combined.Message || split.Message != tool.Message || split.report.Rows[2].Amount != 2714286 {
		t.Fatal(split, combined, tool)
	}
	if a := fundFollowup("đã để riêng 25 triệu", target, now); a.report == nil || a.report.Rows[1].Amount != 0 || !strings.Contains(a.Message, "Đã đủ") {
		t.Fatal(a)
	}
	for _, q := range []string{"mình còn 5 triệu", "ghi chi 5 triệu", "để dành 5 triệu", "đã để riêng 5 triệu, góp trong 0 tháng"} {
		if a := fundFollowup(q, target, now); a.report != nil {
			t.Fatal(q)
		}
	}
	if a := fundFollowup("7 tháng", partial.report, now.AddDate(0, 0, 1)); a.report != nil {
		t.Fatal("stale target")
	}
}

func TestFundCapacity(t *testing.T) {
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Reserve = 1e6
	d.Preferences.Essentials = 4e6
	d.SavingsGoals = []finance.SavingsGoal{{Target: 33e5, Saved: 1e5, DueDate: "2027-01-31"}}
	d.CashPlans = []finance.CashPlan{{Direction: "out", Amount: 1e6, DueDate: "2027-01-10", Status: "planned"}}
	args := map[string]any{"emergencyMonths": 1.0, "emergencySaved": 1e6, "contributionMonths": 2.0}
	r, ok := emergencyTool(d, now, args)
	if !ok || r.report == nil || len(r.report.Rows) != 7 || r.report.Rows[5].Amount != 9e5 || r.report.Rows[6].Amount != 31e5 || r.report.Rows[4].Amount != 11e5 || !strings.Contains(r.Message, "thiếu nhiều nhất khi góp 1.100.000 ₫ vào tháng 01/2027") {
		t.Fatal(r.Message)
	}
}

func TestFundReserveFollowsTrialIncome(t *testing.T) {
	d := finance.Empty()
	d.Preferences.PlanConfigured = true
	d.Preferences.Essentials = 4e6
	d.Preferences.ReservePercent = 20
	d.Preferences.SetMonthlyIncome(10e6)
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	args := map[string]any{"emergencyMonths": 3.0, "emergencySaved": 6e6, "contributionMonths": 3.0, "fundMonthlyIncome": 15e6}
	r, ok := emergencyTool(d, now, args)
	if !ok || r.report == nil || r.report.Rows[4].Amount != 6e6 || d.Preferences.Reserve != 2e6 {
		t.Fatal(r.Message)
	}
	delete(args, "fundMonthlyIncome")
	d.Preferences.SetMonthlyIncome(0)
	r, ok = emergencyTool(d, now, args)
	if !ok || strings.Contains(r.Message, fundIncomePrompt) || !strings.Contains(r.Message, "thiếu nhiều nhất khi góp 6.000.000") {
		t.Fatal(r.Message)
	}
}

func TestFundRedistribution(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, spendZone)
	for _, tc := range []struct {
		limits []float64
		want   string
	}{
		{[]float64{4, 1, 7}, "01/2027: 4 ₫/tháng; 02/2027: 1 ₫/tháng; 03/2027: 5 ₫/tháng"},
		{[]float64{9, 0, 5, 5}, "03/2027–04/2027: 3 ₫/tháng"},
		{[]float64{3, 4}, "vẫn thiếu 3 ₫"},
		{[]float64{15, -2}, "02/2027 vẫn thiếu 2 ₫ dù tạm dừng góp"},
	} {
		c := financeCard{}
		got := redistributeFund(&c, first, tc.limits, 10)
		if !strings.Contains(got, tc.want) || strings.Contains(tc.want, "thiếu") && len(c.Rows) > 0 {
			t.Fatal(got, c)
		}
	}
}

func TestFundIncomeTrial(t *testing.T) {
	d := finance.Empty()
	d.Preferences.Essentials = 4e6
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	args := map[string]any{"emergencyMonths": 3.0, "emergencySaved": 6e6, "contributionMonths": 3.0}
	r, ok := emergencyTool(d, now, args)
	if !ok || len(r.report.Rows) != 5 || r.report.Rows[4].Amount != 6e6 {
		t.Fatal(r.Message)
	}
	for _, text := range []string{"0", "9 triệu"} {
		trial, income := fundPlanAnswer(text, r.report, now)
		if income == nil || trial.report == nil {
			t.Fatal(text)
		}
		checkFundPlan(&trial, d, now, income, nil)
		args["fundMonthlyIncome"] = *income
		tool, ok := emergencyTool(d, now, args)
		if !ok || tool.Message != trial.Message || strings.Contains(tool.Message, fundIncomePrompt) || (text == "0" && !strings.Contains(tool.Message, "vẫn thiếu")) {
			t.Fatal(tool.Message)
		}
	}
	for _, text := range []string{"9 triệu?", "lương vừa về 9 triệu", "9 USD"} {
		if _, n := fundPlanAnswer(text, r.report, now); n != nil {
			t.Fatal(text)
		}
	}
	delete(args, "contributionMonths")
	if _, ok := emergencyTool(d, now, args); ok {
		t.Fatal("income without duration")
	}
}

func TestFundTwoCards(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "a", Name: "Visa", Kind: "card", Balance: 5e6}, {ID: "b", Name: "Master", Kind: "card", Balance: 6e6}}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	h := []aiMessage{{"user", "Quỹ khẩn cấp 2 tháng cần bao nhiêu?"}}
	for i, a := range []string{"4 triệu", "0", "500k", "200k", "300k"} {
		n, living, minimums := emergencyContext(h)
		r := emergencyFund(d, now, n, living, minimums)
		if r.report != nil || (i > 0 && !strings.Contains(r.Message, []string{"Visa", "Master"}[(i-1)%2])) {
			t.Fatal(i, r.Message)
		}
		h = append(h, aiMessage{"assistant", r.Message}, aiMessage{"user", a})
	}
	n, living, minimums := emergencyContext(h)
	r := emergencyFund(d, now, n, living, minimums)
	if r.report == nil || *r.report.Amount != 9e6 || len(minimums) != 4 || d.Debts[0].Name != "Visa" {
		t.Fatal(r.Message)
	}
	h[len(h)-1].Content = "300k?"
	if months, _, _ := emergencyContext(h); months != 0 {
		t.Fatal("question used as an answer")
	}
}

func TestLivingReference(t *testing.T) {
	now := time.Date(2027, 1, 31, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{ID: "a", Date: "2026-10-15", Type: "expense", Need: "essential", Amount: 3e6},
		{ID: "b", Date: "2026-12-22", Type: "expense", Need: "essential", Amount: 6e6},
		{ID: "r", Date: "2027-01-01", Type: "income", RefundOf: "b", Amount: 1e6},
		{ID: "bill", Date: "2026-11-01", Type: "expense", Need: "essential", Amount: 9e6},
	}
	d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "completed", LinkedTransactionID: "bill"}}
	p := monthlyPlanReply(d, now, map[string]float64{planIncome: 12e6})
	if p.report == nil || *p.report.Amount != 4e6 || len(p.report.Rows) != 2 {
		t.Fatal(p)
	}
	h := []aiMessage{{"user", "Lập ngân sách tháng này"}, {"assistant", planIncome}, {"user", "12 triệu"}, {"assistant", p.Message}, {"user", "4000000 đồng"}}
	if a := planAnswers(h); a[planLiving] != 4e6 || a[planIncome] != 12e6 {
		t.Fatal(a)
	}
	d.Transactions = append(d.Transactions, finance.Transaction{ID: "c", Date: "2027-01-03", Type: "expense", Need: "essential", Amount: 7e6})
	if c := livingReference(d, now).report; c == nil || *c.Amount != 7e6 {
		t.Fatal(c)
	}
	d.Transactions = d.Transactions[:1]
	if p := livingReference(d, now); p.Message != planLiving || p.report != nil {
		t.Fatal(p)
	}
}

func TestMonthlyPlanTrial(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 12e6
	d.Preferences.Essentials = 5e6
	d.Transactions = []finance.Transaction{{ID: "c", Date: "2026-12-30", Type: "expense", Amount: 2e6}}
	h := []aiMessage{{"user", "Lập ngân sách tháng này giúp mình"}}
	for _, a := range []string{"0 đồng", "Không có", "9 triệu"} {
		r := monthlyPlanReply(d, now, planAnswers(h))
		h = append(h, aiMessage{"assistant", r.Message}, aiMessage{"user", a})
	}
	r := monthlyPlanReply(d, now, planAnswers(h))
	if r.report == nil || *r.report.Amount != 7e6 || r.report.Rows[len(r.report.Rows)-1].Amount != 2e6 || d.CashOpening != nil {
		t.Fatal(r.Message)
	}
	for _, want := range []string{"Đã chi linh hoạt: 2.000.000", "Còn theo kế hoạch: 5.000.000", "Có thể chi từ tiền hiện có: 4.000.000"} {
		if !strings.Contains(r.Message, want) {
			t.Fatal(r.Message)
		}
	}
	for _, text := range []string{"9 triệu?", "cà phê 20k", "9 USD", "đặt ngân sách ăn uống 2 triệu"} {
		h[len(h)-1].Content = text
		if planAnswers(h) != nil {
			t.Fatal(text)
		}
	}
	d.Preferences.Reserve = 8e6
	r = monthlyPlanReply(d, now, nil)
	if *r.report.Amount != 0 || !strings.Contains(r.Message, "Thiếu theo kế hoạch: 1.000.000 ₫") {
		t.Fatal(r.Message)
	}
}

func TestPlanIncomeReserve(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	h := []aiMessage{{"user", "Lập ngân sách tháng này"}}
	for _, answer := range []string{"15 triệu", "6 triệu", "20% thu nhập", "Không có", "12 triệu"} {
		q := monthlyPlanReply(d, now, planAnswers(h))
		h = append(h, aiMessage{"assistant", q.Message}, aiMessage{"user", answer})
	}
	card := monthlyPlanReply(d, now, planAnswers(h)).report
	if card == nil || *card.Amount != 6e6 || card.Rows[2].Amount != 3e6 || card.Rows[2].Detail != "20% thu nhập dự kiến" || d.Preferences.Reserve != 0 || d.CashOpening != nil {
		t.Fatal(card)
	}
	legacy := append(slices.Clone(h[:7]), h[9:]...)
	pending := monthlyPlanReply(d, now, planAnswers(legacy))
	if !strings.HasSuffix(pending.Message, planUnlisted) || strings.Contains(pending.Message, "Tối đa mỗi ngày") {
		t.Fatal(pending.Message)
	}
	legacy = append(legacy, aiMessage{"assistant", pending.Message}, aiMessage{"user", "Không có"})
	if got := monthlyPlanReply(d, now, planAnswers(legacy)); !strings.Contains(got.Message, "Tối đa mỗi ngày: 176.470 ₫") {
		t.Fatal(got.Message)
	}
	for _, index := range []int{2, 4, 6, 8, 10} {
		copy := slices.Clone(h[:index+1])
		copy[index].Content = "101%"
		if planAnswers(copy) != nil {
			t.Fatal("unexpected percentage", index)
		}
		if index != 6 {
			copy[index].Content = "10%"
			if planAnswers(copy) != nil {
				t.Fatal("percentage outside reserve", index)
			}
		}
	}
	h[2].Content = "Không có thu nhập"
	if c := monthlyPlanReply(d, now, planAnswers(h)).report; c == nil || c.Rows[2].Amount != 0 || c.Status != "Thiếu theo kế hoạch" {
		t.Fatal(c)
	}
}

func TestMonthlyPlanAsksAboutUnlistedObligationsWithExistingTransactions(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-15", Amount: 12e6}
	d.Transactions = []finance.Transaction{{ID: "snack", Date: "2026-12-15", Type: "expense", Amount: 1e6}}
	base := map[string]float64{planIncome: 15e6, planLiving: 4e6, planReserve: 1e6}
	initial := monthlyPlanReply(d, now, base)
	if !strings.Contains(initial.Message, planUnlisted) || strings.Contains(initial.Message, "Tối đa mỗi ngày") {
		t.Fatalf("unlisted obligations not checked: %s", initial.Message)
	}
	unknown := maps.Clone(base)
	unknown[planUnlisted] = -1
	if r := monthlyPlanReply(d, now, unknown); !strings.Contains(r.Message, planPending) || strings.Contains(r.Message, "Tối đa mỗi ngày") {
		t.Fatalf("unknown obligations treated as known: %s", r.Message)
	}
	for _, amount := range []float64{0, 2e6} {
		known := maps.Clone(base)
		known[planUnlisted] = amount
		r := monthlyPlanReply(d, now, known)
		if strings.Contains(r.Message, planUnlisted) || strings.Contains(r.Message, planPending) || !strings.Contains(r.Message, "Tối đa mỗi ngày") {
			t.Fatalf("confirmed obligations %.0f not used: %s", amount, r.Message)
		}
		if amount > 0 && !strings.Contains(r.Message, "2.000.000") {
			t.Fatalf("unlisted obligation not reserved: %s", r.Message)
		}
	}
}

func TestBudgetTrialCountsRecordedAndAdditionalBillsOnce(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{{ID: "rent", Title: "Nhà", Direction: "out", Amount: 3e6, DueDate: "2026-12-20", Status: "planned"}}
	args := map[string]any{"trialIncome": 15e6, "trialEssentials": 4e6, "trialReserve": 1e6, "trialCash": 12e6, "unlistedBills": []any{}}
	for _, tc := range []struct {
		bills []any
		want  float64
	}{{[]any{}, 7e6}, {[]any{2e6}, 5e6}} {
		args["unlistedBills"] = tc.bills
		p, ok := budgetTrial(d, now, args)
		if !ok || p.report == nil || p.report.Amount == nil || *p.report.Amount != tc.want {
			t.Fatalf("additional bills %v: %+v", tc.bills, p)
		}
	}
	if len(d.CashPlans) != 1 || d.CashPlans[0].Amount != 3e6 {
		t.Fatal("trial changed the saved bill", d.CashPlans)
	}
}

func TestSavedZeroBudgetAndRecalculation(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-22", Amount: 5e6}
	if monthlyPlanReply(d, now, nil).Message != planIncome {
		t.Fatal("missing income treated as zero")
	}
	_, err := applyMCPWrite(&d, "update_financial_preferences", map[string]any{"requestKey": "saved-zero-plan", "monthlyIncome": 0.0, "essentials": 0.0, "reserve": 0.0}, "plan", "2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	if c := monthlyPlanReply(d, now, nil).report; c == nil || *c.Amount != 0 {
		t.Fatal(c)
	}
	if c := dailyReply(d, now).report; c == nil || *c.Amount != 500000 || strings.Contains(c.Detail, dailyLivingPrompt) {
		t.Fatal(c)
	}
	d.Preferences.MonthlyIncome = 10e6
	h := []aiMessage{{"user", "Tính lại ngân sách với số liệu mới"}}
	for _, a := range []string{"15 triệu", "6 triệu", "20%"} {
		q := monthlyPlanReply(d, now, planAnswers(h))
		h = append(h, aiMessage{"assistant", q.Message}, aiMessage{"user", a})
	}
	c := monthlyPlanReply(d, now, planAnswers(h)).report
	if c == nil || *c.Amount != 6e6 || d.Preferences.MonthlyIncome != 10e6 || d.Preferences.Reserve != 0 {
		t.Fatal(c, d.Preferences)
	}
}

func TestMonthlyBreakEvenIncome(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, spendZone)
	for _, tc := range []struct {
		reserve string
		amount  float64
		want    string
	}{
		{planReserve, 2e6, "ít nhất 10.000.001 ₫/tháng"},
		{"reservePercent", 20, "ít nhất 10.000.002 ₫/tháng"},
		{"reservePercent", 100, "Hãy thử tỷ lệ thấp hơn"},
	} {
		reply := monthlyPlanReply(finance.Empty(), now, map[string]float64{planIncome: 6e6, planLiving: 8000001, tc.reserve: tc.amount})
		if !strings.Contains(reply.Message, tc.want) {
			t.Fatal(reply.Message)
		}
	}
}

func TestAdviceReservesGoalsAndExcludesSettledBills(t *testing.T) {
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Essentials = 3e6
	d.SavingsGoals = []finance.SavingsGoal{{Target: 5e6, DueDate: "2026-12-31"}}
	d.CashPlans = []finance.CashPlan{{Direction: "out", Status: "completed", LinkedTransactionID: "bill", Amount: 1e6}}
	d.Transactions = []finance.Transaction{
		{ID: "bill", Date: "2026-12-01", Type: "expense", Category: "Điện", Amount: 1e6},
		{ID: "coffee", Date: "2026-12-02", Type: "expense", Category: "Cà phê", Amount: 4e6},
	}
	r := spendingBehaviorMCP(d, time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone), 0).(map[string]any)
	raw, _ := json.Marshal(r["categorySuggestions"])
	if strings.Contains(string(raw), "Điện") || !strings.Contains(string(raw), `"suggestedMonthlyLimit":1000000`) {
		t.Fatal(string(raw))
	}
}

func TestLoanBudgetUsesCashDateAndOpenPeriod(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	for _, tc := range []struct {
		date, period             string
		balance, principal, want float64
	}{
		{"2026-12-02", "", 0, 3e6, 3.1e6},
		{"2026-12-02", "", 6e6, 4e5, 1e6},
		{"2026-12-02", "", 6e6, 2e6, 2.1e6},
		{"2026-12-02", "2026-11", 6e6, 9e5, 2e6},
		{"2026-11-30", "2026-12", 6e6, 9e5, 0},
		{"2026-12-20", "", 0, 3e6, 1e6},
	} {
		d := finance.Empty()
		d.Preferences.MonthlyIncome = 10e6
		d.Debts = []finance.Debt{{ID: "loan", Kind: "bank", Balance: tc.balance, Minimum: 1e6, DueDay: 25, CreatedAt: "2026-11-01"}}
		d.Payments = []finance.Payment{{DebtID: "loan", Date: tc.date, Period: tc.period, Principal: tc.principal, Interest: 8e4, Fee: 2e4}}
		for _, tool := range []string{"suggest_spending_budget", "analyze_spending_behavior"} {
			r := mcpFinanceOutputAt(d, tool, now).(map[string]any)
			if r["monthlyDebtAllocation"] != tc.want || (tool == "suggest_spending_budget" && r["discretionaryMonthlyBudget"] != 10e6-tc.want) {
				t.Fatalf("%s %+v: %v", tool, tc, r["monthlyDebtAllocation"])
			}
		}
	}
}

func TestSuggestionBudget(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 500000}, {Category: "Ngân hàng", Limit: 100000}, {Category: "Đi lại", Limit: 10000}}
	d.Transactions = []finance.Transaction{
		{Date: "2026-11-30", Type: "expense", Category: "Ăn uống", Amount: 900000},
		{ID: "meal", Date: "2026-12-01", Type: "expense", Category: "Ăn uống > Ăn tối", Amount: 450000},
		{RefundOf: "meal", Date: "2026-12-02", Type: "income", Category: "Ăn uống > Ăn tối", Amount: 50000},
	}
	next := d
	next.Transactions = append(slices.Clone(d.Transactions), finance.Transaction{Date: "2026-12-21", Type: "expense", Category: "Ăn uống > Ăn sáng", Amount: 120000})
	if got := suggestionBudget(d, next, now); !strings.Contains(got, "Ăn uống") || !strings.Contains(got, "vượt "+vnd(20000)) || strings.Contains(got, "Đi lại") {
		t.Fatal(got)
	}
	next.Payments = []finance.Payment{{Date: "2026-12-21", Principal: 5000000, Fee: 30000, Interest: 20000}}
	if got := suggestionBudget(d, next, now); !strings.Contains(got, "Ăn uống") {
		t.Fatal(got)
	}
	next.Transactions = d.Transactions
	if got := suggestionBudget(d, next, now); !strings.Contains(got, "Ngân hàng") || !strings.Contains(got, "còn "+vnd(50000)) {
		t.Fatal(got)
	}
	next.Payments[0].Fee, next.Payments[0].Interest = 0, 0
	if got := suggestionBudget(d, next, now); got != "" {
		t.Fatal(got)
	}
}

func TestEarlyStatementSpending(t *testing.T) {
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-31", Amount: 10e6}
	d.Preferences.MonthlyIncome = 15e6
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Balance: 5e6, DueDay: 2, CardStatements: []finance.CardStatement{
		{Period: "2026-12", DueDate: "2026-12-02", Method: "minimum"},
		{Period: "2027-01", DueDate: "2027-01-02", StatementBalance: 5e6, MinimumDue: 5e5, Method: "minimum"},
	}}}
	r := spendingRoom(d, now)
	if r.EarlyDue != 5e5 || r.EarlyStatementExtra != 4.5e6 || r.StatementRoom == nil || *r.StatementRoom != 5e6 || r.Forecast == nil || *r.Forecast != 10e6 {
		t.Fatalf("%+v", r)
	}
	d.Payments = []finance.Payment{{DebtID: "card", Period: "2027-01", Date: "2026-12-30", Principal: 1e6}}
	r = spendingRoom(d, now)
	if r.EarlyDue != 0 || r.StatementExtra != 4e6 {
		t.Fatal(r)
	}
	d.Debts[0].CardStatements[0].StatementBalance = 1e6
	if r = spendingRoom(d, now); r.EarlyQuestion == "" || r.Spendable != nil {
		t.Fatal(r)
	}
	d.Debts[0].CardStatements[1].DueDate = "2027-01-08"
	if r = spendingRoom(d, now); r.EarlyQuestion != "" || r.StatementExtra != 1e6 {
		t.Fatal(r)
	}
}

func TestPatternsRetainPaidCostsAfterPayoff(t *testing.T) {
	d := finance.Empty()
	d.Payments = []finance.Payment{
		{ID: "a", Date: "2026-11-01", CardMethod: "rollover", Fee: 50000},
		{ID: "b", Date: "2026-12-01", CardMethod: "rollover", Fee: 90000},
		{ID: "c", Date: "2026-12-02", Principal: 5000000},
		{ID: "d", Date: "2026-12-03", Principal: 5000000},
		{ID: "e", Date: "2026-12-31", CardMethod: "rollover", Fee: 120000},
	}
	got := spendingPatterns(d, time.Date(2026, 12, 21, 0, 0, 0, 0, spendZone))
	if len(got) != 1 || got[0] != (spendingPattern{"Ngân hàng > Phí đáo thẻ", 2, 70000, 90000, 50000}) {
		t.Fatal(got)
	}
}

func TestMonthlyGoalCutIncludesPurchasesAlreadyMade(t *testing.T) {
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 6e6
	d.Preferences.Essentials = 4e6
	d.Preferences.Reserve = 1e6
	d.SavingsGoals = []finance.SavingsGoal{{Target: 15e5, DueDate: "2026-12-31"}}
	d.Transactions = []finance.Transaction{
		{ID: "food", Type: "expense", Need: "essential", Date: "2026-12-01", Amount: 45e5},
		{ID: "gift", Type: "expense", Date: "2026-12-02", Amount: 12e5},
		{ID: "refund", Type: "income", Date: "2026-12-03", RefundOf: "gift", Amount: 2e5},
	}
	for _, tool := range []string{"suggest_spending_budget", "analyze_spending_behavior"} {
		d.Transfers = []finance.Transfer{{ID: "fee", Date: "2026-12-12", Amount: 4e6, Fee: 5000}, {ID: "future", Date: "2026-12-31", Amount: 5e6, Fee: 50000}}
		if got := mcpFinanceOutputAt(d, tool, now).(map[string]any)["monthlyNetAfterSpendingAndGoals"]; got != -2005000.0 {
			t.Fatal(tool, got)
		}
		d.Transfers = nil
	}
	before := monthlyPlanReply(d, now, nil)
	for _, want := range []string{"tháng này thiếu 2.000.000 ₫", "ít nhất 8.000.000 ₫/tháng", "vẫn thiếu 500.000 ₫"} {
		if !strings.Contains(before.Message, want) {
			t.Fatal(want, before.Message)
		}
	}
	after := monthlyPlanReply(d, now, map[string]float64{planIncome: 7e6})
	if !strings.Contains(compareMonthlyPlans(before.report, after.report), "còn thiếu 1.000.000 ₫") ||
		!strings.Contains(after.Message, "giảm phần góp mục tiêu tháng này 1.000.000 ₫, kế hoạch tháng sẽ cân bằng") {
		t.Fatal(after.Message)
	}
}

func TestBudgetTrialTools(t *testing.T) {
	edit := map[string]any{"continueTrial": true, "replaceBill": map[string]any{"from": 500000.0, "to": 700000.0}}
	for _, bills := range [][]float64{nil, {3000000}, {500000, 500000}} {
		if _, ok := budgetTrialWithPrior(finance.Empty(), time.Now(), edit, map[string]float64{}, bills); ok {
			t.Fatal("accepted ambiguous or missing bill", bills)
		}
	}
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2020-01-01", Amount: 20e6}
	call := aiCall{Name: "suggest_spending_budget", Arguments: `{"trialIncome":12000000,"trialEssentials":4000000,"trialReserve":1000000,"trialCash":10000000,"unlistedBills":[3000000,500000]}`}
	got, err := (&server{}).runAITool(nil, session{}, d, nil, nil, call, nil, "")
	if err != nil || got.Action != nil || got.report == nil || *got.report.Amount != 3.5e6 || !strings.Contains(got.Message, "Có thể chi từ tiền hiện có: 1.500.000 ₫") || d.CashOpening.Amount != 20e6 || len(d.CashPlans) > 0 {
		t.Fatal(err, got.Message)
	}
	for _, raw := range []string{`{"continueTrial":true}`, `{"reservePercent":101}`, `{"reservePercent":10,"trialReserve":0}`, `{"reservePercent":-1}`, `{"reservePercent":0.5}`, `{"trialIncome":-1}`, `{"unlistedBills":[50000,0.5]}`, `{"unlistedBills":[9000000000000000,1]}`, `{"unlistedBills":null}`, `{"trialCash":"1000"}`, `{"save":true}`} {
		call.Arguments = raw
		if _, err := (&server{}).runAITool(nil, session{}, d, nil, nil, call, nil, ""); err == nil {
			t.Fatal(raw)
		}
	}
}

func TestTrialCashDoesNotConfirmBills(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	for _, income := range []float64{0, 12e6} {
		args := map[string]any{"trialIncome": income, "trialEssentials": 4e6, "trialReserve": 1e6, "trialCash": 10e6}
		pending, ok := budgetTrial(finance.Empty(), now, args)
		if !ok || !strings.HasSuffix(pending.Message, planUnlisted) || strings.Contains(pending.Message, "Tối đa mỗi ngày") {
			t.Fatal(pending.Message)
		}
		args["unlistedBills"] = []any{}
		answered, ok := budgetTrial(finance.Empty(), now, args)
		if !ok || !strings.Contains(answered.Message, "Tối đa mỗi ngày: 294.117 ₫") {
			t.Fatal(answered.Message)
		}
	}
}

func TestScenarioCardMinimums(t *testing.T) {
	now := time.Date(2026, 12, 31, 22, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{Name: "Visa", Kind: "card", Balance: 7e6, CreatedAt: "2026-12-01"}}
	row := map[string]any{"card": "Visa", "month": "2027-01", "amount": 500000.0}
	if _, ok := irregularTool(d, now, map[string]any{"irregularIncome": true, "cardMinimums": []any{row}}); !ok {
		t.Fatal("missing future minimum across year boundary")
	}
	row["month"] = "2027-03"
	if _, ok := irregularTool(d, now, map[string]any{"irregularIncome": true, "cardMinimums": []any{row}}); ok {
		t.Fatal("accepted a statement outside the three-month simulation")
	}
	row["month"] = "2027-01"
	for _, invalid := range [][]any{{row, row}, {map[string]any{"card": "Visa", "month": "2026-12", "amount": 0.0}}, {map[string]any{"card": "Visa", "month": "2027-01", "amount": -1.0}}} {
		if _, ok := trialMinimums(d, now, invalid, 12); ok {
			t.Fatal(invalid)
		}
	}
	d.Debts[0].CardStatements = []finance.CardStatement{{Period: "2027-01", DueDate: "2027-01-25", StatementBalance: 7e6, MinimumDue: 300000, Method: "minimum"}}
	if _, ok := trialMinimums(d, now, []any{row}, 12); ok {
		t.Fatal("overrode statement")
	}
	d.Debts[0].CardStatements = nil
	d.Debts = append(d.Debts, d.Debts[0])
	if _, ok := trialMinimums(d, now, []any{row}, 12); ok {
		t.Fatal("ambiguous card")
	}
}

func TestPurchaseReserveNotImpliedByOtherAssumptions(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	args := map[string]any{"trialIncome": 12e6, "trialCash": 8e6, "trialEssentials": 3e6, "purchasePrice": 4e6}
	for _, reserve := range []any{nil, 0.0, 2e6} {
		if reserve != nil {
			args["trialReserve"] = reserve
		}
		trial := purchaseScenario(d, now, args)
		result := spendingBehaviorMCP(trial, now, 0).(map[string]any)
		priceComparison(result, args, d.Preferences)
		card := reportCard("analyze_spending_behavior", result, trial)
		advice := result["purchaseAdvice"].(map[string]any)
		if advice["needsReserve"] != (reserve == nil) || strings.Contains(card.Detail, planReserve) != (reserve == nil) || len(card.Rows) < 2 {
			t.Fatal(reserve, card, advice)
		}
		if reserve == 2e6 && (card.Rows[1].Label != "Vượt trần" || card.Rows[1].Amount != 1e6) {
			t.Fatal(card)
		}
	}
}

func TestBudgetPreservesUnpaidContractComponents(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", CreatedAt: "2026-11-01", Original: 3e6, Balance: 1840000, RepaymentType: "installment", Installments: []finance.Installment{
		{Date: "2026-12-10", Principal: 500000, Interest: 50000, Fee: 10000},
		{Date: "2026-12-20", Principal: 500000, Interest: 50000, Fee: 10000},
		{Date: "2027-01-20", Principal: 2e6},
	}}}
	d.Payments = []finance.Payment{
		{ID: "early", DebtID: "loan", Date: "2026-11-30", Period: "2026-12", Principal: 500000},
		{ID: "paid", DebtID: "loan", Date: "2026-12-10", Principal: 660000, Interest: 50000, Fee: 10000},
		{ID: "future", DebtID: "loan", Date: "2026-12-20", Interest: 50000, Fee: 10000},
	}
	rows := paymentSchedule(d, now, true)
	if len(rows) != 1 || rows[0].Amount != 60000 || rows[0].Date != "2026-12-20" {
		t.Fatal(rows)
	}
	for _, tool := range []string{"suggest_spending_budget", "analyze_spending_behavior"} {
		result := mcpFinanceOutputAt(d, tool, now).(map[string]any)
		if got := result["monthlyDebtAllocation"]; got != 780000.0 {
			t.Fatalf("%s: paid 720000 plus outstanding 60000, got %v", tool, got)
		}
	}
}

func TestHouseholdSavingsRateChanges(t *testing.T) {
	args := map[string]any{"view": "household", "trialIncome": 20e6, "savingPercent": 20.0, "monthlyCosts": []any{map[string]any{"label": "Sinh hoạt", "amount": 17e6}}}
	check := func(title string, amount, saving float64) {
		t.Helper()
		reply, ok := householdTrial(time.Now(), args)
		if ok && (reply.report.HouseholdNet == nil || *reply.report.HouseholdNet != args["trialIncome"].(float64)-17e6-saving) {
			t.Fatal("incorrect signed net")
		}
		if !ok || reply.report.Title != title || *reply.report.Amount != amount || reply.report.Rows[2].Amount != saving {
			t.Fatal(reply.Message)
		}
	}
	check("Thiếu mỗi tháng", 1e6, 4e6)
	change := func(key string, n float64) {
		t.Helper()
		next, ok := reviseHousehold(args, map[string]any{"continueHousehold": true, key: n})
		if !ok {
			t.Fatal(key)
		}
		args = next
	}
	change("trialIncome", 25e6)
	check("Còn lại mỗi tháng", 3e6, 5e6)
	change("trialSaving", 4e6)
	change("trialIncome", 30e6)
	check("Còn lại mỗi tháng", 9e6, 4e6)
	change("savingPercent", 100)
	check("Thiếu mỗi tháng", 17e6, 30e6)
	change("savingPercent", 0)
	check("Còn lại mỗi tháng", 13e6, 0)
	for _, pct := range []float64{-1, 100.1, 0.5} {
		change("savingPercent", pct)
		if _, ok := householdTrial(time.Now(), args); ok {
			t.Fatal(pct)
		}
	}
	if _, ok := reviseHousehold(args, map[string]any{"continueHousehold": true, "savingPercent": 20.0, "trialSaving": 4e6}); ok {
		t.Fatal("conflicting goals")
	}
}

func TestHouseholdProjection(t *testing.T) {
	args := map[string]any{"view": "household", "trialIncome": 22e6, "planMonths": 6.0, "savingTarget": 36e6, "monthlyCosts": []any{
		map[string]any{"label": "Nhà", "amount": 6e6}, map[string]any{"label": "Sinh hoạt", "amount": 7e6}, map[string]any{"label": "Nợ", "amount": 3e6}}}
	check := func(net float64, detail string, want ...float64) {
		t.Helper()
		reply, ok := budgetTrial(finance.Empty(), time.Now(), args)
		if !ok || reply.report == nil || *reply.report.HouseholdNet != net || len(reply.report.Rows) != len(want) || !strings.Contains(reply.report.Detail, detail) {
			t.Fatal(reply.Message)
		}
		for i, row := range reply.report.Rows {
			if row.Amount != want[i] {
				t.Fatal(reply.Message)
			}
		}
	}
	check(0, "36.000.000", 0, 0, 0, 0, 0, 0)
	args, _ = reviseHousehold(args, map[string]any{"continueHousehold": true, "monthlyCosts": []any{map[string]any{"label": "Nợ", "throughMonth": 2.0}}})
	check(12e6, "48.000.000", 0, 0, 3e6, 3e6, 3e6, 3e6)
	args, _ = reviseHousehold(args, map[string]any{"continueHousehold": true, "noIncomeMonths": []any{6.0}})
	check(-10e6, "26.000.000", 0, 0, 3e6, 3e6, 3e6, -19e6)
	args["noIncomeMonths"] = []any{1.0}
	check(-10e6, "22.000.000 ₫ từ đầu kỳ", -22e6, 0, 3e6, 3e6, 3e6, 3e6)
	for _, invalid := range []any{[]any{0.0}, []any{7.0}, []any{1.0, 1.0}, nil} {
		args["noIncomeMonths"] = invalid
		if _, ok := budgetTrial(finance.Empty(), time.Now(), args); ok {
			t.Fatal(invalid)
		}
	}
	delete(args, "noIncomeMonths")
	args["savingTarget"] = 36000001.0
	check(11999999, "36.000.001", -1, 0, 3e6, 3e6, 3e6, 3e6)
}

func TestHouseholdIncomeOverrideAndTuition(t *testing.T) {
	prior := map[string]any{"view": "household", "planMonths": 3.0, "trialIncome": 25e6, "savingPercent": 20.0, "noIncomeMonths": []any{2.0}, "monthlyCosts": []any{
		map[string]any{"label": "Sinh hoạt", "amount": 12e6}, map[string]any{"label": "Học phí", "amount": 4e6, "fromMonth": 2.0, "throughMonth": 2.0}}}
	reduced := map[string]any{"month": 2.0, "amount": 10e6}
	args, ok := reviseHousehold(prior, map[string]any{"continueHousehold": true, "incomeOverrides": []any{reduced}})
	if !ok || args["noIncomeMonths"] != nil || prior["noIncomeMonths"] == nil {
		t.Fatal(args)
	}
	reply, ok := budgetTrial(finance.Empty(), time.Now(), args)
	if !ok || *reply.report.HouseholdNet != 8e6 || reply.report.Rows[0].Amount != 8e6 || reply.report.Rows[1].Amount != -8e6 || reply.report.Rows[2].Amount != 8e6 || !strings.Contains(reply.report.Rows[1].Detail, "2.000.000 ₫") {
		t.Fatal(reply.Message)
	}
	if !strings.Contains(reply.report.Detail, "tháng 2 cần dùng phần dư") {
		t.Fatal(reply.report.Detail)
	}
	for _, bad := range []any{[]any{reduced, reduced}, []any{map[string]any{"month": 1.0}}, []any{map[string]any{"month": 4.0, "amount": 2e6}}, nil} {
		args["incomeOverrides"] = bad
		if _, ok := budgetTrial(finance.Empty(), time.Now(), args); ok {
			t.Fatal(bad)
		}
	}
	args["incomeOverrides"] = []any{reduced}
	args["noIncomeMonths"] = []any{1.0}
	if _, ok := budgetTrial(finance.Empty(), time.Now(), args); ok {
		t.Fatal("conflicting income lists")
	}
	delete(args, "noIncomeMonths")
	args, _ = reviseHousehold(args, map[string]any{"continueHousehold": true, "monthlyCosts": []any{map[string]any{"label": "Học phí", "fromMonth": 3.0}}})
	if _, ok := budgetTrial(finance.Empty(), time.Now(), args); ok {
		t.Fatal("invalid tuition period")
	}
}

func TestHouseholdCarryDoesNotSpendTheSameSurplusTwice(t *testing.T) {
	// Monthly net after savings: -2, +5, +3, -6, +2, -1 million.
	var overrides []any
	for i, income := range []float64{8e6, 15e6, 13e6, 4e6, 12e6, 9e6} {
		overrides = append(overrides, map[string]any{"month": float64(i + 1), "amount": income})
	}
	args := map[string]any{"view": "household", "planMonths": 6.0, "trialIncome": 10e6, "trialSaving": 1e6, "monthlyCosts": []any{map[string]any{"label": "Nhà", "amount": 9e6}}, "incomeOverrides": overrides}
	reply, ok := budgetTrial(finance.Empty(), time.Now(), args)
	if !ok || reply.report.OpeningBuffer != 2e6 || *reply.report.HouseholdNet != 1e6 || !slices.Equal(reply.report.HouseholdHold, []float64{0, 3e6, 3e6, 0, 1e6, 0}) {
		t.Fatal(reply.Message)
	}
}

func TestHouseholdAddOneOffAndRevise(t *testing.T) {
	prior := map[string]any{"view": "household", "planMonths": 3.0, "trialIncome": 10e6, "trialSaving": 1e6, "monthlyCosts": []any{map[string]any{"label": "Nhà", "amount": 5e6}}}
	change := map[string]any{"continueHousehold": true, "monthlyCosts": []any{map[string]any{"label": "Nhà", "amount": 6e6}}, "addCosts": []any{map[string]any{"label": "Học phí", "amount": 4e6, "fromMonth": 2.0, "throughMonth": 2.0}}}
	next, ok := reviseHousehold(prior, change)
	if !ok {
		t.Fatal("rejected addition")
	}
	result, ok := budgetTrial(finance.Empty(), time.Now(), next)
	if !ok || *result.report.HouseholdNet != 5e6 || result.report.Rows[1].Amount != -1e6 {
		t.Fatal(result.Message)
	}
	old, ok := budgetTrial(finance.Empty(), time.Now(), prior)
	if !ok || *old.report.HouseholdNet != 12e6 {
		t.Fatal("prior changed")
	}
	if repeated, ok := reviseHousehold(next, change); ok {
		if _, valid := budgetTrial(finance.Empty(), time.Now(), repeated); valid {
			t.Fatal("duplicate tuition")
		}
	}
}

func TestHouseholdMonthlyAdjustmentCoversEarlyShortfall(t *testing.T) {
	// A surplus at the end cannot fund the second month retrospectively.
	args := map[string]any{"view": "household", "planMonths": 3.0, "trialIncome": 10e6, "monthlyCosts": []any{map[string]any{"label": "Nhà", "amount": 7e6}}, "incomeOverrides": []any{map[string]any{"month": 2.0, "amount": 999999.0}, map[string]any{"month": 3.0, "amount": 12e6}}}
	result, ok := budgetTrial(finance.Empty(), time.Now(), args)
	if !ok || *result.report.HouseholdNet != 1999999 || result.report.OpeningBuffer != 3000001 || !strings.Contains(result.report.Detail, "tháng 2") || !strings.Contains(result.report.Detail, vnd(1500001)) {
		t.Fatal(result.Message)
	}
}

func TestHouseholdOpeningCashIsNotIncome(t *testing.T) {
	base := map[string]any{"view": "household", "planMonths": 2.0, "trialIncome": 10e6, "savingPercent": 20.0, "monthlyCosts": []any{map[string]any{"label": "Nhà", "amount": 7e6}}, "noIncomeMonths": []any{1.0}}
	for _, cash := range []float64{0, 2e6, 7e6, 9e6} {
		args, revised := reviseHousehold(base, map[string]any{"continueHousehold": true, "openingCash": cash})
		reply, ok := budgetTrial(finance.Empty(), time.Now(), args)
		if !revised || !ok || reply.report.OpeningBuffer != max(0, 7e6-cash) || *reply.report.HouseholdNet != cash-6e6 || reply.report.Rows[0].Amount != -7e6 || reply.report.Rows[1].Amount != 1e6 {
			t.Fatal(cash, reply.Message)
		}
		if cash >= 7e6 && strings.Contains(reply.report.Detail, "sẽ thiếu tiền") {
			t.Fatal(reply.Message)
		}
	}
	for _, invalid := range []any{nil, -1.0, 1.5, "0", 1e16} {
		base["openingCash"] = invalid
		if _, ok := budgetTrial(finance.Empty(), time.Now(), base); ok {
			t.Fatal(invalid)
		}
	}
}

func TestHouseholdFlexibleSavingProtectsFutureExpenses(t *testing.T) {
	// Monthly capacity before savings: +6, -5, +8. Only 1 can be locked away in month one.
	args := map[string]any{"view": "household", "planMonths": 3.0, "trialIncome": 11e6, "monthlyCosts": []any{map[string]any{"label": "Nhà", "amount": 5e6}}, "incomeOverrides": []any{map[string]any{"month": 2.0, "amount": 0.0}, map[string]any{"month": 3.0, "amount": 13e6}}}
	for _, target := range []float64{6e6, 12e6} {
		args["savingTarget"] = target
		reply, ok := budgetTrial(finance.Empty(), time.Now(), args)
		if !ok || !slices.Equal(reply.report.FlexibleBalance, []float64{5e6, 0, max(0, 9e6-target)}) || !slices.Equal(reply.report.FlexibleSaving, []float64{1e6, 0, min(target, 9e6) - 1e6}) || *reply.report.HouseholdNet != 9e6-target {
			t.Fatal(reply.Message)
		}
	}
	args["trialIncome"] = 8e6
	reply, ok := budgetTrial(finance.Empty(), time.Now(), args)
	if !ok || reply.report.FlexibleSaving != nil || !strings.Contains(reply.report.Detail, "2.000.000 ₫ ngay cả khi") {
		t.Fatal(reply.Message)
	}
	args["openingCash"] = 2e6
	reply, ok = budgetTrial(finance.Empty(), time.Now(), args)
	if !ok || !slices.Equal(reply.report.FlexibleSaving, []float64{0, 0, 8e6}) {
		t.Fatal(reply.Message)
	}
}
