package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
)

func TestSettledFinancingCosts(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "paid", Name: "Visa", Kind: "card", CreatedAt: "2025-01-01", Original: 1e6, DueDay: 15}}
	d.Payments = []finance.Payment{{ID: "first", DebtID: "paid", Date: "2025-01-15", Principal: 1e6}}
	a := &server{aiKey: "test"}
	rev := int64(1)
	propose := func(args string) aiProposal {
		t.Helper()
		p, err := a.runAITool(nil, session{}, d, nil, nil, aiCall{Name: "record_debt_payment", revision: &rev, Arguments: args}, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	const fee = `{"debtId":"paid","date":"2025-02-01","principal":0,"interest":0,"fee":300000}`
	const interest = `{"debtId":"paid","date":"2025-02-02","principal":0,"interest":25000,"fee":0}`
	for key, args := range map[string]string{"fee": fee, "interest": interest} {
		p := propose(args)
		if p.Action == nil {
			t.Fatal(p.Message)
		}
		if _, err := applyMCPWrite(&d, p.Action.Name, p.Action.Args, key, "2025-02-03"); err != nil {
			t.Fatal(err)
		}
	}
	cost := paymentsByDebt(d.Payments)["paid"]
	if cost.Total != 325000 || cost.Rollover != 0 || d.Debts[0].Balance != 0 || len(d.Transactions) != 0 || len(d.Payments) != 3 {
		t.Fatal(cost, d)
	}
	if p := propose(`{"debtId":"paid","principal":1,"interest":0,"fee":0}`); p.Action != nil || !strings.Contains(p.Message, "gốc") {
		t.Fatal(p)
	}
	d.Debts[0].InterestFree = true
	if p := propose(interest); p.Action != nil || !strings.Contains(p.Message, "không lãi") {
		t.Fatal(p)
	}
	d.Debts[0].InterestFree = false
	d.Debts = append(d.Debts, finance.Debt{ID: "active", Name: "Visa", Kind: "card", Original: 2e6, Balance: 2e6, CreatedAt: "2025-02-01", DueDay: 22})
	if p := propose(fee); p.Action != nil || p.Message != debtChoices(d.Debts, payDebt) {
		t.Fatal(p)
	}
}
