package main

import (
	"math"
	"slices"
	"strings"

	"financialsteward/backend/internal/finance"
)

// A repayment can also sit in the calendar as a planned cash flow entered by
// hand. The two are unlinked, so a paid instalment stayed overdue and counted
// twice. Close it only when lender, month and amount point to exactly one plan.
func matchDebtPlan(d finance.Data, p finance.Payment) int {
	if p.CardMethod == "rollover" || len(p.Date) < 7 {
		return -1
	}
	var debt finance.Debt
	for _, v := range d.Debts {
		if v.ID == p.DebtID {
			debt = v
		}
	}
	names := debtPlanNames(debt)
	if len(names) == 0 {
		return -1
	}
	month := p.Period
	if month == "" {
		month = p.Date[:7]
	}
	total, found := p.Principal+p.Interest+p.Fee, -1
	for i, plan := range d.CashPlans {
		if plan.Status != "planned" || plan.Direction != "out" || !strings.HasPrefix(plan.DueDate, month) ||
			math.Abs(plan.Amount-total) > plan.Amount*.05 || !titleNames(plan.Title, names) ||
			strings.Contains(planWords(plan.Title), " phuong ") { // Savings circles have their own ledger.
			continue
		}
		// Another open debt with the same lender could own this plan, unless
		// only the paid debt's own description appears in the title.
		described := titleDescribes(plan.Title, debt)
		for _, v := range d.Debts {
			if v.ID != debt.ID && v.Balance > 0 && titleNames(plan.Title, debtPlanNames(v)) &&
				(!described || titleDescribes(plan.Title, v)) {
				return -1
			}
		}
		if found >= 0 {
			return -1
		}
		found = i
	}
	return found
}

// The lender, and the part of the debt name before its description.
func debtPlanNames(v finance.Debt) []string {
	var names []string
	for _, raw := range []string{v.Lender, strings.Split(v.Name, " – ")[0]} {
		if name := planWords(raw); len(name) > 4 {
			names = append(names, name)
		}
	}
	return names
}

// titleDescribes looks for "khoản vay 2023" of "Shinhan – khoản vay 2023".
func titleDescribes(title string, v finance.Debt) bool {
	_, detail, _ := strings.Cut(v.Name, " – ")
	detail, _, _ = strings.Cut(detail, "(")
	words := planWords(detail)
	return len(words) > 4 && strings.Contains(planWords(title), words)
}

func planWords(s string) string {
	return " " + strings.Join(strings.FieldsFunc(searchText(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), " ") + " "
}

func titleNames(title string, names []string) bool {
	text := planWords(title)
	return slices.ContainsFunc(names, func(name string) bool { return strings.Contains(text, name) })
}

func closeDebtPlan(d *finance.Data, p finance.Payment) {
	if i := matchDebtPlan(*d, p); i >= 0 {
		d.CashPlans = slices.Clone(d.CashPlans)
		v := &d.CashPlans[i]
		v.Status, v.CompletedAt, v.LinkedTransactionID = "completed", p.Date, p.ID
	}
}

func reopenDebtPlan(d *finance.Data, paymentID string) {
	d.CashPlans = slices.Clone(d.CashPlans)
	for i := range d.CashPlans {
		if v := &d.CashPlans[i]; v.LinkedTransactionID == paymentID {
			v.Status, v.CompletedAt, v.LinkedTransactionID = "planned", "", ""
		}
	}
}

// closedDebtPlan names the calendar entry a payment settles, for its preview and receipt.
func closedDebtPlan(d finance.Data, paymentID string) string {
	for _, v := range d.CashPlans {
		if v.LinkedTransactionID == paymentID {
			return "Đóng lịch dự kiến: " + v.Title + " · " + vnd(v.Amount)
		}
	}
	return ""
}
