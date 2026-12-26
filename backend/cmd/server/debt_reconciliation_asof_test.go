package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
)

func TestDebtReconciliationAsOfReversesOnlyLaterSnapshotsAndPayments(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 30000000, Balance: 28500000, CreatedAt: "2026-11-01"}}
	d.Payments = []finance.Payment{{ID: "p", DebtID: "loan", Date: "2027-01-01", Principal: 500000}}
	d.DebtReconciliations = []finance.DebtReconciliation{
		{ID: "r1", DebtID: "loan", AsOf: "2026-12-23", Before: 30000000, After: 29500000, Source: "statement"},
		{ID: "r2", DebtID: "loan", AsOf: "2027-01-02", Before: 29000000, After: 28500000, Source: "statement"},
	}
	for _, tc := range []struct{ date string; want float64 }{
		{"2026-12-22", 30000000}, {"2026-12-23", 29500000}, {"2027-01-01", 29000000}, {"2027-01-02", 28500000},
	} {
		if got := debtBalanceAt(d, d.Debts[0], tc.date); got != tc.want { t.Errorf("balance %s: got %v, want %v", tc.date, got, tc.want) }
		if got := paymentsThrough(d, tc.date).Debts[0].Balance; got != tc.want { t.Errorf("snapshot %s: got %v, want %v", tc.date, got, tc.want) }
		snapshot := paymentsThrough(d, tc.date)
		if got := paymentsThrough(snapshot, tc.date).Debts[0].Balance; got != tc.want { t.Errorf("repeat snapshot %s: got %v, want %v", tc.date, got, tc.want) }
	}
}
