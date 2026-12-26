package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestIrregularScheduleRejectsEntireDateChange(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", RepaymentType: "installment", Original: 2000000, Balance: 2000000, DueDay: 21, CreatedAt: "2026-12-10", Installments: []finance.Installment{{Date: "2027-01-21", Principal: 1000000}, {Date: "2027-02-19", Principal: 1000000}}}}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"debtId": "loan", "dueDay": float64(1), "confirmed": true, "requestKey": "change-rows", "reason": "bank schedule"}
	_, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23")
	v := d.Debts[0]
	if err == nil || v.DueDay != 21 || v.Installments[0].Date != "2027-01-21" || v.Installments[1].Date != "2027-02-19" || len(v.DueDayHistory) != 0 {
		t.Fatal(err, v)
	}
}

func TestDetailedScheduleMovesOnlyFutureDates(t *testing.T) {
	rows := []finance.Installment{
		{Date: "2026-12-21", Principal: 1000000, Interest: 30000, Fee: 5000},
		{Date: "2027-01-21", Principal: 1000000, Interest: 20000, Fee: 5000},
		{Date: "2027-02-21", Principal: 1000000, Interest: 10000, Fee: 5000},
	}
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", RepaymentType: "installment", Original: 3000000, Balance: 2000000, DueDay: 21, CreatedAt: "2026-11-21", Installments: rows}}
	d.Payments = []finance.Payment{{ID: "paid", DebtID: "loan", Date: "2026-12-20", Period: "2026-12", Principal: 1000000, Interest: 30000, Fee: 5000}}
	args := map[string]any{"debtId": "loan", "dueDay": float64(31), "confirmed": true, "requestKey": "change-rows", "reason": "bank schedule"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	for i, date := range []string{"2026-12-21", "2027-01-31", "2027-02-28"} {
		want := rows[i]
		want.Date = date
		if d.Debts[0].Installments[i] != want || rows[i].Date[8:] != "21" {
			t.Fatal(d.Debts[0], rows)
		}
	}
	if rate, ok := scheduleRate(d.Debts[0]); !ok || rate != 12 {
		t.Fatal(rate, ok)
	}
	if len(d.Payments) != 1 || d.Payments[0].Date != "2026-12-20" || d.Debts[0].Balance != 2000000 {
		t.Fatal(d)
	}
}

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
