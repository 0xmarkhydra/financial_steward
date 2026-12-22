package main

import (
	"testing"

	"financialsteward/backend/internal/finance"
)

func TestTransactionSearchZeroAmountDoesNotReturnOtherAmounts(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "one", Type: "expense", Amount: 100, Date: "2026-01-01"}}
	result, err := searchTransactions(d, map[string]any{"amount": float64(0)})
	if err != nil {
		t.Fatal(err)
	}
	if count := result.(map[string]any)["matchCount"]; count != 0 {
		t.Fatalf("zero amount matched %v transactions, want 0", count)
	}
}
