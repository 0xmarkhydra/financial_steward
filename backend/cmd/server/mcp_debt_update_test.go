package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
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

func TestFixedInterestSchedule(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"name": "Ích Z", "amount": 1e9, "kind": "personal", "dueDay": 15.0, "interestExpected": 5e6, "requestKey": "fixed-test-1"}
	if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2026-12-18"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if len(paymentSchedule(d, now, true)) != 0 || !strings.Contains(debtReceipt(d.Debts[0]), "5.000.000 ₫/tháng · ngày 15") {
		t.Fatal(d.Debts)
	}
	d.Payments = []finance.Payment{{ID: "p", DebtID: "loan", Date: "2027-01-02", Principal: 2e6, Interest: 1e6, Fee: 50000}}
	rows := paymentSchedule(d, now.AddDate(0, 1, -15), true)
	if len(rows) != 1 || rows[0].Date != "2027-01-15" || rows[0].Amount != 4e6 {
		t.Fatal(rows)
	}
	change := map[string]any{"debtId": "loan", "confirmed": true, "reason": "correction", "interestExpected": 4e6, "dueDay": 16.0, "requestKey": "fixed-test-2"}
	d.Payments = nil
	if _, err := applyMCPWrite(&d, "update_debt", change, "unused", "2026-12-18"); err != nil || len(d.Debts) != 1 || d.Debts[0].InterestExpected != 4e6 || d.Debts[0].DueDay != 16 {
		t.Fatal(err, d.Debts)
	}
}

func TestAskOnlyMissingDetails(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{Name: "Ích Z", Balance: 1e9, DueDay: 15}}
	cash := 2e6
	answer := monthlyReply(d, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), &cash)
	if !strings.Contains(answer, "Ích Z") || !strings.Contains(answer, "bao nhiêu?") || strings.Contains(answer, "dư khoảng") {
		t.Fatal(answer)
	}
	a := server{}
	reply, err := a.runAITool(nil, session{}, d, nil, nil, aiCall{Name: "record_transaction", Arguments: `{"type":"expense","amount":85000}`}, nil, "")
	if err != nil || reply.Action != nil || !strings.Contains(reply.Message, "85.000 ₫") || !strings.Contains(reply.Message, "việc gì?") {
		t.Fatal(err, reply)
	}
}
