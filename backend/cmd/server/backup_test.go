package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"net/url"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

//go:embed restore_cleanup.sql
var restoreCleanup string

func TestBackupRestore(t *testing.T) {
	base, source := reminderTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	open := func(addr string) *sql.DB {
		t.Helper()
		db, err := sql.Open("pgx", addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open(source)
	status, auth := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"restore@example.invalid","password":"Test-Only-Password-001","device":"iOS"}`)
	var u user
	var token string
	if status != 201 || json.Unmarshal(auth["user"], &u) != nil || json.Unmarshal(auth["token"], &token) != nil {
		t.Fatal(status)
	}
	day := time.Now().In(spendZone).AddDate(0, 0, -1).Format(time.DateOnly)
	data := finance.Empty()
	data.Debts = []finance.Debt{{ID: "bank", Kind: "bank", Name: "Khoản vay", CreatedAt: day, DueDay: 25, Original: 50000000, Balance: 50000000, Minimum: 2000000, RepaymentType: "installment", APR: 12}}
	body, _ := json.Marshal(map[string]any{"revision": 0, "data": data, "owner": u.ID})
	if status, _ = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body)); status != 200 {
		t.Fatal("seed debt", status)
	}
	a := server{db: db}
	payment := map[string]any{"requestKey": "restore-payment", "debtId": "bank", "principal": 1.4e6, "interest": 590000.0, "fee": 10000.0, "date": day}
	if _, err := a.writeMCP(ctx, u.ID, "record_debt_payment", payment, nil); err != nil {
		t.Fatal(err)
	}
	photo, _ := json.Marshal(stateInput{Owner: u.ID, Revision: 2, PhotoExpenses: []photoExpense{{ID: "photo-restore", Date: day, Amount: 65000, Category: "Ăn uống"}}})
	if status, _ = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(photo)); status != 200 {
		t.Fatal("seed photo", status)
	}
	remind := `{"requestKey":"acf10fa7-8136-4f57-8602-02cee0c47110","title":"Trả góp","timeZone":"Asia/Ho_Chi_Minh","dueAt":"2099-01-31T08:00:00+07:00","monthly":true}`
	if status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", token, remind); status != 201 {
		t.Fatal("seed reminder", status)
	}
	if _, err := db.Exec(`INSERT INTO mcp_oauth_clients VALUES ('client','test','[]');
 INSERT INTO mcp_oauth_tokens SELECT id,id,'client','access','refresh','read','resource',now()+interval '5 minutes' FROM users;
 INSERT INTO push_devices(token,environment,user_id,session_hash) SELECT 'test','sandbox',user_id,token_hash FROM sessions;
 INSERT INTO email_codes(user_id,digest) SELECT id,'test' FROM users`); err != nil {
		t.Fatal(err)
	}

	// Use the same PostgreSQL major version as the isolated server, never a linked database.
	postgres, err := exec.LookPath("postgres")
	if err != nil {
		t.Fatal(err)
	}
	postgres, err = filepath.EvalSymlinks(postgres)
	if err != nil {
		t.Fatal(err)
	}
	run := func(tool string, args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(ctx, filepath.Join(filepath.Dir(postgres), tool), args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", tool, err, out)
		}
	}
	archive := filepath.Join(t.TempDir(), "book.dump")
	run("pg_dump", "--format=custom", "--file", archive, source)
	if _, err = db.Exec("CREATE DATABASE restored"); err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = "/restored"
	run("pg_restore", "--single-transaction", "--no-owner", "--no-privileges", "--dbname", target.String(), archive)
	restored := open(target.String())
	if err = migrate(ctx, restored); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, restoreCleanup); err == nil {
		t.Fatal("unguarded cleanup")
	}
	if _, err = restored.ExecContext(ctx, "SET LOCAL cu.restore_target='restored';"+restoreCleanup); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"financial_states", "financial_journal", "ledger_pairs", "ledger_checkpoint", "ai_chats", "mcp_write_receipts", "reminders", "reminder_requests"} {
		query := "SELECT jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t))::text FROM " + table + " t WHERE user_id=$1"
		var before, after string
		if err = db.QueryRowContext(ctx, query, u.ID).Scan(&before); err != nil {
			t.Fatal(table, err)
		}
		if err = restored.QueryRowContext(ctx, query, u.ID).Scan(&after); err != nil || before != after {
			t.Fatal("restore mismatch", table, err)
		}
	}
	var clean bool
	if err = restored.QueryRow("SELECT NOT EXISTS(SELECT FROM sessions) AND NOT EXISTS(SELECT FROM auth_limits) AND NOT EXISTS(SELECT FROM email_codes) AND NOT EXISTS(SELECT FROM mcp_oauth_tokens) AND NOT EXISTS(SELECT FROM push_devices)").Scan(&clean); err != nil || !clean {
		t.Fatal("stale credentials", err)
	}
	recovered := server{db: restored}
	if _, err = recovered.writeMCP(ctx, u.ID, "record_debt_payment", payment, nil); err != nil {
		t.Fatal(err)
	}
	if report, err := recovered.checkLedger(ctx, u.ID); err != nil || !report.Matched || report.Revision != 3 {
		t.Fatal(report, err)
	}
	var raw []byte
	if err = restored.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", u.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	d, err := finance.Decode(raw)
	if err != nil || len(d.Debts) != 1 || d.Debts[0].Balance != 48600000 || len(d.Payments) != 1 || d.Payments[0].Principal != 1400000 || d.Payments[0].Interest != 590000 || d.Payments[0].Fee != 10000 {
		t.Fatal("incorrect restored repayment", err)
	}
}
