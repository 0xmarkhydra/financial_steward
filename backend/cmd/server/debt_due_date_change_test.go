package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestRescheduleFirstUnpaidPeriodAfterStatementOrFixedPlan(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		d := finance.Empty()
		d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", RepaymentType: "installment", CreatedAt: "2026-11-20", Original: 3000000, Balance: 3000000, Minimum: 1100000, DueDay: 21}}
		if fixed {
			d.Debts[0].FixedPlan = &finance.FixedPlan{FirstDueDate: "2027-01-21", Months: 3, LastPayment: 1100000}
		} else {
			d.DebtReconciliations = []finance.DebtReconciliation{{ID: "statement", DebtID: "loan", Source: "bank", Before: 3000000, After: 3000000, AsOf: "2026-12-23", NextDueDate: "2027-01-21", NextAmount: 1150000, TotalPeriods: 3}}
		}
		before := d.Debts[0]
		for _, day := range []int{1, 15} {
			args := map[string]any{"debtId": "loan", "confirmed": true, "requestKey": "revised-date", "reason": "revised date", "dueDay": float64(day)}
			if _, err := applyMCPWrite(&d, "update_debt", args, "change", "2026-12-24"); err != nil {
				t.Fatal(fixed, day, err)
			}
			if err := d.Validate(); err != nil {
				t.Fatal(fixed, day, err)
			}
			rows := paymentSchedule(d, time.Date(2027, 1, 1, 0, 0, 0, 0, spendZone), true)
			want := 1100000.0
			if !fixed {
				want = 1150000
			}
			if len(rows) != 1 || rows[0].Date != time.Date(2027, 1, day, 0, 0, 0, 0, spendZone).Format(time.DateOnly) || rows[0].Amount != want {
				t.Fatal(rows)
			}
		}
		if !fixed {
			view := installmentStatement(currentDebts(d, "2026-12-24").Debts[0])
			if view == nil || view.NextDueDate != "2027-01-15" || view.OriginalDate != "2027-01-21" {
				t.Fatal(view)
			}
			bad := map[string]any{"debtId": "loan", "confirmed": true, "asOf": "2026-12-25", "source": "statement", "requestKey": "new-statement", "balance": float64(3000000), "paidPeriods": float64(0), "totalPeriods": float64(3), "nextDueDate": "2027-01-21", "nextAmount": float64(1150000)}
			if _, err := applyMCPWrite(&d, "reconcile_debt_balance", bad, "bad", "2026-12-25"); err == nil {
				t.Fatal("accepted inconsistent new statement")
			}
		}
		if fixed && before.FixedPlan.FirstDueDate != "2027-01-21" || !fixed && d.DebtReconciliations[0].NextDueDate != "2027-01-21" || len(d.Payments)+len(d.Transactions) != 0 {
			t.Fatal("changed source or cash")
		}
	}
}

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
