package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
)

func TestDebtReconciliationPostsNoCash(t *testing.T) {
	d, err := finance.Decode([]byte(`{"version":1,"debts":[{"id":"d","name":"Loan","kind":"bank","original":30000000,"balance":29501270,"dueDay":1,"createdAt":"2026-11-01"}],"transactions":[],"payments":[],"budgets":[],"preferences":{"strategy":"avalanche"},"debtReconciliations":[{"id":"r","debtId":"d","asOf":"2026-12-23","before":30000000,"after":29501270,"source":"bank statement"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	b := postings(d)
	if !reconciles(d, b) {
		t.Fatalf("statement adjustment missing from balanced ledger: %+v", b)
	}
	row, ok := b[leg{"debt_reconciliation", "r", "principal"}]
	if !ok || row.Debit != "debt:d" || row.Credit != "equity:debt_reconciliation" || row.Amount != 498730 || row.Day != "2026-12-23" {
		t.Fatalf("incorrect adjustment posting: %+v", row)
	}
	for _, p := range b {
		if p.Debit == "cash:" || p.Credit == "cash:" {
			t.Fatalf("adjustment created cash movement: %+v", p)
		}
	}
}
