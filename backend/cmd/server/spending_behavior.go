package main

import (
	"financialsteward/backend/internal/finance"
	"math"
	"sort"
	"time"
)

func budgetFocus(args map[string]any) (string, bool) {
	if len(args) == 0 {
		return "", true
	}
	label, _ := args["category"].(string)
	key, valid := spendFilterKey(label)
	return key, len(args) == 1 && valid && key != "" && !secretChat.MatchString(label)
}

// spendingBehaviorMCP exposes aggregate patterns only, never individual notes or transaction IDs.
func spendingBehaviorMCP(d finance.Data, now time.Time, minimumDebt float64, focus ...string) any {
	month := now.Format("2006-01")
	today := now.Format("2006-01-02")
	_, m, _ := now.Date()
	first := time.Date(now.Year(), m, 1, 0, 0, 0, 0, now.Location())
	historyMonths := make(map[string]bool, 3)
	for i := 1; i <= 3; i++ {
		historyMonths[first.AddDate(0, -i, 0).Format("2006-01")] = true
	}
	expenses := 0
	tagged := 0
	essentialSpent := 0.0
	flexibleSpent := 0.0
	impulseSpent := 0.0
	historySum := make(map[string]float64)
	currentSum := make(map[string]float64)
	byDay := map[string]map[string]int64{}
	historyCount := make(map[string]bool)
	for _, t := range d.CashTransactions() {
		if t.Spending() == 0 || len(t.Date) < 7 {
			continue
		}
		ym := t.Date[:7]
		if ym == month && t.Date <= today {
			expenses++
			if len(d.Budgets) > 0 {
				if byDay[t.Date] == nil {
					byDay[t.Date] = map[string]int64{}
				}
				addBudgetSpend(byDay[t.Date], spendPath(t.Category), int64(t.Spending()))
			}
			if t.Need != "" && t.Trigger != "" {
				tagged++
			}
			if t.Need == "essential" {
				essentialSpent += t.Spending()
			} else {
				flexibleSpent += t.Spending() // conservative for unclassified purchases
				currentSum[t.Category] += t.Spending()
			}
			if t.Trigger == "impulse" || t.Trigger == "promotion" || t.Trigger == "emotion" {
				impulseSpent += t.Spending()
			}
		}
		if historyMonths[ym] {
			historyCount[ym] = true
			if t.Need != "essential" {
				historySum[t.Category] += t.Spending()
			}
		}
	}
	income := d.Preferences.MonthlyIncome
	reserve := d.Preferences.Reserve
	essentials := d.Preferences.Essentials
	phuongDue := monthlyPhuongCommitment(d, now)
	available := math.Max(0, income-reserve-minimumDebt-phuongDue)
	flexibleCap := math.Max(0, available-essentials)
	excessEssentials := math.Max(0, essentialSpent-essentials)
	remaining := math.Max(0, flexibleCap-max(0, flexibleSpent)-excessEssentials)
	lastDay := first.AddDate(0, 1, -1).Day()
	daysLeft := lastDay - now.Day() + 1
	if daysLeft < 1 {
		daysLeft = 1
	}
	dayLimit := math.Floor(remaining / float64(daysLeft))
	if income <= 0 {
		flexibleCap = 0
		remaining = 0
		dayLimit = 0
	}
	room := calculateRoom(d, now)
	// Only the unsaved portion is planned; calculateRoom already protects saved cash.
	var goalPlan float64
	var overdue, undated int
	start, _ := time.Parse(time.DateOnly, today)
	for _, g := range d.SavingsGoals {
		left := g.Target - g.Saved
		if left <= 0 {
			continue
		}
		if g.DueDate == "" {
			undated++
			continue
		}
		end, err := time.Parse(time.DateOnly, g.DueDate)
		if err != nil || end.Before(start) {
			overdue++
			continue
		}
		days := 1 + int((end.Unix()-start.Unix())/86400)
		if days <= daysLeft {
			goalPlan += left
		} else {
			goalPlan += math.Ceil(left * float64(daysLeft) / float64(days))
		}
	}
	var daily, afterGoals, gap *float64
	if room.Spendable != nil && income > 0 {
		available := min(remaining, *room.Spendable)
		n := math.Floor(available / float64(daysLeft))
		after := math.Floor(max(0, available-goalPlan) / float64(daysLeft))
		short := max(0, goalPlan-available)
		afterGoals, gap = &after, &short
		daily = &n
	}
	source := "completedMonths"
	if len(historyCount) == 0 {
		historySum = currentSum
		source = "currentMonthToDate"
	}
	spent, activeDays := map[string]int64{}, map[string]int{}
	for _, totals := range byDay {
		for key, amount := range totals {
			spent[key] += amount
			if amount > 0 {
				activeDays[key]++
			}
		}
	}
	dailyCaps := budgetDailyLimits(d.Budgets, spent, daysLeft)
	type budgetStatus struct {
		focused    bool
		ActiveDays int      `json:"netSpendingDays"`
		Projected  *float64 `json:"projectedMonthSpend"`
		Excess     *float64 `json:"projectedOverBy"`
		Daily      float64  `json:"dailyCategoryCap"`
		Category   string   `json:"category"`
		Limit      float64  `json:"monthlyLimit"`
		Remaining  float64  `json:"remaining"`
	}
	ceiling := monthlyBudgetCeiling(d)
	var aboveIncome *float64
	if ceiling != nil && income > 0 {
		excess := max(0, *ceiling-income)
		aboveIncome = &excess
	}
	limits := []budgetStatus{}
	for _, b := range d.Budgets {
		if !secretChat.MatchString(b.Category) {
			key := budgetKey(b.Category)
			used := float64(spent[key])
			row := budgetStatus{focused: len(focus) > 0 && key == focus[0], Daily: dailyCaps[key], Category: b.Category, Limit: b.Limit, Remaining: b.Limit - used, ActiveDays: activeDays[key]}
			// Avoid extrapolating a single bill or the first few days of a month.
			if now.Day() >= 7 && now.Day() < lastDay && row.ActiveDays >= 3 && used > 0 {
				projected := math.Round(used * float64(lastDay) / float64(now.Day()))
				excess := max(0, projected-b.Limit)
				row.Projected, row.Excess = &projected, &excess
			}
			limits = append(limits, row)
		}
	}
	// Keep the requested budget visible without excluding other caps from totals.
	priority := func(row budgetStatus) int {
		if row.focused {
			return 3
		}
		if row.Remaining <= 0 {
			return 2
		}
		if row.Excess != nil && *row.Excess > 0 {
			return 1
		}
		return 0
	}
	sort.SliceStable(limits, func(i, j int) bool {
		a, b := limits[i], limits[j]
		pa, pb := priority(a), priority(b)
		if pa != pb {
			return pa > pb
		}
		if pa == 1 && *a.Excess != *b.Excess {
			return *a.Excess > *b.Excess
		}
		return a.Remaining < b.Remaining
	})
	type category struct {
		Name                     string  `json:"category"`
		HistoricalMonthlyAverage float64 `json:"historicalMonthlyAverage"`
		SpentThisMonth           float64 `json:"spentThisMonth"`
		SuggestedMonthlyLimit    float64 `json:"suggestedMonthlyLimit"`
	}
	var top []category
	allHistorical := 0.0
	for _, value := range historySum {
		allHistorical += math.Max(0, value)
	}
	for name, value := range historySum {
		if value <= 0 || name == "" || secretChat.MatchString(name) {
			continue
		}
		target := 0.0
		if allHistorical > 0 && income > 0 {
			// A single coffee in a new book must not absorb the entire monthly budget.
			observed := value / float64(max(1, len(historyCount)))
			target = math.Floor(min(observed, flexibleCap*value/allHistorical)/10000) * 10000
		}
		avg := 0.0
		if len(historyCount) > 0 {
			avg = math.Round(value / float64(len(historyCount)))
		}
		top = append(top, category{Name: name, HistoricalMonthlyAverage: avg, SpentThisMonth: currentSum[name], SuggestedMonthlyLimit: target})
	}
	sort.Slice(top, func(i, j int) bool {
		if historySum[top[i].Name] == historySum[top[j].Name] {
			return top[i].Name < top[j].Name
		}
		return historySum[top[i].Name] > historySum[top[j].Name]
	})
	if len(top) > 6 {
		top = top[:6]
	}
	if top == nil {
		top = []category{}
	}
	return map[string]any{
		"categoryLimitTotal": ceiling, "categoryLimitsAboveIncome": aboveIncome, "budgetCount": len(d.Budgets),
		"recurringCategoryBudgets": limits[:min(10, len(limits))], "moreBudgets": max(0, len(limits)-10),
		"asOf": today, "currency": "VND", "month": month,
		"configuredIncome": income > 0, "monthlyIncomeAssumed": income,
		"minimumDebtPayments": minimumDebt, "phuongCommitmentThisMonth": phuongDue, "reserveAssumed": reserve, "essentialsAssumed": essentials,
		"estimatedFlexibleMonthlyLimit": flexibleCap, "estimatedFlexibleRemaining": remaining,
		"estimatedFlexibleDailyLimit": dayLimit, "daysLeft": daysLeft,
		"essentialSpentRecorded": essentialSpent, "flexibleOrUnclassifiedSpent": flexibleSpent,
		"impulsiveOrEmotionDrivenSpent": impulseSpent, "labeledTransactions": tagged,
		"expenseTransactions": expenses, "completeMonthsWithHistory": len(historyCount),
		"categorySuggestions": top, "suggestionSource": source,
		"cashRoom": room, "dailyLimitWithinCashAndPlan": daily,
		"savingsNeededThroughMonthEnd": goalPlan, "dailyLimitAfterDatedGoals": afterGoals,
		"savingsPlanGap": gap, "overdueGoals": overdue, "undatedGoals": undated,
		"monthlyPlanShortfall": max(0, reserve+essentials+minimumDebt+phuongDue-income),
		"flexibleOverspend":    max(0, flexibleSpent+excessEssentials-flexibleCap),
		"warning":              "Read-only advisory estimate. Historic records without behavior tags are treated conservatively as flexible; amounts are self-reported, not bank-verified. No transaction notes or bank credentials are exposed.",
	}
}

// Recompute from the owner's ledger so edits and deletions take effect immediately.
type spendingPattern struct {
	Category string  `json:"category"`
	Count    int     `json:"count90d"`
	Average  float64 `json:"averageVND"`
	Recent   float64 `json:"total30dVND"`
	Prior    float64 `json:"prior30dVND"`
}

func spendingPatterns(d finance.Data, now time.Time) []spendingPattern {
	day := func(n int) string { return now.AddDate(0, 0, -n).Format("2006-01-02") }
	today, start, recent, prior := day(0), day(89), day(29), day(59)
	byCategory := map[string]spendingPattern{}
	for _, row := range d.CashTransactions() {
		if row.Spending() == 0 || row.Date < start || row.Date > today || row.Category == "" {
			continue
		}
		v := byCategory[row.Category]
		v.Category = row.Category
		if row.RefundOf == "" {
			v.Count++
		}
		v.Average += row.Spending()
		if row.Date >= recent {
			v.Recent += row.Spending()
		} else if row.Date >= prior {
			v.Prior += row.Spending()
		}
		byCategory[row.Category] = v
	}
	var top []spendingPattern
	for _, v := range byCategory {
		if v.Count < 2 || v.Average <= 0 {
			continue
		}
		v.Average = math.Round(v.Average / float64(v.Count))
		top = append(top, v)
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Count == top[j].Count {
			return top[i].Category < top[j].Category
		}
		return top[i].Count > top[j].Count
	})
	return top[:min(len(top), 6)]
}
