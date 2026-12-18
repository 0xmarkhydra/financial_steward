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

func TestFixedPlanLastMonthAndPartialPayments(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"requestKey": "plan-001", "name": "Shinhan", "kind": "bank", "amount": 3e6, "minimum": 2e6, "fixedPayment": 2e6, "lastPayment": 1.5e6, "remainingPayments": 2.0, "includedFees": 0.0, "repaymentType": "installment", "dueDay": 31.0, "date": "2026-10-10"}
	if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2027-01-31"); err != nil {
		t.Fatal(err)
	}
	if d.Debts[0].FixedPlan.FirstDueDate != "2027-01-31" {
		t.Fatal(d.Debts[0])
	}
	for _, p := range []struct {
		period              string
		principal, interest float64
	}{{"2027-01", 1.8e6, 2e5}, {"2027-02", 4e5, 1e5}} {
		_, err := applyMCPWrite(&d, "record_debt_payment", map[string]any{"debtId": "loan", "principal": p.principal, "interest": p.interest, "fee": 0.0, "period": p.period, "requestKey": "pay-" + p.period}, p.period, "2027-02-20")
		if err != nil {
			t.Fatal(err)
		}
	}
	feb := time.Date(2027, 2, 20, 0, 0, 0, 0, time.UTC)
	for _, calendar := range []bool{true, false} {
		rows := paymentSchedule(d, feb, calendar)
		if len(rows) != 1 || rows[0].Date != "2027-02-28" || rows[0].Amount != 1e6 {
			t.Fatal(rows)
		}
	}
	if rows := paymentSchedule(d, feb.AddDate(0, 1, 0), true); len(rows) != 0 {
		t.Fatal(rows)
	}
	if got := monthlyReply(d, feb.AddDate(0, 1, 0), nil); !strings.Contains(got, "800.000 ₫ tiền gốc") || !strings.Contains(got, "lịch trả mới") {
		t.Fatal(got)
	}
	if got := mcpFinanceOutputAt(d, "get_financial_summary", feb).(map[string]any)["monthlyDebtMinimum"]; got != 1.5e6 {
		t.Fatal(got)
	}
	d.Debts[0].FixedPlan = nil
	d.Debts[0].Balance = 4e5
	d.Payments = []finance.Payment{{DebtID: "loan", Principal: 6e5, Date: "2027-02-10"}}
	rows := paymentSchedule(d, feb, true)
	if len(rows) != 1 || rows[0].Amount != 4e5 {
		t.Fatal(rows)
	}
}

func TestScheduleAnnualRate(t *testing.T) {
	d := finance.Debt{ID: "test", Kind: "bank", Original: 3000000, Balance: 1500000, DueDay: 31, CreatedAt: "2028-01-31", Installments: []finance.Installment{
		{Date: "2028-02-29", Principal: 1500000, Interest: 30000, Fee: 80000},
		{Date: "2028-03-31", Principal: 1500000, Interest: 15000, Fee: 20000},
	}}
	if got := scheduleTerms(d); !strings.Contains(got, "12,00%/năm") || !strings.Contains(got, "45.000 ₫") {
		t.Fatal(got)
	}
	if left, ok := remainingInterest(d, []finance.Payment{{DebtID: "test", Interest: 30000, Fee: 80000}}); !ok || left != 15000 {
		t.Fatal(left, ok)
	}
	book := finance.Empty()
	book.Debts = []finance.Debt{d}
	book.Payments = []finance.Payment{{DebtID: "test", Date: "2028-02-29", Principal: 1500000, Interest: 110000}}
	for _, calendar := range []bool{true, false} {
		rows := paymentSchedule(book, time.Date(2028, 2, 10, 0, 0, 0, 0, time.UTC), calendar)
		if len(rows) == 0 || rows[0].Amount != 80000 {
			t.Fatal("excess interest cannot pay fee", rows)
		}
	}
	d.APR = 18
	if !strings.Contains(scheduleTerms(d), "18%/năm") {
		t.Fatal(scheduleTerms(d))
	}
	d.APR = 0
	d.Installments[1].Date = "2028-04-30"
	if debtRate(d) != "" {
		t.Fatal("assumed monthly schedule")
	}
}
