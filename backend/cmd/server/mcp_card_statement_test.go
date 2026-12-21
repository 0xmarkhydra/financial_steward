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

func TestCardBudgetSeparatesCostsFromPayments(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Essentials = 2e6
	d.Preferences.Reserve = 1e6
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", CreatedAt: "2026-12-01", Balance: 0}}
	d.Payments = []finance.Payment{
		{DebtID: "card", Date: "2026-12-05", Principal: 3e6, Interest: 8e4, Fee: 2e4},
		{DebtID: "card", Date: "2026-11-30", Fee: 1e4},
		{DebtID: "card", Date: "2026-12-20", Fee: 2e4},
	}
	r := mcpFinanceOutputAt(d, "suggest_spending_budget", now).(map[string]any)
	if r["discretionaryMonthlyBudget"] != 6.9e6 || r["cardCostsPaidThisMonth"] != 1e5 {
		t.Fatal(r)
	}
	c := monthlyPlanReply(d, now, nil).report
	if c == nil || *c.Amount != 6.9e6 || c.Rows[3].Label != "Lãi và phí thẻ đã trả" || c.Rows[3].Amount != 1e5 {
		t.Fatal(c)
	}
	d.Debts[0].Balance = 5e6
	d.Debts[0].CardStatements = []finance.CardStatement{{Period: "2026-12", DueDate: "2026-12-25", Method: "rollover", RolloverFee: 2e5, MinimumDue: 5e5, StatementBalance: 5e6}}
	for _, fee := range []float64{0, 8e4, 2e5, 3e5} {
		d.Payments = []finance.Payment{{DebtID: "card", Date: "2026-12-05", Period: "2026-12", CardMethod: "rollover", Fee: fee}}
		r = mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)
		if r["monthlyDebtAllocation"] != max(2e5, fee) || r["cardCostsPaidThisMonth"] != fee {
			t.Fatal(fee, r["monthlyDebtAllocation"])
		}
	}
}

func TestFinancingCostLookup(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "a", Kind: "card", Name: "Thẻ Đỏ"}, {ID: "b", Kind: "card", Name: "Xanh"}, {ID: "c", Kind: "bank", Name: "Đỏ"}}
	d.Payments = []finance.Payment{
		{DebtID: "a", Date: "2024-02-29", Period: "2024-01", Fee: 10000, CardMethod: "rollover"},
		{DebtID: "a", Date: "2024-02-01", Interest: 5000, Principal: 1e6},
		{DebtID: "a", Date: "2024-03-01", Fee: 20000},
		{DebtID: "b", Date: "2024-02-20", Fee: 30000},
		{DebtID: "c", Date: "2024-02-20", Interest: 40000},
	}
	for kind, want := range map[string]float64{"card_costs": 15000, "loan_costs": 40000} {
		args := map[string]any{"kind": kind, "fromDate": "2024-02-01", "toDate": "2024-02-29", "query": "do"}
		if err := validateExtra("list_financial_records", args); err != nil {
			t.Fatal(err)
		}
		result, err := readMCPRecords(d, "list_financial_records", args)
		if err != nil {
			t.Fatal(err)
		}
		rows := result.(map[string]any)["records"].([]productCost)
		if len(rows) != 1 || rows[0].Total != want {
			t.Fatal(rows)
		}
		args["amount"] = float64(123)
		if validateExtra("list_financial_records", args) == nil {
			t.Fatal("ignored amount filter")
		}
	}
	r := financingReport(d, time.Date(2024, 3, 31, 12, 0, 0, 0, spendZone), "card_costs", "last_month").report
	if *r.Amount != 45000 || r.Rows[0].Label != "Xanh" || r.Rows[1].Amount != 15000 {
		t.Fatal(r)
	}
}
