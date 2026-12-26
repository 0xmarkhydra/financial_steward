package finance

import (
	"strings"
	"testing"
)

func TestDecodeDebtStatementAdjustmentWithoutPayment(t *testing.T) {
	raw := []byte(`{"version":1,"debts":[{"id":"d","name":"Loan","kind":"bank","original":30000000,"balance":29501270,"dueDay":1,"createdAt":"2026-11-01"}],"transactions":[],"payments":[],"budgets":[],"preferences":{"strategy":"avalanche"},"debtReconciliations":[{"id":"r","debtId":"d","asOf":"2026-12-23","before":30000000,"after":29501270,"source":"bank statement"}]}`)
	d, err := Decode(raw)
	if err != nil {
		t.Fatalf("statement adjustment rejected: %v", err)
	}
	if len(d.Payments) != 0 || len(d.Transactions) != 0 || d.Debts[0].Balance != 29501270 {
		t.Fatalf("adjustment created cash movement or incorrect balance: %+v", d)
	}
}

func TestDebtStatementRejectsBackdatedPaymentWithoutReview(t *testing.T) {
	raw := `{"version":1,"debts":[{"id":"d","name":"Loan","kind":"bank","original":30000000,"balance":29001270,"dueDay":1,"createdAt":"2026-11-01"}],"transactions":[],"payments":[{"id":"p","debtId":"d","date":"2026-12-20","principal":500000,"interest":0,"fee":0}],"budgets":[],"preferences":{"strategy":"avalanche"},"debtReconciliations":[{"id":"r","debtId":"d","asOf":"2026-12-23","before":30000000,"after":29501270,"source":"bank statement"}]}`
	if _, err := Decode([]byte(raw)); err == nil {
		t.Fatal("backdated payment changes snapshot without review")
	}
	valid := strings.Replace(raw, `"date":"2026-12-20"`, `"date":"2026-12-24"`, 1)
	if _, err := Decode([]byte(valid)); err != nil {
		t.Fatalf("payment after statement was rejected: %v", err)
	}
}

func TestDebtStatementAdjustmentsFollowPaymentHistory(t *testing.T) {
	raw := `{"version":1,"debts":[{"id":"d","name":"Loan","kind":"bank","original":30000000,"balance":28500000,"dueDay":1,"createdAt":"2026-11-01"}],"transactions":[],"payments":[{"id":"p","debtId":"d","date":"2027-01-01","principal":500000,"interest":0,"fee":0}],"budgets":[],"preferences":{"strategy":"avalanche"},"debtReconciliations":[{"id":"r1","debtId":"d","asOf":"2026-12-23","before":30000000,"after":29500000,"source":"statement"},{"id":"r2","debtId":"d","asOf":"2027-01-02","before":29000000,"after":28500000,"source":"statement"}]}`
	if _, err := Decode([]byte(raw)); err != nil {
		t.Fatalf("sequential statements rejected: %v", err)
	}
	bad := strings.Replace(raw, `"before":29000000`, `"before":29500000`, 1)
	if _, err := Decode([]byte(bad)); err == nil {
		t.Fatal("statement double-counting payment accepted")
	}
	bad = strings.Replace(raw, `"asOf":"2027-01-02"`, `"asOf":"2026-12-23"`, 1)
	if _, err := Decode([]byte(bad)); err == nil {
		t.Fatal("two statements for the same day accepted")
	}
}
