package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
)

func TestUpdateDebtMetadata(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "legacy", Name: "Historical debt", Kind: "personal", Original: 50000000, Balance: 50000000, APR: 36, Minimum: 1500000, DueDay: 10, CreatedAt: "2026-12-12", Note: "Original note"}}
	args := map[string]any{"debtId": "legacy", "origin": "opening_spent", "repaymentType": "interest_only", "reason": "confirmed old debt", "confirmed": true, "requestKey": "update-key-1"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	got := d.Debts[0]
	if len(d.Debts) != 1 || got.ID != "legacy" || got.Origin != "opening_spent" || got.RepaymentType != "interest_only" || got.Original != 50000000 || got.Balance != 50000000 || got.Minimum != 1500000 || got.Note != "Original note" || got.CashReceived != 0 || len(d.Transactions) != 0 || len(d.Payments) != 0 {
		t.Fatalf("unexpected update: %+v", got)
	}
	args["confirmed"] = false
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted unconfirmed update")
	}
	args["confirmed"] = true
	args["debtId"] = "missing"
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted missing debt")
	}
	args["debtId"] = "legacy"
	d.Debts[0].Origin = "new_cash"
	d.Debts[0].CashReceived = 50000000
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted reclassifying cash disbursement")
	}
	if d.Debts[0].Origin != "new_cash" {
		t.Fatal("rejected update mutated debt")
	}
}
func TestRenameDebtPreservesFinancialData(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "existing", Name: "Old label", Lender: "Old lender", Kind: "personal", Original: 50000000, Balance: 50000000, APR: 36, Minimum: 1500000, DueDay: 10, CreatedAt: "2026-12-12", RepaymentType: "interest_only"}}
	before := d.Debts[0]
	args := map[string]any{"debtId": "existing", "name": "New label", "lender": "New lender", "confirmed": true, "reason": "confirmed correction", "requestKey": "rename-existing"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	got := d.Debts[0]
	if len(d.Debts) != 1 || got.Name != "New label" || got.Lender != "New lender" || got.ID != before.ID || got.Original != before.Original || got.Balance != before.Balance || got.APR != before.APR || got.Minimum != before.Minimum || got.DueDay != before.DueDay || got.CreatedAt != before.CreatedAt || len(d.Payments) != 0 || len(d.Transactions) != 0 {
		t.Fatal("rename changed financial data")
	}
	args["name"] = " "
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted blank name")
	}
}
