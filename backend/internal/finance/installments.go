package finance

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// PriorPaid separates settled periods from the replacement schedule.
type PriorPaid struct {
	Principal float64 `json:"principal"`
	Interest  float64 `json:"interest"`
	Fee       float64 `json:"fee"`
}

// DueDayChange applies to a contractual monthly period, not the payment date.
type DueDayChange struct {
	ChangedOn string `json:"changedOn,omitempty"`
	FromMonth string `json:"fromMonth"`
	Day       int    `json:"day"`
}

func (d Debt) DueDayForMonth(month time.Time) int {
	if len(d.DueDayHistory) == 0 {
		return d.DueDay
	}
	day := d.DueDayHistory[0].Day
	key := month.Format("2006-01")
	for _, change := range d.DueDayHistory {
		if change.FromMonth > key {
			break
		}
		day = change.Day
	}
	return day
}

func (v Payment) BeforePeriod(first string) bool {
	period := v.Period
	if period == "" {
		period = v.Date
	}
	return len(period) >= 7 && len(first) >= 7 && period[:7] < first[:7]
}

func (p *PriorPaid) Add(v Payment) {
	p.Principal += v.Principal
	p.Interest += v.Interest
	p.Fee += v.Fee
}

// FixedPlan is the agreed monthly cash flow at entry, not a principal allocation.
type FixedPlan struct {
	PriorPaid           *PriorPaid `json:"priorPaid,omitempty"`
	FirstDueDate        string     `json:"firstDueDate,omitempty"`
	Months              int        `json:"months"`
	LastPayment         float64    `json:"lastPayment"`
	Fees                float64    `json:"fees"`
	PeriodicFee         float64    `json:"periodicFee,omitempty"`
	EstimatedAnnualRate float64    `json:"estimatedAnnualRate"`
}

func (p FixedPlan) Principal(original float64) float64 {
	if p.PriorPaid != nil {
		return original - p.PriorPaid.Principal
	}
	return original
}

func (p FixedPlan) Total(payment float64) float64 {
	return float64(p.Months-1)*payment + p.LastPayment
}

// Nominal annual rate (12 × monthly IRR). Assume the first payment is a
// month away. Without dated fee rows, allocate fees pro rata to installments.
func (p FixedPlan) AnnualRate(principal, payment float64) float64 {
	total := p.Total(payment)
	if principal <= 0 || total-p.Fees <= principal {
		return 0
	}
	net := (total - p.Fees) / total
	if p.PeriodicFee > 0 {
		payment -= p.PeriodicFee
		p.LastPayment -= p.PeriodicFee
		net = 1
	}
	lo, hi := 0.0, (total-p.Fees)/principal
	for i := 0; i < 80; i++ {
		r := (lo + hi) / 2
		exponent := -float64(p.Months-1) * math.Log1p(r)
		pv := net * (payment*(-math.Expm1(exponent))/r + p.LastPayment*math.Exp(exponent)/(1+r))
		if pv > principal {
			lo = r
		} else {
			hi = r
		}
	}
	return math.Round(hi*120000) / 100
}

// Clamp the original due day independently each month (31 Jan, 28 Feb, 31 Mar).
func DueInMonth(month time.Time, day int) string {
	last := time.Date(month.Year(), month.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	return time.Date(month.Year(), month.Month(), min(day, last.Day()), 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

func FirstDueDate(start string, day int) string {
	t, err := time.Parse(time.DateOnly, start)
	if err != nil || day < 1 || day > 31 {
		return ""
	}
	if due := DueInMonth(t, day); due >= start {
		return due
	}
	return DueInMonth(time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC), day)
}

// FixedMonth returns the zero-based period, or a negative value before the plan.
func (d Debt) FixedMonth(month time.Time) int {
	if d.FixedPlan == nil {
		return -1
	}
	first := d.FixedPlan.FirstDueDate
	if first == "" {
		created, _ := time.Parse(time.DateOnly, d.CreatedAt)
		first = FirstDueDate(d.CreatedAt, d.DueDayForMonth(created))
	}
	t, err := time.Parse(time.DateOnly, first)
	if err != nil {
		return -1
	}
	return (month.Year()-t.Year())*12 + int(month.Month()-t.Month())
}

func (d Debt) StatementEnded(month time.Time) bool {
	s := d.Statement
	if s == nil {
		return false
	}
	first, err := time.Parse(time.DateOnly, s.NextDueDate)
	if err != nil {
		return false
	}
	index := (month.Year()-first.Year())*12 + int(month.Month()-first.Month())
	return index >= s.TotalPeriods-s.PaidPeriods
}

// MonthlyDue is before payments for the selected period. Balance is already
// net of principal payments, so add this period's principal back before capping.
func (d Debt) MonthlyDue(month time.Time, paidPrincipal float64) float64 {
	if s := d.Statement; s != nil {
		period := month.Format("2006-01")
		if period < s.NextDueDate[:7] || d.StatementEnded(month) {
			return 0
		}
		if period == s.NextDueDate[:7] {
			return s.NextAmount
		}
	}
	if p := d.FixedPlan; p != nil {
		index := d.FixedMonth(month)
		if index < 0 || index >= p.Months {
			return 0
		}
		if index == p.Months-1 {
			return p.LastPayment
		}
		return d.Minimum
	}
	if len(d.Installments) > 0 {
		total := 0.0
		for _, row := range d.Installments {
			if strings.HasPrefix(row.Date, month.Format("2006-01")) {
				total += row.Principal + row.Interest + row.Fee
			}
		}
		return total
	}
	if d.RepaymentType == "interest_only" {
		return d.Minimum
	}
	return min(d.Minimum, d.Balance+paidPrincipal)
}

func ValidateInstallmentTerms(d Debt) error {
	prevMonth := ""
	for _, change := range d.DueDayHistory {
		month, err := time.Parse("2006-01", change.FromMonth)
		if err != nil || month.Format("2006-01") != change.FromMonth || change.FromMonth <= prevMonth || change.Day < 1 || change.Day > 31 || d.RepaymentType != "installment" {
			return fmt.Errorf("invalid due day history")
		}
		if change.ChangedOn != "" && (!validDate(change.ChangedOn) || change.ChangedOn < d.CreatedAt || change.ChangedOn > DueInMonth(month, change.Day)) {
			return fmt.Errorf("invalid schedule change date")
		}
		prevMonth = change.FromMonth
	}
	if len(d.DueDayHistory) > 0 && (len(d.CreatedAt) < 7 || d.DueDayHistory[0].FromMonth != d.CreatedAt[:7] || d.DueDayHistory[len(d.DueDayHistory)-1].Day != d.DueDay) {
		return fmt.Errorf("invalid due day history")
	}
	if p := d.FixedPlan; p != nil {
		firstDate, _ := time.Parse(time.DateOnly, p.FirstDueDate)
		if first := p.FirstDueDate; first != "" && (!validDate(first) || first < d.CreatedAt || FirstDueDate(first, d.DueDayForMonth(firstDate)) != first) {
			return fmt.Errorf("invalid first installment date")
		}
		principal := p.Principal(d.Original)
		if prior := p.PriorPaid; prior != nil && (p.FirstDueDate == "" || !amount(prior.Principal) || !amount(prior.Interest) || !amount(prior.Fee) || principal <= 0 || principal < d.Balance) {
			return fmt.Errorf("invalid prior installment payments")
		}
		total := p.Total(d.Minimum)
		if p.Months < 1 || p.Months > 600 || d.Kind == "card" || d.RepaymentType != "installment" ||
			d.Original <= 0 || d.Minimum <= 0 || !amount(p.LastPayment) || p.LastPayment <= 0 ||
			!amount(p.PeriodicFee) || (p.PeriodicFee > 0 && (p.PeriodicFee*float64(p.Months) != p.Fees || p.PeriodicFee >= min(d.Minimum, p.LastPayment))) ||
			!amount(p.Fees) || !amount(total) || total-p.Fees < principal ||
			(d.InterestFree && total-p.Fees != principal) || len(d.Installments) > 0 {
			return fmt.Errorf("invalid fixed installment plan")
		}
	}
	if len(d.Installments) > 600 {
		return fmt.Errorf("too many installments")
	}
	prev := d.CreatedAt
	sum := 0.0
	for _, r := range d.Installments {
		if (d.InterestFree && r.Interest > 0) || !validDate(r.Date) || r.Date <= prev || !amount(r.Principal) || !amount(r.Interest) || !amount(r.Fee) || r.Principal+r.Interest+r.Fee <= 0 {
			return fmt.Errorf("invalid installment schedule")
		}
		if len(d.DueDayHistory) > 1 && r.Date[:7] >= d.DueDayHistory[1].FromMonth {
			month, _ := time.Parse(time.DateOnly, r.Date)
			if DueInMonth(month, d.DueDayForMonth(month)) != r.Date {
				return fmt.Errorf("installment conflicts with due day history")
			}
		}
		prev = r.Date
		sum += r.Principal
	}
	if len(d.Installments) > 0 && sum != d.Original {
		return fmt.Errorf("installment principal must equal original principal")
	}
	if t := d.PayoffTerms; t != nil {
		if math.IsNaN(t.Percent) || math.IsInf(t.Percent, 0) || t.Percent < 0 || t.Percent > 100 || strings.TrimSpace(t.Source) == "" || len(t.Source) > 2000 {
			return fmt.Errorf("invalid payoff terms")
		}
	}
	return nil
}

func InstallmentRemaining(d Debt, r Installment, payments []Payment) float64 {
	left := InstallmentRemainingParts(d, r, payments)
	return left.Principal + left.Interest + left.Fee
}

func InstallmentRemainingParts(d Debt, r Installment, payments []Payment) Installment {
	if d.Statement != nil && r.Date[:7] < d.Statement.NextDueDate[:7] {
		return Installment{Date: r.Date}
	}
	p, i, f := 0.0, 0.0, 0.0
	for _, v := range payments {
		if v.DebtID != d.ID {
			continue
		}
		period := v.Period
		if period == "" && len(v.Date) >= 7 {
			period = v.Date[:7]
		}
		if period != r.Date[:7] {
			continue
		}
		p += v.Principal
		i += v.Interest
		f += v.Fee
	}
	// Allocate same-month payments component by component to earlier contractual due dates first.
	for _, earlier := range d.Installments {
		if earlier.Date >= r.Date {
			break
		}
		if earlier.Date[:7] != r.Date[:7] {
			continue
		}
		p = math.Max(0, p-earlier.Principal)
		i = math.Max(0, i-earlier.Interest)
		f = math.Max(0, f-earlier.Fee)
	}
	r.Principal = math.Max(0, r.Principal-p)
	r.Interest = math.Max(0, r.Interest-i)
	r.Fee = math.Max(0, r.Fee-f)
	return r
}

func EstimatePayoff(d Debt, args map[string]any) map[string]any {
	out := map[string]any{"currency": "VND", "debtId": d.ID, "principal": d.Balance, "isLenderQuote": false}
	if d.Balance == 0 {
		out["note"] = "Principal is zero; confirm loan closure and any remaining fees with lender"
		return out
	}
	if d.PayoffTerms == nil {
		out["note"] = "Early payoff terms unknown; obtain lender quote"
		return out
	}
	t := d.PayoffTerms
	fee := math.Round(d.Balance * t.Percent / 100)
	out["feePercent"] = t.Percent
	out["feeVerified"] = t.Verified
	out["source"] = t.Source
	out["estimatedFee"] = fee
	i, okI := args["accruedInterest"].(float64)
	f, okF := args["otherFees"].(float64)
	if okI {
		out["accruedInterest"] = i
	}
	if okF {
		out["otherFees"] = f
	}
	if okI && okF {
		out["estimatedTotal"] = d.Balance + fee + i + f
	}
	out["note"] = "Estimate only. Unknown accrued interest and other fees must not be treated as zero; verify lender quote and applicable fee rules."
	return out
}

// ContractRemainder checks a statement against the existing monthly contract.
// It does not infer a principal split for individual fixed payments.
func (d Debt) ContractRemainder(r DebtReconciliation) (PriorPaid, bool) {
	var left PriorPaid
	first, err := time.Parse(time.DateOnly, r.NextDueDate)
	if err != nil || r.PaidPeriods < 0 || r.PaidPeriods >= r.TotalPeriods {
		return left, false
	}
	if p := d.FixedPlan; p != nil {
		if p.PriorPaid != nil || p.Months != r.TotalPeriods || d.FixedMonth(first) != r.PaidPeriods || p.Fees > 0 && p.PeriodicFee == 0 {
			return left, false
		}
		n := p.Months - r.PaidPeriods
		next := d.Minimum
		if n == 1 {
			next = p.LastPayment
		}
		left.Principal = r.After
		left.Fee = float64(n) * p.PeriodicFee
		left.Interest = float64(n-1)*d.Minimum + p.LastPayment - left.Fee - r.After
		return left, next == r.NextAmount && left.Interest >= 0 && left.Interest <= p.Total(d.Minimum)-p.Fees-d.Original && d.Original-r.After <= float64(r.PaidPeriods)*(d.Minimum-p.PeriodicFee)
	}
	if len(d.Installments) != r.TotalPeriods {
		return left, false
	}
	month := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i, row := range d.Installments {
		if len(row.Date) < 7 || row.Date[:7] != month.AddDate(0, i-r.PaidPeriods, 0).Format("2006-01") {
			return left, false
		}
		if i < r.PaidPeriods {
			continue
		}
		if i == r.PaidPeriods && (row.Principal+row.Interest+row.Fee != r.NextAmount || row.Date != DueInMonth(first, d.DueDayForMonth(first))) {
			return left, false
		}
		left.Principal += row.Principal
		left.Interest += row.Interest
		left.Fee += row.Fee
	}
	return left, left.Principal == r.After
}
