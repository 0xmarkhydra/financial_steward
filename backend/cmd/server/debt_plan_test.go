package main

import (
	"slices"
	"testing"

	"financialsteward/backend/internal/finance"
)

func TestDebtPaymentClosesItsCalendarPlan(t *testing.T) {
	plan := func(id, title, due string, amount float64) finance.CashPlan {
		return finance.CashPlan{ID: id, Title: title, Direction: "out", Amount: amount, DueDate: due, Status: "planned"}
	}
	book := func() finance.Data {
		return finance.Data{Version: 1,
			Debts: []finance.Debt{{ID: "loan", Name: "Shinhan – khoản vay 2023", Lender: "Shinhan", Kind: "installment", RepaymentType: "installment", APR: 28, Balance: 35767362, Original: 35767362, CreatedAt: "2023-06-29", DueDay: 29},
				{ID: "card", Name: "Shinhan – thẻ tín dụng (tạm tính)", Lender: "Shinhan", Kind: "card", Balance: 1, Original: 1, CreatedAt: "2023-06-29", DueDay: 29}},
			Preferences: finance.Preferences{Strategy: "avalanche"},
			CashPlans: []finance.CashPlan{
				plan("dec", "Shinhan – trả góp khoản vay 2023 (kỳ 29/12)", "2026-12-29", 2335187),
				plan("jan", "Shinhan – dự trù trả góp khoản vay 2023", "2027-01-29", 2350000),
				plan("other", "Trả vay nhanh 27/12", "2026-12-30", 2350000),
			},
		}
	}
	args := map[string]any{"debtId": "loan", "date": "2026-12-29", "totalPaid": 2350000.0, "principal": 1515428.0, "interest": 834572.0, "fee": 0.0, "requestKey": "debt-plan-pay"}
	d := book()
	before := d
	if _, err := applyMCPWrite(&d, "record_debt_payment", args, "pay", "2026-12-31"); err != nil {
		t.Fatal(err)
	}
	if v := d.CashPlans[0]; v.Status != "completed" || v.LinkedTransactionID != "pay" || v.CompletedAt != "2026-12-29" {
		t.Fatal("paid instalment is still overdue", v)
	}
	if d.CashPlans[1].Status != "planned" || d.CashPlans[2].Status != "planned" || before.CashPlans[0].Status != "planned" {
		t.Fatal("changed another plan or the previous book")
	}
	if closedDebtPlan(d, "pay") == "" {
		t.Fatal("closed plan is not shown")
	}
	if _, err := applyMCPWrite(&d, "void_financial_record", map[string]any{"kind": "payment", "recordId": "pay", "reason": "sai", "confirmed": true, "requestKey": "debt-plan-void"}, "void", "2026-12-31"); err != nil || d.CashPlans[0].Status != "planned" || d.CashPlans[0].LinkedTransactionID != "" {
		t.Fatal("voiding the payment did not reopen its plan", err, d.CashPlans[0])
	}
	card := book()
	closeDebtPlan(&card, finance.Payment{ID: "pay", DebtID: "card", Date: "2026-12-29", Principal: 2350000})
	if card.CashPlans[0].Status != "planned" {
		t.Fatal("card payment closed the loan's plan")
	}
	for name, change := range map[string]func(*finance.Data){
		"amount":         func(d *finance.Data) { d.CashPlans[0].Amount = 1000000 },
		"month":          func(d *finance.Data) { d.CashPlans[0].DueDate = "2026-11-29" },
		"other lender":   func(d *finance.Data) { d.CashPlans[0].Title = "Tiền nhà" },
		"savings circle": func(d *finance.Data) { d.CashPlans[0].Title = "Phường Shinhan – khoản vay 2023" },
		"incoming":       func(d *finance.Data) { d.CashPlans[0].Direction = "in" },
		"two plans":      func(d *finance.Data) { d.CashPlans[1].DueDate = "2026-12-30" },
		"two debts": func(d *finance.Data) {
			d.CashPlans[0].Title = "Shinhan kỳ 29/12"
		},
	} {
		d := book()
		change(&d)
		want := slices.Clone(d.CashPlans)
		closeDebtPlan(&d, finance.Payment{ID: "pay", DebtID: "loan", Date: "2026-12-29", Principal: 1515428, Interest: 834572})
		if !slices.Equal(d.CashPlans, want) {
			t.Error(name, "closed an uncertain plan")
		}
	}
}
