package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestInstallmentMCP(t *testing.T) {
	d := finance.Empty()
	d.Debts = append(d.Debts, finance.Debt{ID: "loan", Name: "Example", Kind: "installment", Original: 3000, Balance: 3000, APR: 63, Minimum: 1800, DueDay: 10, CreatedAt: "2026-12-10"})
	rows := []any{map[string]any{"date": "2027-01-10", "principal": float64(1500), "interest": float64(300), "fee": float64(0)}, map[string]any{"date": "2027-02-10", "principal": float64(1500), "interest": float64(100), "fee": float64(0)}}
	_, err := applyMCPWrite(&d, "set_debt_installments", map[string]any{"debtId": "loan", "installments": rows, "requestKey": "schedule-one"}, "id", "2026-12-12")
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyMCPWrite(&d, "set_debt_payoff_terms", map[string]any{"debtId": "loan", "percent": float64(5), "verified": false, "source": "Example assumption", "requestKey": "terms-one"}, "id", "2026-12-12")
	if err != nil {
		t.Fatal(err)
	}
	q := finance.EstimatePayoff(d.Debts[0], map[string]any{})
	if q["estimatedFee"] != float64(150) || q["feeVerified"] != false || q["estimatedTotal"] != nil {
		t.Fatal(q)
	}
	q = finance.EstimatePayoff(d.Debts[0], map[string]any{"accruedInterest": float64(20), "otherFees": float64(0)})
	if q["estimatedTotal"] != float64(3170) {
		t.Fatal(q)
	}
	_, err = applyMCPWrite(&d, "record_debt_payment", map[string]any{"debtId": "loan", "principal": float64(1500), "interest": float64(300), "fee": float64(0), "period": "2027-01", "date": "2027-01-10", "requestKey": "payment-one"}, "p", "2027-01-12")
	if err != nil {
		t.Fatal(err)
	}
	if finance.InstallmentRemaining(d.Debts[0], d.Debts[0].Installments[0], d.Payments) != 0 {
		t.Fatal("paid installment remains")
	}
	now := time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC)
	got := mcpFinanceOutputAt(d, "list_upcoming_payments", now)
	encoded, err := json.Marshal(got)
	if err != nil || !strings.Contains(string(encoded), `"amount":1600`) || strings.Contains(string(encoded), `"date":"2027-01-10"`) || strings.Contains(string(encoded), `"kind":"recurring_estimate"`) {
		t.Fatal(string(encoded), err)
	}
	if finance.InstallmentRemaining(d.Debts[0], d.Debts[0].Installments[1], d.Payments) != 1600 {
		t.Fatal("last payment not exact")
	}
	bad := d.Debts[0]
	bad.Installments = append([]finance.Installment(nil), bad.Installments...)
	bad.Installments[1].Principal = 1
	if finance.ValidateInstallmentTerms(bad) == nil {
		t.Fatal("invalid principal accepted")
	}
}
func TestTwoInstallmentsInMonth(t *testing.T) {
	d := finance.Debt{ID: "same", Original: 3000, Balance: 1500, CreatedAt: "2026-10-03", Installments: []finance.Installment{{Date: "2027-11-03", Principal: 1500, Interest: 100}, {Date: "2027-11-27", Principal: 1500, Interest: 50}}}
	if err := finance.ValidateInstallmentTerms(d); err != nil {
		t.Fatal(err)
	}
	paid := []finance.Payment{{DebtID: "same", Period: "2027-11", Principal: 1500, Interest: 100}}
	if finance.InstallmentRemaining(d, d.Installments[0], paid) != 0 || finance.InstallmentRemaining(d, d.Installments[1], paid) != 1550 {
		t.Fatal("double allocation")
	}
	d.Installments[1].Date = d.Installments[0].Date
	if finance.ValidateInstallmentTerms(d) == nil {
		t.Fatal("duplicate date accepted")
	}
}
