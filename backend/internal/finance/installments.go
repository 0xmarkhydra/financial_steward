package finance

import (
	"fmt"
	"math"
	"strings"
)

// FixedPlan is the agreed monthly cash flow at entry, not a principal allocation.
type FixedPlan struct {
	Months              int     `json:"months"`
	LastPayment         float64 `json:"lastPayment"`
	Fees                float64 `json:"fees"`
	EstimatedAnnualRate float64 `json:"estimatedAnnualRate"`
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

func ValidateInstallmentTerms(d Debt) error {
	if p := d.FixedPlan; p != nil {
		total := p.Total(d.Minimum)
		if p.Months < 1 || p.Months > 600 || d.Kind == "card" || d.RepaymentType != "installment" ||
			d.Original <= 0 || d.Minimum <= 0 || !amount(p.LastPayment) || p.LastPayment <= 0 ||
			!amount(p.Fees) || !amount(total) || total-p.Fees < d.Original ||
			(d.InterestFree && total-p.Fees != d.Original) || len(d.Installments) > 0 {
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
	return math.Max(0, r.Principal-p) + math.Max(0, r.Interest-i) + math.Max(0, r.Fee-f)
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
