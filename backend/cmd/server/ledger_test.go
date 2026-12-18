package main

import (
	"context"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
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
	if _, err := a.db.Exec("DELETE FROM users WHERE id=$1", owner); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := a.db.QueryRow("SELECT count(*) FROM ledger_pairs WHERE user_id=$1", owner).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
