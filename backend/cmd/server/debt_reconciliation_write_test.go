package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestAgentStatementPreviewPreservesBook(t *testing.T) {
	now := time.Now().In(spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, Minimum: 1900000, DueDay: 21, RepaymentType: "installment", CreatedAt: now.AddDate(-1, 0, 0).Format(time.DateOnly)}}
	next := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, spendZone).Format(time.DateOnly)
	raw, _ := json.Marshal(map[string]any{"debtId": "loan", "asOf": now.Format(time.DateOnly), "balance": 29501270, "source": "bank statement", "paidPeriods": 1, "totalPeriods": 30, "nextDueDate": next, "nextAmount": 1823731, "dueDay": 1})
	rev := int64(1)
	a := server{aiKey: "test"}
	reply, err := a.runAITool(nil, session{}, d, nil, []string{"", "agent"}, aiCall{Name: "reconcile_debt_balance", Arguments: string(raw), revision: &rev}, nil, "")
	if err != nil || reply.Action == nil || reply.Action.Signature == "" {
		t.Fatal(err, reply.Message)
	}
	preview := strings.Join(reply.Action.Preview, " ")
	for _, want := range []string{"Loan", "1/30", vnd(29501270), vnd(1823731), next} {
		if !strings.Contains(preview, want) {
			t.Fatalf("missing %s in %s", want, preview)
		}
	}
	if d.Debts[0].Balance != 30000000 || d.Debts[0].DueDay != 21 || len(d.DebtReconciliations) != 0 {
		t.Fatal("preview changed book")
	}
}

func TestStatementProgressUpdatesUpcomingWithoutCash(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, CreatedAt: "2026-11-20", RepaymentType: "installment", DueDay: 21, Minimum: 1900000}}
	args := map[string]any{"debtId": "loan", "asOf": "2026-12-23", "balance": float64(29501270), "source": "statement", "confirmed": true, "requestKey": "schedule-key", "paidPeriods": float64(1), "totalPeriods": float64(30), "nextDueDate": "2027-01-01", "nextAmount": float64(1823731), "dueDay": float64(1)}
	if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "rec", "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, spendZone)
	rows := paymentSchedule(d, now, false)
	if len(rows) != 1 || rows[0].Date != "2027-01-01" || rows[0].Amount != 1823731 || len(d.Payments)+len(d.Transactions) != 0 || len(d.Debts) != 1 || d.Debts[0].Balance != 29501270 {
		t.Fatal(rows, d)
	}
	if len(paymentSchedule(d, now, true)) != 0 || len(paymentSchedule(d, now.AddDate(0, 0, -1), true)) != 1 {
		t.Fatal("statement applied to wrong period")
	}
}

func TestMCPReconcileDebtDoesNotInventPayment(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, CreatedAt: "2026-11-20", RepaymentType: "installment", DueDay: 21}}
	args := map[string]any{"debtId": "loan", "asOf": "2026-12-23", "balance": float64(29501270), "source": "bank statement", "confirmed": true, "requestKey": "statement-key"}
	if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "reconcile-1", "2026-12-23"); err != nil {
		t.Fatal(err)
	}
	if len(d.Debts) != 1 || d.Debts[0].Balance != 29501270 || len(d.DebtReconciliations) != 1 || d.DebtReconciliations[0].Before != 30000000 || len(d.Payments) != 0 || len(d.Transactions) != 0 {
		t.Fatalf("unexpected state: %+v", d)
	}
}

func TestMCPReconcileDebtRetryUsesSameReceipt(t *testing.T) {
	base, source := reminderTestServer(t)
	db, err := sql.Open("pgx", source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status, auth := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"statement-retry@example.invalid","password":"Test-Only-Password-001","device":"iOS"}`)
	var u user
	var token string
	if status != 201 || json.Unmarshal(auth["user"], &u) != nil || json.Unmarshal(auth["token"], &token) != nil {
		t.Fatal(status)
	}
	today := time.Now().In(spendZone).Format(time.DateOnly)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, CreatedAt: today, RepaymentType: "installment", DueDay: 21}}
	body, _ := json.Marshal(map[string]any{"revision": 0, "data": d, "owner": u.ID})
	if status, _ = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body)); status != 200 {
		t.Fatal(status)
	}
	a := server{db: db}
	args := map[string]any{"debtId": "loan", "asOf": today, "balance": float64(29501270), "source": "bank statement", "confirmed": true, "requestKey": "statement-retry-key"}
	date, _ := time.Parse(time.DateOnly, today)
	next := time.Date(date.Year(), date.Month()+1, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	args["nextDueDate"], args["dueDay"], args["nextAmount"] = next, float64(1), float64(1823731)
	args["paidPeriods"], args["totalPeriods"] = float64(1), float64(30)
	for i := 0; i < 2; i++ {
		if _, err := a.writeMCP(context.Background(), u.ID, "reconcile_debt_balance", args, nil); err != nil {
			t.Fatal(err)
		}
	}
	args["balance"] = float64(29000000)
	if _, err := a.writeMCP(context.Background(), u.ID, "reconcile_debt_balance", args, nil); err == nil {
		t.Fatal("reused key with changed balance")
	}
	var raw []byte
	if err := db.QueryRow(`SELECT data FROM financial_states WHERE user_id=$1`, u.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	got, err := finance.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Debts) != 1 || got.Debts[0].Balance != 29501270 || len(got.DebtReconciliations) != 1 || len(got.Payments) != 0 || len(got.Transactions) != 0 {
		t.Fatalf("unexpected retry state: %+v", got)
	}
	r := got.DebtReconciliations[0]
	if r.NextDueDate != next || r.NextAmount != 1823731 || r.PaidPeriods != 1 || r.TotalPeriods != 30 || got.Debts[0].DueDay != 1 {
		t.Fatal("statement progress lost", r)
	}
}

func TestMCPReconcileDebtRejectsUnverifiableSnapshot(t *testing.T) {
	for _, tc := range []struct {
		name, asOf    string
		confirmed     bool
		futurePayment bool
	}{
		{"past statement", "2026-12-22", true, false},
		{"future statement", "2026-12-24", true, false},
		{"unconfirmed", "2026-12-23", false, false},
		{"future payment", "2026-12-23", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := finance.Empty()
			d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, CreatedAt: "2026-11-20", RepaymentType: "installment", DueDay: 21}}
			if tc.futurePayment {
				d.Debts[0].Balance = 29999999
				d.Payments = []finance.Payment{{ID: "payment", DebtID: "loan", Date: "2026-12-24", Principal: 1}}
			}
			args := map[string]any{"debtId": "loan", "asOf": tc.asOf, "balance": float64(29501270), "source": "bank statement", "confirmed": tc.confirmed, "requestKey": "statement-key"}
			if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "reconcile-1", "2026-12-23"); err == nil {
				t.Fatal("accepted unverifiable snapshot")
			}
			if len(d.DebtReconciliations) != 0 {
				t.Fatal("created reconciliation on failure")
			}
		})
	}
}

func TestMCPReconcileDebtRejectsUnreconciledSchedule(t *testing.T) {
	for _, kind := range []string{"card", "fixed", "detailed"} {
		t.Run(kind, func(t *testing.T) {
			d := finance.Empty()
			v := finance.Debt{ID: "loan", Name: "Loan", Kind: "installment", Original: 30000000, Balance: 30000000, CreatedAt: "2026-11-20", RepaymentType: "installment", DueDay: 21}
			switch kind {
			case "card":
				v.Kind = "card"
			case "fixed":
				v.FixedPlan = &finance.FixedPlan{Months: 30, LastPayment: 1000000}
			case "detailed":
				v.Installments = []finance.Installment{{Date: "2027-01-21", Principal: 30000000}}
			}
			d.Debts = []finance.Debt{v}
			args := map[string]any{"debtId": "loan", "asOf": "2026-12-23", "balance": float64(29501270), "source": "bank statement", "confirmed": true, "requestKey": "statement-key"}
			if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "reconcile-1", "2026-12-23"); err == nil || d.Debts[0].Balance != 30000000 || len(d.DebtReconciliations) != 0 {
				t.Fatalf("accepted unreconciled schedule: %v %+v", err, d)
			}
		})
	}
}

func TestStatementOnContractSchedule(t *testing.T) {
	for _, fixed := range []bool{true, false} {
		v := finance.Debt{ID: "loan", Name: "Loan", Kind: "bank", Original: 3e6, Balance: 2750000, Minimum: 1110000, DueDay: 21, CreatedAt: "2026-11-01", RepaymentType: "installment"}
		if fixed {
			v.FixedPlan = &finance.FixedPlan{FirstDueDate: "2026-12-21", Months: 3, LastPayment: 1110000, Fees: 30000, PeriodicFee: 10000}
		} else {
			for _, date := range []string{"2026-12-21", "2027-01-21", "2027-02-21"} {
				v.Installments = append(v.Installments, finance.Installment{Date: date, Principal: 1e6, Interest: 1e5, Fee: 1e4})
			}
		}
		d := finance.Empty()
		d.Debts = []finance.Debt{v}
		d.Payments = []finance.Payment{{ID: "previous", DebtID: "loan", Date: "2026-12-21", Principal: 250000, Interest: 30000, Fee: 5000}}
		args := map[string]any{"debtId": "loan", "confirmed": true, "source": "statement", "requestKey": "contract-snapshot", "asOf": "2026-12-23", "balance": 2e6, "paidPeriods": 1.0, "totalPeriods": 3.0, "nextDueDate": "2027-01-01", "nextAmount": 1110000.0, "dueDay": 1.0}
		for key, bad := range map[string]any{"balance": 1e6, "nextAmount": 1e6, "totalPeriods": 4.0, "paidPeriods": 2.0} {
			good := args[key]
			args[key] = bad
			if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "s", "2026-12-23"); err == nil || d.Debts[0].DueDay != 21 || d.Debts[0].Balance != 2750000 {
				t.Fatal(key, d)
			}
			args[key] = good
		}
		if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "s", "2026-12-23"); err != nil {
			t.Fatal(fixed, err)
		}
		view := currentDebts(d, "2026-12-23")
		loan := view.Debts[0]
		left := remainingPlan(loan, paymentsByDebt(view.Payments)["loan"])
		if left == nil || left.Interest != 2e5 || left.Fees != 2e4 || left.Total != 2220000 || len(view.Payments) != 1 || loan.Balance != 2e6 {
			t.Fatal(loan, left)
		}
		for i, want := range []int{0, 1, 1, 0} {
			month := time.Date(2026, 12+time.Month(i), 23, 0, 0, 0, 0, time.UTC)
			rows := scheduleAsOf(view, month, true, "2026-12-23")
			if len(rows) != want || want > 0 && (rows[0].Amount != 1110000 || rows[0].Date != month.Format("2006-01")+"-01") {
				t.Fatal(fixed, month, rows)
			}
		}
		d.Payments = append(d.Payments, finance.Payment{ID: "part", DebtID: "loan", Date: "2027-01-01", Principal: 500000, Interest: 50000, Fee: 10000})
		d.Debts[0].Balance -= 500000
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
		view = currentDebts(d, "2027-01-01")
		left = remainingPlan(view.Debts[0], paymentsByDebt(view.Payments)["loan"])
		if left == nil || left.Interest != 150000 || left.Fees != 10000 || left.Total != 1660000 {
			t.Fatal(left)
		}
		pre := currentDebts(d, "2026-12-20")
		if pre.Debts[0].Balance != 3e6 || pre.Debts[0].Statement != nil {
			t.Fatal(pre)
		}

	}
}

func TestSettledPeriodCannotBeChargedAgain(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 3e6, Balance: 2e6, Minimum: 1e6, DueDay: 1, CreatedAt: "2026-11-01", RepaymentType: "installment"}}
	d.DebtReconciliations = []finance.DebtReconciliation{{ID: "first", DebtID: "loan", Source: "statement", AsOf: "2026-12-23", Before: 3e6, After: 2e6, PaidPeriods: 1, TotalPeriods: 3, NextDueDate: "2027-01-01", NextAmount: 1e6}}
	args := map[string]any{"debtId": "loan", "confirmed": true, "source": "statement", "requestKey": "regression", "asOf": "2026-12-24", "balance": 2e6, "paidPeriods": 0.0, "totalPeriods": 3.0, "nextDueDate": "2027-01-01", "nextAmount": 1e6}
	if _, err := applyMCPWrite(&d, "reconcile_debt_balance", args, "second", "2026-12-24"); err == nil || len(d.DebtReconciliations) != 1 {
		t.Fatal("lost progress", d)
	}
	payment := map[string]any{"debtId": "loan", "requestKey": "early-pay", "principal": 500000.0, "interest": 0.0, "fee": 0.0, "date": "2026-12-25"}
	if _, err := applyMCPWrite(&d, "record_debt_payment", payment, "p", "2026-12-25"); err == nil || d.Debts[0].Balance != 2e6 || len(d.Payments) != 0 {
		t.Fatal("accepted old period", d)
	}
	previous := d
	payment["period"] = "2027-01"
	if _, err := applyMCPWrite(&d, "record_debt_payment", payment, "p", "2026-12-25"); err != nil {
		t.Fatal(err)
	}
	if err := d.CheckPaymentChanges(previous, "2026-12-25"); err != nil {
		t.Fatal(err)
	}
	changed := d
	changed.Payments = []finance.Payment{d.Payments[0]}
	changed.Payments[0].Period = "2026-12"
	if changed.CheckPaymentChanges(d, "2026-12-25") == nil {
		t.Fatal("sync changed period to settled month")
	}
	if err := changed.CheckPaymentChanges(changed, "2026-12-25"); err != nil {
		t.Fatal("unrelated sync blocked", err)
	}
}
