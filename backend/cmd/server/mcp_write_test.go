package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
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
func TestDefaultWallet(t *testing.T) {
	d := finance.Empty()
	a := server{aiKey: "test"}
	var rev int64
	run := func(scope, tool, args string) *aiAction {
		t.Helper()
		p, err := a.runAITool(nil, session{}, d, nil, []string{"", scope}, aiCall{Name: tool, Arguments: args, revision: &rev}, nil, "")
		if err != nil || p.Action == nil {
			t.Fatal(err, p)
		}
		return p.Action
	}
	const pref = "update_financial_preferences"
	act := run("agent", pref, `{"defaultWallet":"VCB"}`)
	if d.Preferences.DefaultWallet != "" || !strings.Contains(act.Preview[0], "VCB") {
		t.Fatal(act)
	}
	if _, err := applyMCPWrite(&d, pref, act.Args, "id", "2026-12-19"); err != nil {
		t.Fatal(err)
	}
	if len(d.Transactions) != 0 || d.WalletBalances("2026-12-19")[0].Balance != nil {
		t.Fatal(d)
	}
	const tx = "record_transaction"
	const base = `{"amount":40000,"type":"expense","category":"Cacao"`
	for _, tc := range []struct {
		scope, extra string
		want         any
	}{
		{"agent", "", "VCB"}, {"agent", `,"wallet":"Tiền mặt"`, "Tiền mặt"},
		{"agent", `,"date":"2020-01-01"`, nil}, {"import", "", nil}, {"mcp", "", nil},
	} {
		got := run(tc.scope, tx, base+tc.extra+"}").Args["wallet"]
		if got != tc.want {
			t.Fatal(tc, got)
		}
	}
	for _, bad := range []map[string]any{{"defaultWallet": "VCB 123456789"}, {"clearDefaultWallet": false}, {"defaultWallet": "A", "clearDefaultWallet": true}} {
		bad["requestKey"] = "invalid-pref"
		if _, err := applyMCPWrite(&d, pref, bad, "id", "2026-12-19"); err == nil || d.Preferences.DefaultWallet != "VCB" {
			t.Fatal(bad)
		}
	}
	rule := run("agent", pref, `{"expenseAlias":"Gong Cha","expenseGroup":"Trà sữa"}`)
	if len(d.Preferences.ExpenseAliases) != 0 || rule.Args["confirmed"] != true {
		t.Fatal(rule)
	}
	if _, err := applyMCPWrite(&d, pref, rule.Args, "id", "2026-12-19"); err != nil {
		t.Fatal(err)
	}
	d.Preferences.Categories = []finance.Category{{ID: "income-source", Kind: "income", Name: "Gong Cha"}}
	purchase := `{"amount":45000,"type":"expense","category":"Gong Cha"}`
	if run("agent", tx, purchase).Args["category"] != "Trà sữa > Gong Cha" || run("import", tx, purchase).Args["category"] != "Trà sữa > Gong Cha" || run("agent", tx, strings.Replace(purchase, "expense", "income", 1)).Args["category"] != "Gong Cha" {
		t.Fatal("wrong expense scope")
	}
	drop := run("agent", pref, `{"expenseAlias":"gong cha","forgetAlias":true}`)
	drop.Args["confirmed"] = false
	if _, err := applyMCPWrite(&d, pref, drop.Args, "id", "2026-12-19"); err == nil || len(d.Preferences.ExpenseAliases) != 1 {
		t.Fatal("unconfirmed deletion")
	}
	drop.Args["confirmed"] = true
	if _, err := applyMCPWrite(&d, pref, drop.Args, "id", "2026-12-19"); err != nil || len(d.Preferences.ExpenseAliases) != 0 {
		t.Fatal(err)
	}
	clear := run("agent", pref, `{"clearDefaultWallet":true}`)
	if _, err := applyMCPWrite(&d, pref, clear.Args, "id", "2026-12-19"); err != nil || run("agent", tx, base+"}").Args["wallet"] != nil {
		t.Fatal(err)
	}
}

func TestWalletReconciliation(t *testing.T) {
	d := finance.Empty()
	day := "2026-12-10"
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 8e6}
	write := func(name, id string, args map[string]any) {
		t.Helper()
		args["requestKey"] = "wallet-" + id
		if _, err := applyMCPWrite(&d, name, args, id, day); err != nil {
			t.Fatal(err)
		}
	}
	write("record_transfer", "transfer", map[string]any{"from": "VCB", "to": "Ví", "amount": 2e6, "fee": 3000.0})
	for _, name := range []string{"VCB", "vcb"} {
		write("set_wallet_balance", name, map[string]any{"wallet": name, "amount": 5e6})
	}
	if len(d.WalletOpenings) != 1 || d.WalletOpenings[0].Amount != 7003000 || *finance.CurrentCash(d, day) != 7997000 {
		t.Fatal(d)
	}
	write("record_transaction", "tea", map[string]any{"type": "expense", "category": "Trà", "amount": 4e4})
	check := func(want int64) {
		t.Helper()
		rows := d.WalletBalances(day)
		if len(rows) != 2 || rows[0].Name != "VCB" || *rows[0].Balance != want || rows[1].Balance != nil {
			t.Fatal(rows)
		}
	}
	check(5e6)
	write("correct_transaction", "edit", map[string]any{"transactionId": "tea", "wallet": "vCb", "reason": "đúng ví", "confirmed": true})
	check(4960000)
	if *finance.CurrentCash(d, day) != 7957000 {
		t.Fatal(d)
	}
	write("void_financial_record", "delete", map[string]any{"kind": "transaction", "recordId": "tea", "reason": "trùng", "confirmed": true})
	check(5e6)
	if d.SetWalletBalance("VCB 123456789", day, 5e6) == nil {
		t.Fatal("accepted bank number")
	}
}
func TestInternalTransfer(t *testing.T) {
	day := "2026-12-05"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 5000000}
	args := map[string]any{"requestKey": "transfer-1", "from": "Ngân hàng", "to": "Tiền mặt", "amount": 2e6}
	if _, err := applyMCPWrite(&d, "record_transfer", args, "transfer1", day); err != nil || len(d.CashTransactions()) != 0 || *finance.CurrentCash(d, day) != 5e6 {
		t.Fatal(err, d)
	}
	for _, to := range []string{"", "ngân HÀNG", "Ngân  hàng"} {
		args["to"] = to
		bad := d
		if _, err := applyMCPWrite(&bad, "record_transfer", args, "transfer2", day); err == nil {
			t.Fatal("invalid destination", to)
		}
	}
}
func TestRefundMonth(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "buy", Date: "2026-11-30", Amount: 100000, Type: "expense", Category: "Giày", Need: "flexible"}}
	day := "2026-12-01"
	now, _ := time.Parse(time.DateOnly, day)
	for _, id := range []string{"part1", "part2"} {
		if id == "part2" {
			if _, left := refundBalance(d, "buy"); left != 50000 {
				t.Fatal(left)
			}
			if q := paymentQuestion(d, "record_refund", map[string]any{"transactionId": "buy", "amount": 50001.0}, day); !strings.Contains(q, "50.000") {
				t.Fatal(q)
			}
		}
		_, err := applyMCPWrite(&d, "record_refund", map[string]any{"transactionId": "buy", "amount": 5e4, "requestKey": "refund-" + id}, id, day)
		if err != nil {
			t.Fatal(err)
		}
	}
	s := mcpFinanceOutputAt(d, "get_financial_summary", now).(map[string]any)
	if s["monthIncomeRecorded"] != 0.0 || s["monthExpenseRecorded"] != -1e5 || s["monthNetRecorded"] != 1e5 || finance.CashMovement(d, day, day).Net != 1e5 || finance.CashMovement(d, "2026-11-30", day).Net != 0 {
		t.Fatal(s)
	}
	d.Transactions[1].Date = "2026-11-29"
	if d.Validate() == nil {
		t.Fatal("early refund accepted")
	}
}
func TestReceiptChanges(t *testing.T) {
	const today = "2026-12-19"
	d := finance.Empty()
	d.Receivables = []finance.Receivable{{ID: "loan", Date: "2026-12-10", Borrower: "An", Amount: 100000, Receipts: []finance.LoanReceipt{{ID: "r", Amount: 50000, Interest: 2000, Date: today}}}}
	if err := d.CheckPaymentChanges(finance.Empty(), today); err != nil {
		t.Fatal(err)
	}
	l := &d.Receivables[0]
	l.Receipts[0].Date = "2026-12-20"
	if d.CheckPaymentChanges(finance.Empty(), today) == nil || d.CheckPaymentChanges(d, today) != nil {
		t.Fatal("future receipt")
	}
	l.Receipts[0].Date = today
	l.BillID = "bill"
	if d.CheckPaymentChanges(finance.Empty(), today) == nil || d.CheckPaymentChanges(d, today) != nil {
		t.Fatal("bill interest")
	}
	l.Receipts[0].Interest = 0
	if err := d.CheckPaymentChanges(finance.Empty(), today); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"loanId": "loan", "requestKey": "bill-interest", "amount": 10000.0, "interest": 2000.0}
	if _, err := applyMCPWrite(&d, "record_loan_repayment", args, "next", today); err == nil || len(l.Receipts) != 1 {
		t.Fatal("bill interest posted")
	}
}

func TestLoanInterestAccounting(t *testing.T) {
	d := finance.Empty()
	day := "2026-12-12"
	now, _ := time.Parse("2006-01-02", day)
	d.Receivables = []finance.Receivable{{ID: "loan1", Borrower: "Tu", Date: "2026-11-01", Amount: 3000000}}
	write := func(tool, id string, args map[string]any) {
		args["requestKey"] = "request-" + id
		if q := paymentQuestion(d, tool, args, day); q != "" {
			t.Fatal(q)
		}
		if _, err := applyMCPWrite(&d, tool, args, id, day); err != nil {
			t.Fatal(err)
		}
	}
	check := func(principal, interest float64) {
		t.Helper()
		s := mcpFinanceOutputAt(d, "get_financial_summary", now).(map[string]any)
		if len(d.Transactions) != 0 || finance.CashMovement(d, day, day).Net != principal+interest || s["monthIncomeRecorded"] != interest || s["monthNetRecorded"] != principal+interest || s["receivableBalance"] != 3000000-principal {
			t.Fatal(s)
		}
	}
	write("record_loan_repayment", "receipt1", map[string]any{"loanId": "loan1", "amount": 1e6, "interest": 5e4})
	check(1e6, 5e4)
	write("void_financial_record", "void1", map[string]any{"kind": "loan_receipt", "recordId": "receipt1", "reason": "wrong loan", "confirmed": true})
	check(0, 0)
	write("record_loan_repayment", "receipt2", map[string]any{"loanId": "loan1", "amount": 3e6})
	write("record_loan_repayment", "receipt3", map[string]any{"loanId": "loan1", "amount": 0.0, "interest": 5e4})
	check(3e6, 5e4)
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

func TestRecurringPlans(t *testing.T) {
	d := finance.Empty()
	call := func(name, key string, args map[string]any, want bool) {
		t.Helper()
		args["requestKey"] = "schedule-" + key
		_, err := applyMCPWrite(&d, name, args, key, "2027-01-01")
		if (err == nil) != want {
			t.Fatal(name, args, err)
		}
	}
	args := map[string]any{"title": "Nhà", "direction": "out", "amount": 3e6, "dueDate": "2027-01-31", "frequency": "monthly"}
	call("create_cash_plan", "missing", args, false)
	args["occurrences"] = 4.
	call("create_cash_plan", "jan", args, true)
	call("create_cash_plan", "duplicate", args, false)
	if len(d.CashPlans) != 4 || d.CashPlans[1].DueDate != "2027-02-28" || d.CashPlans[2].DueDate != "2027-03-31" || len(postings(d)) != 0 {
		t.Fatal(d)
	}
	if got := calculateRoom(d, time.Date(2027, 1, 1, 12, 0, 0, 0, spendZone)); got.Due != 3e6 {
		t.Fatal(got)
	}
	pay := map[string]any{"planId": "jan-3", "category": "Nhà", "amount": 2.9e6}
	call("settle_cash_plan", "ambiguous", pay, false)
	pay["partial"] = false
	call("settle_cash_plan", "paid", pay, true)
	call("settle_cash_plan", "again", pay, false)
	stop := map[string]any{"planId": "jan-2", "following": true}
	call("cancel_cash_plan", "stop", stop, false)
	if d.CashPlans[1].Status != "planned" {
		t.Fatal(d)
	}
	stop["confirmed"] = true
	call("cancel_cash_plan", "stop", stop, true)
	if d.CashPlans[0].Status != "planned" || d.CashPlans[1].Status != "cancelled" || d.CashPlans[2].LinkedTransactionID != "paid" || d.CashPlans[3].Status != "cancelled" || len(d.Transactions) != 1 || d.Transactions[0].Amount != 2.9e6 {
		t.Fatal(d)
	}
	for freq, want := range map[string]string{"daily": "2028-03-01", "weekly": "2028-03-07", "yearly": "2029-02-28"} {
		d = finance.Empty()
		args["frequency"], args["dueDate"], args["occurrences"] = freq, "2028-02-29", 5.
		call("create_cash_plan", "leap", args, true)
		if d.CashPlans[1].DueDate != want || freq == "yearly" && d.CashPlans[4].DueDate != "2032-02-29" {
			t.Fatal(d)
		}
	}
}

func TestSharedBillPreview(t *testing.T) {
	d := finance.Empty()
	a := server{aiKey: "test"}
	var rev int64
	call := aiCall{Name: "record_shared_expense", Arguments: `{"category":"Taxi","amount":350000,"personalAmount":100000,"shares":[{"name":"An","amount":250000}]}`, revision: &rev}
	for _, tc := range []struct {
		message string
		ok      bool
	}{{"Tôi trả cả tiền taxi 350k, phần tôi 100k, Lan 250k", false}, {"Tôi trả cả tiền taxi 350k, phần tôi 100k, An 250k", true}} {
		p, err := a.runAITool(nil, session{}, d, []aiMessage{{"assistant", "An đi cùng bạn?"}, {"user", tc.message}}, []string{"", "agent"}, call, nil, "")
		if err != nil || (p.Action != nil) != tc.ok || len(d.Transactions)+len(d.Receivables) != 0 {
			t.Fatal(err, p)
		}
		if tc.ok && !strings.Contains(p.Action.Preview[0], "An: 250.000 ₫") {
			t.Fatal(p)
		}
	}
}

func TestNamedBillAmounts(t *testing.T) {
	a := server{aiKey: "test"}
	var rev int64
	call := aiCall{Name: "record_shared_expense", Arguments: `{"category":"Taxi","amount":150000,"personalAmount":50000,"shares":[{"name":"Lan","amount":60000},{"name":"Bình","amount":40000}]}`, revision: &rev}
	for msg, ok := range map[string]bool{
		"Chia tiền taxi, Lan: 60k, Bình 40k, phần tôi 50k":  true,
		"Chia tiền taxi, LAN 40k, Bình: 60k, phần tôi 50k":  false,
		"Chia tiền taxi, Lan nợ mình 60k, Bình 40k":         true,
		"Chia tiền taxi, Lan nợ mình 40k, Bình 60k":         false,
		"Chia tiền taxi, phần tôi 60k, còn lại Lan và Bình": false,
	} {
		p, err := a.runAITool(nil, session{}, finance.Empty(), []aiMessage{{"user", msg}}, []string{"", "agent"}, call, nil, "")
		if err != nil || (p.Action != nil) != ok {
			t.Fatal(msg, p, err)
		}
	}
}

func TestSelectedSharedCard(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "one", Kind: "card", Name: "VCB", DueDay: 10, CreatedAt: "2026-01-01"}, {ID: "two", Kind: "card", Name: "VCB", DueDay: 10, CreatedAt: "2026-01-01"}}
	var rev int64
	call := aiCall{Name: "record_shared_expense", target: "two", Arguments: `{"category":"Taxi","amount":350000,"equal":true,"shares":[{"name":"An"}]}`, revision: &rev}
	a := server{aiKey: "test"}
	p, err := a.runAITool(nil, session{}, d, []aiMessage{{"user", "Chia đều tiền taxi 350k với An"}}, []string{"", "mcp", call.Name}, call, nil, "")
	if err != nil || p.Action == nil || p.Action.Args["debtId"] != "two" || d.Debts[1].Balance != 0 || !strings.Contains(p.Action.Preview[0], "350.000 ₫") {
		t.Fatal(p, err)
	}
	if _, err := applyMCPWrite(&d, call.Name, p.Action.Args, "bill", p.Action.Args["date"].(string)); err != nil || d.Debts[0].Balance != 0 || d.Debts[1].Balance != 350000 {
		t.Fatal(err, d)
	}
}

func TestTransactionNumber(t *testing.T) {
	for text, want := range map[string]int{
		"0": -1, "năm": -1, "hai?": -1, "5?": -1,
		"khoản thứ nhất": 1, "một": 1, "chọn số năm": 5, "5": 5,
		"năm nay chi bao nhiêu?": 0, "đổi thành 5 triệu": 0,
	} {
		if got := transactionNumber(text); got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}

func TestFullTransactionSearch(t *testing.T) {
	d := finance.Empty()
	const date = "2026-11-08"
	for _, id := range []string{"a", "b"} {
		d.Transactions = append(d.Transactions, finance.Transaction{ID: id, Type: "expense", Date: date, Wallet: "Tiền mặt", Category: "Đồ uống", Amount: 80000, Note: "private"})
	}
	for i := range 110 {
		d.Transactions = append(d.Transactions, finance.Transaction{ID: strconv.Itoa(i), Type: "expense", Date: "2026-12-09", Category: "Taxi", Amount: 9000})
	}
	d.Transactions = append(d.Transactions, finance.Transaction{ID: "refund", RefundOf: "b", Type: "income", Date: "2026-12-10", Category: "Đồ uống", Amount: 50000})
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	for op, fields := range map[string]map[string]any{
		"correct_transaction":   {"transactionId": "b"},
		"void_financial_record": {"kind": "transaction", "recordId": "b"},
		"record_refund":         {"transactionId": "b"},
	} {
		card := transactionChoice(d, op, fields, "a", 5)
		if card == nil || card.Revision != 5 || card.Amount == nil || *card.Amount != -80000 || !strings.Contains(card.Detail, "2 khoản") || strings.Contains(card.Detail, "private") {
			t.Fatal(op, card)
		}
		if transactionChoice(d, op, fields, "b", 5) != nil {
			t.Fatal("explicit receipt lost", op)
		}
	}
	const tool = "list_financial_records"
	args := map[string]any{"kind": "transaction", "wallet": "tien mat", "fromDate": date, "toDate": date, "direction": "expense", "amount": float64(80000), "query": "DO UONG", "limit": float64(1)}
	find := func() map[string]any {
		t.Helper()
		if err := validateExtra(tool, args); err != nil {
			t.Fatal(err)
		}
		out, err := readMCPRecords(d, tool, args)
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)
	}
	page := find()
	seen := map[string]string{}
	text := agentRecords(page, seen)
	if page["nextAfterId"] != "b" || page["matchCount"] != 2 || page["expenseVND"] != "160000" || seen["b"] == "" || len(seen) != 1 || strings.Contains(text, "private") || page["records"].([]foundTransaction)[0].Refunded != 50000 {
		t.Fatal(page, seen)
	}
	args["afterId"] = "b"
	page = find()
	if page["nextAfterId"] != nil || page["records"].([]foundTransaction)[0].ID != "a" || d.Transactions[0].Note != "private" {
		t.Fatal(page)
	}
	args["afterId"] = "not-visible"
	if _, err := readMCPRecords(d, tool, args); err == nil {
		t.Fatal("unknown cursor")
	}
	args = map[string]any{"kind": "transaction", "query": "đồ uống"}
	page = find()
	if page["netExpenseVND"] != "110000" || page["incomeVND"] != "0" || page["refundVND"] != "50000" {
		t.Fatal(page)
	}
	args["limit"] = float64(2)
	page = find()
	if page["nextAfterId"] != "b" || page["records"].([]foundTransaction)[0].ID != "refund" {
		t.Fatal(page)
	}
	args["afterId"] = "b"
	page = find()
	rows := page["records"].([]foundTransaction)
	if len(rows) != 1 || rows[0].ID != "a" || page["nextAfterId"] != nil || page["netExpenseVND"] != "110000" {
		t.Fatal(page)
	}
	args["afterId"] = "0"
	if _, err := readMCPRecords(d, tool, args); err == nil {
		t.Fatal("cursor outside filter")
	}
	delete(args, "afterId")
	d.Transactions[1].Category = "Cà phê"
	d.Transactions[len(d.Transactions)-1].Category = "Cà phê"
	if got := find(); got["matchCount"] != 3 {
		t.Fatal("missing drink subcategory", got)
	}
	args["query"] = "cafe"
	if got := find(); got["netExpenseVND"] != "30000" {
		t.Fatal("missing coffee alias", got)
	}
	d.Transactions[2].Category = "Giáo dục"
	for _, q := range []string{"học tập", "HOC TAP"} {
		args["query"] = q
		if got := find(); got["matchCount"] != 1 || got["expenseVND"] != "9000" {
			t.Fatal(q, got)
		}
	}
	for _, bad := range []map[string]any{{"kind": "transaction", "fromDate": "2026-02-29"}, {"kind": "transaction", "fromDate": "2026-03-01", "toDate": "2026-02-28"}, {"kind": "debt", "query": "name", "amount": float64(1)}, {"kind": "transaction", "limit": float64(0)}, {"kind": "transaction", "limit": float64(26)}, {"kind": "transaction", "owner": "other"}} {
		if validateExtra(tool, bad) == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestCategoryReportKeepsTripsSeparate(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{Type: "expense", Category: "Taxi tiếp khách", Amount: 250000},
		{Type: "expense", Category: "Taxi", Amount: 130000},
		{Type: "expense", Category: "Trà sữa", Amount: 60000},
	}
	totals := map[string]float64{}
	for _, row := range d.Transactions {
		totals[spendPath(row.Category)[0]] += row.Amount
	}
	if totals["đi lại"] != 380000 || totals["ăn uống"] != 60000 || len(categoryCatalog(d)) != 3 {
		t.Fatal(totals, categoryCatalog(d))
	}
	for _, row := range categoryCatalog(d) {
		if row.Name == "Taxi tiếp khách" && strings.Join(row.Path, "/") != "Đi lại/Taxi/Taxi tiếp khách" {
			t.Fatal(row)
		}
	}
	if spendPath("Công việc > Taxi tiếp khách")[0] != "công việc" {
		t.Fatal("overrode explicit parent")
	}
}

func TestChatStoredCategoryIdentity(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{Type: "expense", Category: "Taxi"}}
	d.Preferences.Categories = []finance.Category{
		{ID: "a", Kind: "expense", Name: "Gia đình > Xe", Archived: true},
		{ID: "b", Kind: "income", Name: "Dự án > Thù lao"},
	}
	for _, tc := range []struct{ kind, label, want string }{
		{"expense", "Taxi", "Đi lại > Taxi/thuê xe"},
		{"expense", "Cacao", "Ăn uống"},
		{"expense", "DI LAI> TAXI", "Đi lại > Taxi/thuê xe"},
		{"expense", "Ăn uống > Taxi", ""},
		{"expense", "Taxi tiếp khách 17h", ""},
		{"expense", "Gia đình > Xe", ""},
		{"income", "Taxi", ""},
		{"expense", "Lương", ""},
		{"income", "du an>thu lao", "Dự án > Thù lao"},
	} {
		args := map[string]any{"category": tc.label}
		q := resolveChatCategory(chatCatalog(d), args, tc.kind)
		if (q != "") != (tc.want == "") || q == "" && args["category"] != tc.want {
			t.Fatal(tc, q, args)
		}
	}
}

func TestChatCategoryResolution(t *testing.T) {
	empty, err := readMCPRecords(finance.Empty(), "list_financial_records", map[string]any{"kind": "category"})
	if err != nil || len(empty.(map[string]any)["defaults"].([]categoryGroup)) != 23 {
		t.Fatal(empty, err)
	}
	taxi := map[string]any{"category": "Taxi"}
	if resolveChatCategory(nil, taxi, "expense") != "" || taxi["category"] != "Đi lại > Taxi/thuê xe" {
		t.Fatal(taxi)
	}
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{Type: "income", Category: "Thu nhập > Taxi"},
		{Type: "expense", Category: "Công việc > Taxi"},
	}
	args := map[string]any{"category": "taxi"}
	rows := categoryCatalog(d)
	if q := resolveChatCategory(rows, args, "expense"); q != "" || args["category"] != "Công việc > Taxi" {
		t.Fatal(q, args)
	}
	d.Budgets = []finance.Budget{{Category: "Cá nhân > Taxi", Limit: 100000}}
	args["category"] = "Taxi"
	rows = categoryCatalog(d)
	q := resolveChatCategory(rows, args, "expense")
	if !strings.Contains(q, "Cá nhân > Taxi") || !strings.Contains(q, "Công việc > Taxi") || strings.Contains(q, "Thu nhập") || args["category"] != "Taxi" {
		t.Fatal(q, args)
	}
	args["category"] = "Cá nhân > Taxi"
	if resolveChatCategory(rows, args, "expense") != "" || args["category"] != "Cá nhân > Taxi" {
		t.Fatal(args)
	}
	rows = append(rows, categoryEntry{Name: "Đã ẩn", Archived: true}, categoryEntry{Name: "Mật khẩu"})
	if got := chatCategories(rows, "Taxi?"); len(got) != 3 {
		t.Fatal(got)
	}
}

func TestCategoryCreation(t *testing.T) {
	t.Run("nested default", func(t *testing.T) {
		d := finance.Empty()
		const path = "Đi lại > Taxi/thuê xe > Đi công tác"
		if _, err := changeCategory(&d, map[string]any{"operation": "create", "kind": "expense", "fromCategory": path}, "child"); err != nil {
			t.Fatal(err)
		}
		rows := personalCategories(d)
		args := map[string]any{"category": "Đi công tác"}
		if len(rows) != 1 || len(rows[0].Path) != 3 || resolveChatCategory(rows, args, "expense") != "" || args["category"] != path || len(d.Transactions) != 0 {
			t.Fatal(rows, args)
		}
	})
	d := finance.Empty()
	args := map[string]any{"operation": "create", "kind": "expense", "fromCategory": "Gia đình > Học đàn"}
	if _, err := changeCategory(&d, args, "a"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"gia đình>HỌC ĐÀN", "Gia đình > Gia đình", "A >> B", "Phí chuyển tiền"} {
		args["fromCategory"] = bad
		if _, err := changeCategory(&d, args, "b"); err == nil {
			t.Fatal(bad)
		}
	}
	args["kind"], args["fromCategory"] = "income", "Gia đình > Học đàn"
	if _, err := changeCategory(&d, args, "c"); err != nil {
		t.Fatal(err)
	}
	rows := categoryCatalog(d)
	if len(rows) != 2 || rows[0].Kind == rows[1].Kind || strings.Join(rows[0].Path, "/") != "Gia đình/Học đàn" || len(d.Transactions) != 0 {
		t.Fatal(rows)
	}
}

func TestCategoryLifecycle(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{ID: "buy", Type: "expense", Category: "Quà", Amount: 50000, Date: "2026-01-01"},
		{ID: "return", RefundOf: "buy", Type: "income", Category: "Quà", Amount: 10000, Date: "2026-01-02"},
		{ID: "pay", Type: "income", Category: "Quà", Amount: 90000, Date: "2026-01-02"},
		{ID: "other", Type: "expense", Category: "Hoa", Amount: 60000, Date: "2026-01-01"},
	}
	d.Budgets = []finance.Budget{{Category: "Quà", Limit: 100000}, {Category: "Hoa", Limit: 200000}}
	args := map[string]any{"operation": "merge", "kind": "expense", "fromCategory": "Quà", "toCategory": "Hoa"}
	if _, err := changeCategory(&d, args, "x"); err == nil || d.Transactions[0].Category != "Quà" {
		t.Fatal("budget collision")
	}
	d.Budgets = d.Budgets[:1]
	msg, err := changeCategory(&d, args, "x")
	if err != nil || !strings.Contains(msg, "1 giao dịch · 1 khoản hoàn") || d.Transactions[1].Category != "Hoa" || d.Transactions[2].Category != "Quà" || d.Budgets[0].Category != "Hoa" {
		t.Fatal(err, msg, d)
	}
	args["operation"] = "rename"
	args["fromCategory"] = "Hoa"
	args["toCategory"] = "Quà tặng"
	if _, err := changeCategory(&d, args, "y"); err != nil {
		t.Fatal(err)
	}
	cats := d.Preferences.Categories
	if cats[0].MergedInto != cats[1].ID || cats[1].ID != "x-target" || cats[1].Name != "Quà tặng" {
		t.Fatal(cats)
	}
	delete(args, "toCategory")
	args["fromCategory"] = "Quà tặng"
	for _, op := range []string{"archive", "restore"} {
		args["operation"] = op
		if _, err := changeCategory(&d, args, "z"); err != nil {
			t.Fatal(err)
		}
		next := d
		next.Transactions = append(next.Transactions, finance.Transaction{ID: "new", Category: "Quà tặng", Type: "expense"})
		if (checkArchived(d, next) != nil) != (op == "archive") {
			t.Fatal(op)
		}
	}
}

func TestMonthlyBudgetBatch(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Cafe", Limit: 100000}}
	row := func(label string, amount float64) any { return map[string]any{"category": label, "amount": amount} }
	write := func(second any) error {
		_, err := applyMCPWrite(&d, "set_budget", map[string]any{"requestKey": "budget-test", "budgets": []any{row("Cà phê", 200000), second}}, "id", "2026-12-21")
		return err
	}
	for _, bad := range []any{row("Cafe", 300000), row("Taxi", 0), row("Taxi", 1.5), nil} {
		if write(bad) == nil || len(d.Budgets) != 1 || d.Budgets[0].Limit != 100000 {
			t.Fatal(d.Budgets)
		}
	}
	if err := write(row("Taxi", 300000)); err != nil || len(d.Budgets) != 2 || d.Budgets[0].Limit != 200000 || d.Budgets[1].Limit != 300000 {
		t.Fatal(err, d.Budgets)
	}
}

func TestPartialCashPlan(t *testing.T) {
	for _, direction := range []string{"in", "out"} {
		d := finance.Empty()
		day := "2026-12-21"
		d.CashOpening = &finance.CashOpening{Date: day, Amount: 20e6}
		d.CashPlans = []finance.CashPlan{{ID: "salary", Title: "Test", SeriesID: "monthly", Direction: direction, Status: "planned", DueDate: day, Amount: 15e6}}
		args := map[string]any{"requestKey": "partial-one", "category": "Test", "amount": 5e6, "planId": "salary"}
		write := func() error { _, err := applyMCPWrite(&d, "settle_cash_plan", args, "paid", day); return err }
		if err := write(); err == nil || !strings.Contains(err.Error(), "10.000.000 ₫") || len(d.Transactions) != 0 || d.CashPlans[0].Status != "planned" {
			t.Fatal("ambiguous settlement", err)
		}
		args["partial"] = true
		if write() == nil || len(d.Transactions) != 0 || d.CashPlans[0].Status != "planned" {
			t.Fatal("missing due date")
		}
		args["remainingDueDate"] = "2026-12-31"
		if err := write(); err != nil {
			t.Fatal(err)
		}
		if write() == nil || len(d.CashPlans) != 2 || len(d.Transactions) != 1 {
			t.Fatal("duplicate settlement")
		}
		a, b := d.CashPlans[0], d.CashPlans[1]
		if a.Amount != 5e6 || a.LinkedTransactionID != "paid" || b.Amount != 10e6 || b.Status != "planned" || b.SeriesID != "monthly" || b.DueDate != "2026-12-31" || b.LinkedTransactionID != "" {
			t.Fatal(a, b)
		}
		r := calculateRoom(d, time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone))
		if direction == "in" && (*r.Cash != 25e6 || *r.Forecast != 35e6) || direction == "out" && (*r.Cash != 15e6 || *r.Forecast != 5e6) {
			t.Fatal(r)
		}
	}
}

func TestLoanNameSearch(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "d1", Name: "Cũ"}, {ID: "d2", Name: "Mới", Lender: "Anh Bình"}}
	d.Receivables = []finance.Receivable{{ID: "l1", Borrower: "Nam"}, {ID: "l2", Borrower: "Bình"}}
	for kind, id := range map[string]string{"debt": "d2", "receivable": "l2"} {
		args := map[string]any{"kind": kind, "query": "binh"}
		if err := validateExtra("list_financial_records", args); err != nil {
			t.Fatal(err)
		}
		result, err := readMCPRecords(d, "list_financial_records", args)
		seen := map[string]string{}
		agentRecords(result, seen)
		if _, ok := seen[id]; err != nil || !ok || len(seen) != 1 {
			t.Fatal(err, seen)
		}
	}
}

func TestRequiredDefaultCategories(t *testing.T) {
	d := finance.Empty()
	counts := map[string]int{}
	children := 0
	for _, g := range defaultGroups {
		counts[g.Kind]++
		children += len(g.Items)
		if g.Kind == "debt" {
			continue
		}
		for _, child := range append([]string{""}, g.Items...) {
			name := g.Name
			if child != "" {
				name += " > " + child
			}
			args := map[string]any{"category": name}
			if q := resolveChatCategory(nil, args, g.Kind); q != "" || args["category"] != name {
				t.Fatal(name, q, args)
			}
			if _, ok := spendFilterKey(name); !ok {
				t.Fatal(name)
			}
			if _, err := changeCategory(&d, map[string]any{"kind": g.Kind, "fromCategory": name, "operation": "create"}, "duplicate"); err == nil {
				t.Fatal(name)
			}
		}
	}
	if counts["expense"] != 12 || counts["income"] != 7 || counts["debt"] != 4 || children != 47 {
		t.Fatal(counts, children)
	}
}

func TestTransactionCashPreview(t *testing.T) {
	const today = "2026-12-21"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-10", Amount: 1000000}
	row := finance.Transaction{ID: "meal", Type: "expense", Category: "Ăn sáng", Date: today, Amount: 85000}
	d.Transactions = []finance.Transaction{row}
	corrected := row
	corrected.Amount = 65000
	if text := correctionPreview(d, d, corrected, today); !strings.Contains(text, "tăng "+vnd(20000)) {
		t.Fatal(text)
	}
	corrected.Date = "2026-12-09"
	if text := correctionPreview(d, d, corrected, today); !strings.Contains(text, "tăng "+vnd(85000)) {
		t.Fatal(text)
	}
	for _, tc := range []struct {
		row  finance.Transaction
		want string
	}{
		{row, "tăng " + vnd(85000)},
		{corrected, "số dư hiện tại không đổi"},
		{finance.Transaction{Type: "income", Date: today, Amount: 50000, RefundOf: "meal"}, "giảm " + vnd(50000)},
	} {
		text, err := deletionSummary(d, tc.row, "", today)
		if err != nil || !strings.Contains(text, tc.want) {
			t.Fatal(text, err)
		}
	}
}

func TestChatCatalogIsNotTransactionHistory(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{Category: "Taxi tiếp khách", Type: "expense"}}
	d.Preferences.Categories = []finance.Category{
		{Kind: "expense", Name: "Thú cưng > Khám bệnh"},
		{Kind: "expense", Name: "Đã ẩn", Archived: true},
		{Kind: "expense", Name: "Tên cũ", MergedInto: "new"},
		{Kind: "income", Name: "Tiền bản quyền"},
	}
	text := catalogReply(d)
	for _, s := range []string{"Taxi/thuê xe", "Thú cưng › Khám bệnh", "Thu · Tiền bản quyền", "Cho vay"} {
		if !strings.Contains(text, s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"Taxi tiếp khách", "Đã ẩn", "Tên cũ"} {
		if strings.Contains(text, s) {
			t.Fatal(s)
		}
	}
	for _, q := range []string{"Tạo danh mục Ăn vặt", "Xóa danh mục Cafe", "Danh mục nào tốn nhất?"} {
		if catalogQuestion.MatchString(searchText(normalizedQuestion(q))) {
			t.Fatal(q)
		}
	}
}

func TestRecurringReserve(t *testing.T) {
	d := finance.Empty()
	update := func(args map[string]any) error {
		args["requestKey"] = "test-reserve"
		if err := validateExtra("update_financial_preferences", args); err != nil {
			return err
		}
		_, err := applyMCPWrite(&d, "update_financial_preferences", args, "id", "2026-12-15")
		return err
	}
	if update(map[string]any{"reservePercent": 15.0}) == nil {
		t.Fatal("missing income")
	}
	if err := update(map[string]any{"monthlyIncome": 20e6, "reservePercent": 15.0, "essentials": 7e6}); err != nil || d.Preferences.Reserve != 3e6 || !d.Preferences.PlanConfigured {
		t.Fatal(err, d.Preferences)
	}
	if err := update(map[string]any{"monthlyIncome": 25000001.0}); err != nil || d.Preferences.Reserve != 3750001 {
		t.Fatal(err, d.Preferences)
	}
	raw, _ := json.Marshal(d)
	restored, err := finance.Decode(raw)
	if err != nil || restored.Preferences.ReservePercent != 15 {
		t.Fatal(err)
	}
	d = restored
	if update(map[string]any{"reservePercent": 101.0}) == nil || update(map[string]any{"reservePercent": 10.0, "reserve": 1e6}) == nil {
		t.Fatal("invalid reserve")
	}
	if err := update(map[string]any{"reserve": 2e6}); err != nil {
		t.Fatal(err)
	}
	if err := update(map[string]any{"monthlyIncome": 30e6}); err != nil || d.Preferences.Reserve != 2e6 || d.Preferences.ReservePercent != 0 {
		t.Fatal(err, d.Preferences)
	}
}
