package main

import (
	"financialsteward/backend/internal/finance"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPWriteLoanAndRepayment(t *testing.T) {
	d := finance.Empty()
	_, err := applyMCPWrite(&d, "record_loan_given", map[string]any{"borrower": "Test borrower", "amount": float64(3000000), "requestKey": "request-one"}, "loan1", "2026-12-12")
	if err != nil || len(d.Receivables) != 1 || len(d.Transactions) != 0 || d.Receivables[0].DueDate != "" {
		t.Fatal(err, d)
	}
	_, err = applyMCPWrite(&d, "record_loan_repayment", map[string]any{"loanId": "loan1", "amount": float64(1000000), "requestKey": "request-two"}, "receipt1", "2026-12-12")
	if err != nil || len(d.Receivables[0].Receipts) != 1 {
		t.Fatal(err, d)
	}
	bad := d
	bad.Receivables = append([]finance.Receivable(nil), d.Receivables...)
	_, err = applyMCPWrite(&bad, "record_loan_repayment", map[string]any{"loanId": "loan1", "amount": float64(3000000), "requestKey": "request-three"}, "receipt2", "2026-12-12")
	if err == nil {
		t.Fatal("accepted overpayment")
	}
}
func TestMCPWriteDeniedForReadOnlySession(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://api-quan-gia.codelocal.cloud")
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"record_loan_given","arguments":{}}}`))
	w := httptest.NewRecorder()
	(&server{}).mcp(w, r, session{scope: oauthReadScope})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "finance:write permission required") || !strings.Contains(w.Body.String(), "mcp/www_authenticate") || !strings.Contains(w.Header().Get("WWW-Authenticate"), "insufficient_scope") {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestMCPDebtPrincipalReconciles(t *testing.T) {
	d := finance.Empty()
	_, err := applyMCPWrite(&d, "record_debt", map[string]any{"name": "Test", "kind": "personal", "amount": float64(3000000), "dueDay": float64(15), "requestKey": "request-one"}, "debt1", "2026-12-12")
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyMCPWrite(&d, "record_debt_payment", map[string]any{"debtId": "debt1", "principal": float64(1000000), "interest": float64(100000), "fee": float64(0), "requestKey": "request-two"}, "p1", "2026-12-12")
	if err != nil || d.Debts[0].Balance != 2000000 {
		t.Fatal(err, d)
	}
}

func TestMCPAdditionalTools(t *testing.T) {
	d := finance.Empty()
	call := func(name, id string, args map[string]any) error {
		args["requestKey"] = "request-" + id
		_, err := applyMCPWrite(&d, name, args, id, "2026-12-12")
		return err
	}
	if err := call("create_phuong_group", "group1", map[string]any{"name": "Test", "role": "member", "contribution": float64(200000), "cycle": "daily", "startDate": "2026-12-12", "rounds": float64(30)}); err != nil {
		t.Fatal(err)
	}
	if err := call("record_phuong_entry", "entry1", map[string]any{"groupId": "group1", "round": float64(1), "kind": "contribution", "amount": float64(200000)}); err != nil {
		t.Fatal(err)
	}
	if err := call("create_cash_plan", "plan1", map[string]any{"title": "Test invoice", "direction": "in", "amount": float64(3000000), "dueDate": "2026-12-15"}); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"planId": "plan1", "amount": float64(3000000), "category": "Khác"}
	if err := call("settle_cash_plan", "tx1", args); err != nil {
		t.Fatal(err)
	}
	if err := call("settle_cash_plan", "tx2", args); err == nil || len(d.Transactions) != 1 {
		t.Fatal("double settlement accepted")
	}
	if err := call("void_financial_record", "void1", map[string]any{"kind": "transaction", "recordId": "tx1", "reason": "test", "confirmed": true}); err == nil {
		t.Fatal("linked record void accepted")
	}
	if err := call("record_transaction", "tx3", map[string]any{"type": "expense", "amount": float64(50000), "category": "Ăn uống"}); err != nil {
		t.Fatal(err)
	}
	if err := call("correct_transaction", "corr1", map[string]any{"transactionId": "tx3", "amount": float64(45000), "reason": "test", "confirmed": false}); err == nil {
		t.Fatal("unconfirmed correction accepted")
	}
	if err := call("correct_transaction", "corr2", map[string]any{"transactionId": "tx3", "amount": float64(45000), "reason": "test", "confirmed": true}); err != nil || d.Transactions[1].Amount != 45000 {
		t.Fatal(err)
	}
	if err := call("void_financial_record", "void2", map[string]any{"kind": "phuong_entry", "recordId": "entry1", "reason": "test", "confirmed": true}); err != nil || len(d.PhuongEntries) != 0 {
		t.Fatal(err)
	}
	if err := call("record_debt", "debt1", map[string]any{"name": "Test", "kind": "personal", "amount": float64(3000000), "dueDay": float64(15)}); err != nil {
		t.Fatal(err)
	}
	if err := call("record_debt_payment", "pay1", map[string]any{"debtId": "debt1", "principal": float64(1000000), "interest": float64(0), "fee": float64(0)}); err != nil {
		t.Fatal(err)
	}
	if err := call("void_financial_record", "void3", map[string]any{"kind": "payment", "recordId": "pay1", "reason": "test", "confirmed": true}); err != nil || d.Debts[0].Balance != 3000000 {
		t.Fatal(err)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
}
