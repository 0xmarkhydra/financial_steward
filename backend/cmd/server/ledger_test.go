package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestPostings(t *testing.T) {
	const day = "2026-12-19"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 5e6}
	d.CashPlans = []finance.CashPlan{{Status: "planned", Amount: 1e6}}
	d.Debts = []finance.Debt{
		{ID: "d", CreatedAt: day, Original: 5e6, Balance: 4e6, Origin: "new_cash", CashReceived: 4.8e6, Wallet: "Bank"},
		{ID: "c", CreatedAt: day, Kind: "card", Original: 1e6, Balance: 1.3e6},
		{ID: "h", CreatedAt: day, Original: 9e6, Balance: 9e6, Origin: "opening_spent"},
	}
	d.Payments = []finance.Payment{{ID: "p", Date: day, DebtID: "d", Principal: 1e6, Interest: 1e5, Fee: 2e4, Wallet: "Bank"}}
	d.Transactions = []finance.Transaction{
		{ID: "a", Date: day, Amount: 4e5, Type: "expense", CardID: "c", Category: "Sách"},
		{ID: "b", Date: day, Amount: 1e5, Type: "income", CardID: "c", RefundOf: "a", Category: "Sách"},
		{ID: "x", Date: day, Amount: 5e5, Type: "income", Category: "Lương", Wallet: "Bank"},
		{ID: "y", Date: day, Amount: 2e5, Type: "expense", Category: "Quà"},
	}
	d.Transfers = []finance.Transfer{{ID: "t", From: "Bank", To: "Ví", Date: day, Amount: 1e6, Fee: 5000}}
	d.Receivables = []finance.Receivable{{ID: "l", Date: day, Amount: 2e6, Receipts: []finance.LoanReceipt{{ID: "r", Date: day, Amount: 1e6, Interest: 2e4}}}}
	d.PhuongEntries = []finance.PhuongEntry{
		{ID: "i", Kind: "contribution", Date: day, Amount: 1e6, GroupID: "g"},
		{ID: "o", Kind: "payout", Date: day, Amount: 3e6, WithheldContribution: 1e6, GroupID: "g"},
		{ID: "f", Kind: "fee", Date: day, Amount: 2e4, GroupID: "g"},
	}
	b := postings(d)
	if !reconciles(d, b) || len(b) != 19 {
		t.Fatal(b)
	}
	balances := map[string]int64{}
	for _, p := range b {
		if p.Day != day || p.Amount <= 0 {
			t.Fatal(p)
		}
		balances[p.Debit] += p.Amount
		balances[p.Credit] -= p.Amount
	}
	if balances["expense:Sách"] != 300000 || balances["cash:bank"] != 3175000 || balances["pending:disbursement"] != 200000 || balances["phuong:g"] != -2000000 || balances["receivable:l"] != 1e6 || balances["fee:debt"] != 20000 {
		t.Fatal(balances)
	}
	d.Transactions[2].Date = "2026-12-18"
	if reconciles(d, b) {
		t.Fatal("same total but wrong wallet movement date")
	}
	d.Transactions[2].Date = day
	d.Debts[0].Balance++
	if reconciles(d, b) {
		t.Fatal("principal mismatch")
	}
}

func testLedger(t *testing.T, a *server, owner string) {
	ctx := context.Background()
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "same", Date: "2026-01-01", Amount: 50e3, Category: "Cacao", Type: "expense", Note: "private note"}}
	snapshot := func(rev int) {
		raw, _ := json.Marshal(d)
		if _, err := a.db.Exec("UPDATE financial_states SET data=$1,revision=$2 WHERE user_id=$3", raw, rev, owner); err != nil {
			t.Fatal(err)
		}
	}
	put := func(rev int, want int) {
		t.Helper()
		raw, _ := json.Marshal(map[string]any{"revision": rev, "data": d})
		r := httptest.NewRequest("PUT", "/api/v1/state", strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.putState(w, r, session{user: user{ID: owner}})
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check := func(rev int64, active, rows int) {
		t.Helper()
		got, err := a.checkLedger(ctx, owner)
		if err != nil || !got.Matched || got.Revision != rev || got.Pairs != active {
			t.Fatal(got, err)
		}
		var n int
		if err = a.db.QueryRow("SELECT count(*) FROM ledger_pairs WHERE user_id=$1", owner).Scan(&n); err != nil || n != rows {
			t.Fatal(err, n)
		}
	}
	snapshot(7)
	check(7, 1, 1)
	check(7, 1, 1)
	d.Transactions[0].Amount = 45000
	put(7, 200)
	put(7, 409)
	check(8, 1, 3)
	d.Transactions[0].Note = "changed"
	put(8, 200)
	check(9, 1, 3)
	d.Transactions[0].Amount = 30e3
	snapshot(10)
	check(10, 1, 5)
	d.Transactions[0].Amount = 29e3
	snapshot(10)
	if got, err := a.checkLedger(ctx, owner); err != nil || got.Matched {
		t.Fatal("undetected divergence", err, got)
	}
	d.Transactions[0].Amount = 30e3
	snapshot(10)
	d.Transactions = nil
	put(10, 200)
	check(11, 0, 6)
	if _, err := a.db.Exec("ALTER TABLE ledger_pairs ADD CONSTRAINT simulate_failure CHECK(amount<>55555) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	defer a.db.Exec("ALTER TABLE ledger_pairs DROP CONSTRAINT simulate_failure")
	d.Transactions = []finance.Transaction{{ID: "bad", Date: "2026-01-01", Amount: 55555, Category: "Chi", Type: "expense"}}
	put(11, 500)
	check(11, 0, 6)
	// Appending to a legacy null list must roll back the entire batch (including
	// its receipt) on a posting failure, then allow a corrected retry exactly once.
	row := map[string]any{"type": "expense", "date": "2026-01-01", "category": "Ca cao", "amount": float64(55555)}
	batch := map[string]any{"requestKey": "batch-rollback", "items": []any{
		map[string]any{"type": "income", "date": "2026-01-01", "category": "Lương", "amount": float64(100000)}, row,
	}}
	if _, err := a.writeMCP(ctx, owner, "record_transactions", batch, nil); err == nil {
		t.Fatal("expected ledger rejection")
	}
	check(11, 0, 6)
	row["amount"] = float64(40000)
	for range 2 {
		if _, err := a.writeMCP(ctx, owner, "record_transactions", batch, nil); err != nil {
			t.Fatal(err)
		}
		check(12, 2, 8)
	}
	d.Transactions = nil
	for i := range 100 {
		d.Transactions = append(d.Transactions, finance.Transaction{ID: strconv.Itoa(i), Wallet: "Ví " + strconv.Itoa(i), Date: "2026-12-18", Amount: 1000, Type: "expense", Category: "Ăn"})
	}
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 80000}}
	d.Preferences.DefaultWallet = "Ví 1"
	put(12, 200)
	args := map[string]any{"requestKey": "wallet-bound", "type": "expense", "amount": float64(1000), "category": "Taxi", "wallet": "Ví mới"}
	if _, err := a.writeMCP(ctx, owner, "record_transaction", args, nil); err == nil {
		t.Fatal("accepted 101st wallet")
	}
	delete(args, "wallet")
	res, err := a.writeMCP(ctx, owner, "record_transaction", args, nil)
	if err != nil || res.(map[string]any)["record"].(finance.Transaction).Wallet != "Ví 1" {
		t.Fatal("lost default wallet", err)
	}
	if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Revision != 14 || report.Pairs != 101 {
		t.Fatal(report, err)
	}
	today := time.Now().In(spendZone).Format(time.DateOnly)
	photos := stateInput{Revision: 14, Owner: owner, PhotoExpenses: []photoExpense{
		{ID: "photo-1", Date: today, Amount: 70000, Category: "Ăn uống"},
		{ID: "photo-2", Date: "2020-01-01", Amount: 98000, Category: "Đi lại"},
	}}
	save := func(want int) {
		t.Helper()
		raw, _ := json.Marshal(photos)
		r := httptest.NewRequest("PUT", "/api/v1/state", strings.NewReader(string(raw)))
		w := httptest.NewRecorder()
		a.putState(w, r, session{user: user{ID: owner}})
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if _, err := a.db.Exec("ALTER TABLE ai_chats ADD CONSTRAINT reject_photos CHECK (false) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	func() {
		defer a.db.Exec("ALTER TABLE ai_chats DROP CONSTRAINT reject_photos")
		save(500)
	}()
	save(200)
	save(409)
	photos.Revision++
	save(400)
	photos.PhotoExpenses = photos.PhotoExpenses[:1]
	photos.PhotoExpenses[0].ID = "photo-3"
	save(409) // Same payment, different device ID and a fresh revision.
	photos.PhotoExpenses[0].Amount = 71000
	second := photos.PhotoExpenses[0]
	second.ID = "photo-4"
	photos.PhotoExpenses = append(photos.PhotoExpenses, second)
	save(409) // Two indistinguishable receipts must wait for clarification.
	photos.PhotoExpenses = photos.PhotoExpenses[:1]
	save(200)
	var ok bool
	if err := a.db.QueryRow(`SELECT jsonb_array_length(messages)=6 AND messages->1->'card'->>'detail'='Ví 1'
 AND messages->3->'card'->>'id'='photo-2' AND NOT (messages->3->'card' ? 'detail')
 AND NOT (messages->1 ? 'spendingAlerts')
 AND messages->3->'spendingAlerts'->0->>'amount'='10000'
 AND messages->3->>'importSummary' LIKE '%2 khoản%'
 AND messages->5->'spendingAlerts'->0->>'amount'='61000'
 AND messages->5->'transactionIds'->>0='photo-3'
 FROM ai_chats WHERE user_id=$1`, owner).Scan(&ok); err != nil || !ok {
		t.Fatal("photo history", ok, err)
	}
	if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Pairs != 104 {
		t.Fatal(report, err)
	}
	var thread string
	if err := a.db.QueryRow("SELECT id FROM ai_chats WHERE user_id=$1", owner).Scan(&thread); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id     string
		status int
	}{{"photo-2", 409}, {"photo-3", 200}} {
		body, _ := json.Marshal(receiptTurn{Owner: owner, Thread: thread, Record: tc.id, Revision: 16, Text: "đổi thành 55k"})
		w := httptest.NewRecorder()
		a.receiptCommand(w, httptest.NewRequest("POST", "/api/v1/ai/receipt-turn", strings.NewReader(string(body))), session{user: user{ID: owner}})
		if w.Code != tc.status {
			t.Fatal(tc, w.Body.String())
		}
	}
	if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Revision != 17 {
		t.Fatal(report, err)
	}
	if _, err := a.db.Exec("DELETE FROM users WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM ledger_pairs WHERE user_id=$1", owner).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestBookBackfill(t *testing.T) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := server{db: db}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	seed := func(amount float64) string {
		owner, _ := seedSpending(t, db, samples+2, "2026-12-18", amount)
		if _, err := db.Exec("UPDATE financial_states SET revision=3 WHERE user_id=$1", owner); err != nil {
			t.Fatal(err)
		}
		return owner
	}
	busy, broken, healthy := seed(1000), seed(2000), seed(3000)
	// A failing index insert must also roll back the new ledger snapshot.
	if _, err := db.Exec("ALTER TABLE spend_items ADD CONSTRAINT reject_one CHECK(amount<>2000)"); err != nil {
		t.Fatal(err)
	}
	lock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err = lock.ExecContext(ctx, "SELECT 1 FROM financial_states WHERE user_id=$1 FOR UPDATE", busy); err != nil {
		t.Fatal(err)
	}
	check := func(owner string, amount int) {
		t.Helper()
		var rev, ledger, index, pairs, total, journal int
		err := db.QueryRowContext(ctx, `SELECT s.revision,coalesce(l.revision,0),coalesce(i.revision,0),
		 (SELECT count(*) FROM ledger_pairs WHERE user_id=$1),
		 (SELECT coalesce(sum(amount),0) FROM spend_items WHERE user_id=$1),
		 (SELECT count(*) FROM financial_journal WHERE user_id=$1)
		 FROM financial_states s LEFT JOIN ledger_checkpoint l USING(user_id)
		 LEFT JOIN spend_index i USING(user_id) WHERE s.user_id=$1`, owner).Scan(&rev, &ledger, &index, &pairs, &total, &journal)
		if err != nil || rev != 3 || journal != 0 || total != amount || amount == 0 && (ledger != 0 || index != 0 || pairs != 0) || amount > 0 && (ledger != 3 || index != 3 || pairs != 1) {
			t.Fatal(err, rev, ledger, index, pairs, total, journal)
		}
	}
	a.backfillBooks(ctx)
	check(busy, 0)
	check(broken, 0)
	check(healthy, 3000)
	if err = lock.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("ALTER TABLE spend_items DROP CONSTRAINT reject_one"); err != nil {
		t.Fatal(err)
	}
	a.backfillBooks(ctx)
	a.backfillBooks(ctx)
	check(busy, 1000)
	check(broken, 2000)
	check(healthy, 3000)
	if _, err = db.Exec("UPDATE ledger_pairs SET amount=amount+1 WHERE user_id=$1", broken); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("DELETE FROM spend_index WHERE user_id=$1", broken); err != nil {
		t.Fatal(err)
	}
	a.backfillBooks(ctx)
	var count int
	if err = db.QueryRow("SELECT count(*) FROM spend_index WHERE user_id=$1", broken).Scan(&count); err != nil || count != 0 {
		t.Fatal("unreconciled book published", count, err)
	}
}

func TestBookAccountIsolation(t *testing.T) {
	base, _ := reminderTestServer(t)
	call := func(method, path, token, body string, want int) map[string]json.RawMessage {
		t.Helper()
		status, r := reminderRequest(t, base, method, "/api/v1/"+path, token, body)
		if status != want {
			t.Fatalf("%s %s: got %d want %d", method, path, status, want)
		}
		return r
	}
	register := func(name string) (string, string) {
		auth := call("POST", "auth/register", "", `{"email":"`+name+`@example.invalid","password":"test-only-password-123!"}`, 201)
		var u user
		var token string
		if json.Unmarshal(auth["user"], &u) != nil || json.Unmarshal(auth["token"], &token) != nil || u.ID == "" {
			t.Fatal("invalid registration")
		}
		return u.ID, token
	}
	owner, one := register("one")
	_, two := register("two")
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "item-private", Type: "expense", Amount: 43210, Date: "2026-01-01", Category: "Private"}}
	body, _ := json.Marshal(map[string]any{"owner": owner, "revision": 0, "data": d})
	call("PUT", "state", one, string(body), 200)
	call("PUT", "state", two, string(body), 409)
	call("GET", "state?view=savings-check-in&owner="+owner, two, "", 409)
	call("GET", "state?view=daily-check-in&owner="+owner, two, "", 409)
	if daily := call("GET", "state?view=daily-check-in&owner="+owner, one, "", 200); string(daily["limit"]) != "null" || len(daily) != 3 {
		t.Fatal(daily)
	}
	call("GET", "state?view=week-check-in&owner="+owner, two, "", 409)
	if week := call("GET", "state?view=week-check-in&owner="+owner, one, "", 200); string(week["prompt"]) != `""` || week["data"] != nil {
		t.Fatal(week)
	}
	call("GET", "state?view=categories&owner="+owner, two, "", 409)
	if catalog := call("GET", "state?view=categories&owner="+owner, one, "", 200); !strings.Contains(string(catalog["categories"]), "Private") || catalog["data"] != nil {
		t.Fatal(catalog)
	}
	for _, path := range []string{"state", "journal"} {
		first, _ := json.Marshal(call("GET", path, one, "", 200))
		second, _ := json.Marshal(call("GET", path, two, "", 200))
		if !strings.Contains(string(first), "43210") || strings.Contains(string(second), "43210") {
			t.Fatal(path, "unexpected account data")
		}
	}
}

func TestOpeningReceivable(t *testing.T) {
	const day = "2026-12-28"
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "food", Date: day, Type: "expense", Category: "Ăn", Amount: 500000}}
	_, err := applyMCPWrite(&d, "record_loan_given", map[string]any{"requestKey": "opening-test", "borrower": "Tú", "amount": 1.5e6, "origin": "opening", "dueDate": "2026-12-20"}, "loan", day)
	if err != nil {
		t.Fatal(err)
	}
	if finance.CashMovement(d, day, day).Net != -500000 || loanProgress(d.Receivables[0], day).Remaining != 1500000 || !reconciles(d, postings(d)) {
		t.Fatal("opening changed cash or lost principal")
	}
	_, err = applyMCPWrite(&d, "record_loan_repayment", map[string]any{"requestKey": "receipt-test", "loanId": "loan", "amount": 5e5, "date": "2026-12-27"}, "receipt", day)
	if err != nil {
		t.Fatal(err)
	}
	if finance.CashMovement(d, "2026-12-27", day).Net != 0 || loanProgress(d.Receivables[0], day).Remaining != 1000000 || !reconciles(d, postings(d)) {
		t.Fatal("receipt not counted once")
	}
	d.Receivables[0].Wallet = "Bank"
	if d.Validate() == nil {
		t.Fatal("opening accepted wallet")
	}
}
