package finance

import (
	"fmt"
	"math"
	"strings"
)

func ValidateInstallmentTerms(d Debt) error {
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
