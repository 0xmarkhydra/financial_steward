package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestCardStatementMinimumAndRolloverAreSeparate(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "card", Name: "STAC", Kind: "card", Original: 16000000, Balance: 14971000, Minimum: 288000, DueDay: 14, CreatedAt: "2026-12-12"}}
	d.Payments = []finance.Payment{{ID: "payment", DebtID: "card", Date: "2026-12-14", Period: "2026-12", Principal: 1029000}}
	d.Rollovers = []finance.Rollover{{ID: "legacy-roll", DebtID: "card", Kind: "card", DueDate: "2026-12-14", Amount: 16000000, Fee: 288000, Funding: "own", Status: "planned"}}
	args := map[string]any{"debtId": "card", "period": "2026-12", "dueDate": "2026-12-14", "overdueDate": "2026-12-19", "statementBalance": float64(15690531), "minimumDue": float64(1264000), "method": "minimum", "requestKey": "statement-test-1"}
	if _, err := applyMCPWrite(&d, "set_card_statement", args, "statement", "2026-12-14"); err != nil {
		t.Fatal(err)
	}
	if len(d.Payments) != 1 || d.Debts[0].Balance != 14971000 {
		t.Fatal("statement changed actual cash or balance")
	}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	read := func() map[string]float64 {
		t.Helper()
		raw, err := json.Marshal(mcpFinanceOutputAt(d, "list_upcoming_payments", now).(map[string]any)["deadlines"])
		if err != nil {
			t.Fatal(err)
		}
		var rows []struct {
			Kind   string
			Amount float64
		}
		if err = json.Unmarshal(raw, &rows); err != nil {
			t.Fatal(err)
		}
		out := map[string]float64{}
		for _, r := range rows {
			out[r.Kind] += r.Amount
		}
		return out
	}
	if r := read(); len(r) != 1 || r["card_minimum"] != 235000 {
		t.Fatalf("expected only 235000 due, got %#v", r)
	}
	args["method"] = "rollover"
	args["rolloverFee"] = float64(280000)
	args["requestKey"] = "statement-test-2"
	if _, err := applyMCPWrite(&d, "set_card_statement", args, "statement2", "2026-12-14"); err != nil {
		t.Fatal(err)
	}
	if len(d.Debts[0].CardStatements) != 1 || len(d.Payments) != 1 {
		t.Fatal("statement not upserted")
	}
	if r := read(); len(r) != 2 || r["card_bank_minimum_check"] != 235000 || r["card_rollover_fee"] != 280000 {
		t.Fatalf("wrong rollover projection: %#v", r)
	}
	pay := map[string]any{"debtId": "card", "principal": float64(0), "interest": float64(0), "fee": float64(280000), "date": "2026-12-14", "period": "2026-12", "cardMethod": "rollover", "requestKey": "rollover-fee-1"}
	if _, err := applyMCPWrite(&d, "record_debt_payment", pay, "fee", "2026-12-14"); err != nil {
		t.Fatal(err)
	}
	if r := read(); len(r) != 1 || r["card_bank_minimum_check"] != 235000 {
		t.Fatalf("service fee credited to bank incorrectly: %#v", r)
	}
	if d.Debts[0].Balance != 14971000 {
		t.Fatal("rollover fee reduced principal")
	}
	pay["principal"] = float64(235000)
	pay["fee"] = float64(0)
	pay["cardMethod"] = "minimum"
	pay["requestKey"] = "minimum-payment-2"
	if _, err := applyMCPWrite(&d, "record_debt_payment", pay, "second-payment", "2026-12-14"); err != nil {
		t.Fatal(err)
	}
	if r := read(); len(r) != 0 {
		t.Fatalf("settled minimum still pending: %#v", r)
	}
	if d.Debts[0].Balance != 14736000 {
		t.Fatal("incorrect principal")
	}
	if flow := finance.CashMovement(d, "2026-12-14", "2026-12-14"); flow.Net != -1544000 {
		t.Fatalf("actual cash double counted: %#v", flow)
	}
}

func TestCardStatementRejectsInvalidPeriodAndNonCard(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 2000000, Balance: 2000000, DueDay: 14, CreatedAt: "2026-12-01"}}
	args := map[string]any{"debtId": "loan", "period": "2026-12", "dueDate": "2026-12-14", "statementBalance": float64(1000000), "minimumDue": float64(50000), "method": "minimum", "requestKey": "statement-invalid"}
	if _, err := applyMCPWrite(&d, "set_card_statement", args, "s", "2026-12-14"); err == nil {
		t.Fatal("accepted non-card")
	}
	d.Debts[0].Kind = "card"
	args["dueDate"] = "2027-01-14"
	if _, err := applyMCPWrite(&d, "set_card_statement", args, "s", "2026-12-14"); err == nil {
		t.Fatal("accepted mismatched period")
	}
}
