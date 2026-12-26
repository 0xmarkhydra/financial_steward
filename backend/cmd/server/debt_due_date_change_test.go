package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestInstallmentDueDateChangePreservesPriorPeriod(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, Minimum: 1823731, DueDay: 21, CreatedAt: "2026-11-01", RepaymentType: "installment"}}
	args := map[string]any{"debtId": "loan", "dueDay": float64(1), "firstDueDate": "2027-01-01", "reason": "schedule changed", "confirmed": true, "requestKey": "change-day"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ asOf, want string }{{"2026-12-10", "2026-12-21"}, {"2027-01-01", "2027-01-01"}} {
		date, _ := time.Parse(time.DateOnly, tc.asOf)
		rows := paymentSchedule(d, date, true)
		if len(rows) != 1 || rows[0].Date != tc.want {
			t.Fatalf("%s: expected %s, got %+v", tc.asOf, tc.want, rows)
		}
	}
	if len(d.Debts) != 1 || len(d.Payments) != 0 || len(d.Transactions) != 0 || d.Debts[0].Balance != 30000000 {
		t.Fatalf("unexpected side effect: %+v", d)
	}
}

func TestInstallmentDateChangeRejectsAmbiguousOrPaidPeriods(t *testing.T) {
	for _, tc := range []struct {
		name, first, today string
		paid               bool
	}{
		{"implicit period already paid", "", "2026-12-23", true},
		{"inconsistent day", "2027-01-02", "2026-12-23", false},
		{"past date", "2026-12-01", "2026-12-23", false},
		{"already paid period", "2027-01-01", "2026-12-23", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := finance.Empty()
			d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, Minimum: 1823731, DueDay: 21, CreatedAt: "2026-11-01", RepaymentType: "installment"}}
			if tc.paid {
				d.Payments = []finance.Payment{{ID: "p", DebtID: "loan", Date: "2026-12-20", Period: "2027-01", Principal: 100}}
			}
			args := map[string]any{"debtId": "loan", "dueDay": float64(1), "reason": "change", "confirmed": true, "requestKey": "change-day"}
			if tc.first != "" {
				args["firstDueDate"] = tc.first
			}
			if _, err := applyMCPWrite(&d, "update_debt", args, "unused", tc.today); err == nil {
				t.Fatal("expected rejection")
			}
			if d.Debts[0].DueDay != 21 {
				t.Fatal("rejected update changed debt")
			}
		})
	}
}

func TestInstallmentDateChangeClampsShortMonths(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, Minimum: 1000000, DueDay: 15, CreatedAt: "2026-11-01", RepaymentType: "installment"}}
	args := map[string]any{"debtId": "loan", "dueDay": float64(31), "firstDueDate": "2027-01-31", "reason": "change", "confirmed": true, "requestKey": "change-day"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ date, want string }{{"2027-01-01", "2027-01-31"}, {"2027-02-01", "2027-02-28"}, {"2027-03-01", "2027-03-31"}} {
		date, _ := time.Parse(time.DateOnly, tc.date)
		rows := paymentSchedule(d, date, true)
		if len(rows) != 1 || rows[0].Date != tc.want {
			t.Fatalf("%s: %+v", tc.date, rows)
		}
	}
}
