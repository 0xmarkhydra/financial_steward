package main

import (
	"financialsteward/backend/internal/finance"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInstallmentDueDayPartialUpdatePreservesDebtAndPayments(t *testing.T) {
	for _, withType := range []bool{false, true} {
		t.Run("explicit_type_"+strconv.FormatBool(withType), func(t *testing.T) {
			d := finance.Empty()
			d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 30000000, Balance: 29501270, Minimum: 1823731, DueDay: 21, CreatedAt: "2026-11-01", RepaymentType: "installment"}}
			d.Payments = []finance.Payment{{ID: "paid", DebtID: "loan", Date: "2026-12-01", Principal: 498730}}
			before := d.Debts[0]
			args := map[string]any{"debtId": "loan", "dueDay": float64(1), "reason": "bank changed due day", "confirmed": true, "requestKey": "due-day"}
			if withType {
				args["repaymentType"] = "installment"
			}
			if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23"); err != nil {
				t.Fatalf("withType=%v: %v", withType, err)
			}
			before.DueDay = 1
			before.DueDayHistory = []finance.DueDayChange{{FromMonth: "2026-11", Day: 21}, {FromMonth: "2027-01", Day: 1, ChangedOn: "2026-12-23"}}
			if !reflect.DeepEqual(d.Debts[0], before) || len(d.Debts) != 1 || len(d.Payments) != 1 || d.Payments[0].Principal != 498730 || len(d.Transactions) != 0 {
				t.Fatalf("update altered other data: %+v", d)
			}
		})
	}
}

func TestDueDayChangePreservesOverduePreviousCycle(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 30000000, Balance: 30000000, Minimum: 1823731, DueDay: 21, CreatedAt: "2026-11-01", RepaymentType: "installment"}}
	args := map[string]any{"debtId": "loan", "dueDay": float64(1), "reason": "bank changed due day", "confirmed": true, "requestKey": "due-day"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23"); err != nil {
		t.Fatalf("update rejected: %v", err)
	}
	period, amount := priorShortfall(d.Debts[0], d.Payments, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC))
	if period != "21/11/2026" || amount != 1823731 {
		t.Fatalf("previous overdue cycle changed: %q %.0f", period, amount)
	}
}

func TestRescheduleInterestFreeInstallmentsTogether(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 2e6, Balance: 2e6, Minimum: 1e6, DueDay: 21, CreatedAt: "2026-11-01", RepaymentType: "installment",
		Installments: []finance.Installment{{Date: "2027-01-21", Principal: 1e6}, {Date: "2027-02-21", Principal: 1e6}}}}
	args := map[string]any{"debtId": "loan", "dueDay": 1.0, "interestExpected": 0.0, "repaymentType": "installment", "reason": "correct terms", "confirmed": true, "requestKey": "free-day"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	v := d.Debts[0]
	if !v.InterestFree || v.DueDay != 1 || v.Installments[0].Date != "2027-01-01" || v.Installments[1].Date != "2027-02-01" || v.Balance != 2e6 || len(d.Payments) != 0 {
		t.Fatal(v)
	}
	if receipt := debtReceiptTerms(v, ""); !strings.Contains(receipt, "01 hằng tháng từ 2027-01") {
		t.Fatal(receipt)
	}
}
