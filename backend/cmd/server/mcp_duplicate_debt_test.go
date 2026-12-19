package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
)

func TestRemoveDuplicateDebt(t *testing.T) {
	d := finance.Empty()
	a := finance.Debt{ID: "a", Name: "Historical loan", Kind: "bank", Origin: "opening_spent", RepaymentType: "installment", Original: 3000, Balance: 3000, APR: 28, DueDay: 29, CreatedAt: "2023-06-29"}
	b := a
	b.ID = "b"
	b.Name = "Confirmed lender"
	b.Kind = "installment"
	d.Debts = []finance.Debt{a, b}
	args := map[string]any{"duplicateDebtId": "a", "keepDebtId": "b", "reason": "confirmed duplicate", "confirmed": true, "requestKey": "duplicate-test"}
	args["confirmed"] = false
	if _, err := applyMCPWrite(&d, "remove_duplicate_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("unconfirmed deletion")
	}
	args["confirmed"] = true
	d.Debts[0].APR = 29
	if _, err := applyMCPWrite(&d, "remove_duplicate_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("mismatched debt removed")
	}
	d.Debts[0] = a
	d.Payments = []finance.Payment{{ID: "p", DebtID: "a", Date: "2026-12-01", Interest: 50}}
	if _, err := applyMCPWrite(&d, "remove_duplicate_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("linked debt removed")
	}
	d.Payments = nil
	d.Debts[0].FixedPlan = &finance.FixedPlan{Months: 3, LastPayment: 1000}
	if _, err := applyMCPWrite(&d, "remove_duplicate_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("removed fixed plan")
	}
	d.Debts[0].FixedPlan = nil
	if _, err := applyMCPWrite(&d, "remove_duplicate_debt", args, "unused", "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	if len(d.Debts) != 1 || d.Debts[0].ID != "b" || d.Debts[0].Balance != 3000 || len(d.Payments) != 0 || len(d.Transactions) != 0 {
		t.Fatal("incorrect debt correction")
	}
}
