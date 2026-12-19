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

//go:embed restore_accounts.sql
var restoreAccounts string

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

	// Delete a second account after the snapshot, including its chat and ledger.
	status, old := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"deleted@example.invalid","password":"Test-Only-Password-002"}`)
	var removed user
	var oldToken string
	if status != 201 || json.Unmarshal(old["user"], &removed) != nil || json.Unmarshal(old["token"], &oldToken) != nil {
		t.Fatal("seed deleted account", status)
	}
	if _, err := db.Exec("INSERT INTO ai_chats(id,user_id,messages) VALUES ($1,$1,'[]')", removed.ID); err != nil {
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
	if status, _ = reminderRequest(t, base, "DELETE", "/api/v1/account", oldToken, `{"password":"Test-Only-Password-002"}`); status != 200 {
		t.Fatal("delete after snapshot", status)
	}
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
	manifest := func() (string, string) {
		t.Helper()
		tx, e := db.BeginTx(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		if _, e = tx.ExecContext(ctx, restoreAccounts); e != nil {
			t.Fatal(e)
		}
		var active, fingerprint string
		if e = tx.QueryRowContext(ctx, "SELECT id, fingerprint FROM restored_accounts").Scan(&active, &fingerprint); e != nil || active != u.ID {
			t.Fatal("source manifest", e)
		}
		return active, fingerprint
	}
	active, fingerprint := manifest()
	cleanup := func(deleted, digest string) error {
		tx, e := restored.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer tx.Rollback()
		if _, e = tx.ExecContext(ctx, `SET LOCAL cu.restore_target='restored';
			CREATE TEMP TABLE confirmed_deletions(id uuid PRIMARY KEY) ON COMMIT DROP;
			CREATE TEMP TABLE active_accounts(id uuid PRIMARY KEY, fingerprint text NOT NULL) ON COMMIT DROP;
			`+restoreAccounts); e != nil {
			return e
		}
		if deleted != "" {
			if _, e = tx.ExecContext(ctx, "INSERT INTO confirmed_deletions VALUES ($1)", deleted); e != nil {
				return e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO active_accounts VALUES ($1,$2)", active, digest); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, restoreCleanup); e != nil {
			return e
		}
		return tx.Commit()
	}
	if cleanup("", fingerprint) == nil || cleanup(u.ID, fingerprint) == nil {
		t.Fatal("unverified restore accepted")
	}
	if status, _ = reminderRequest(t, base, "POST", "/api/v1/auth/password", token, `{"password":"Test-Only-Password-001","newPassword":"Test-Only-Password-003"}`); status != 200 {
		t.Fatal("rotate after snapshot", status)
	}
	_, fingerprint = manifest()
	if cleanup(removed.ID, fingerprint) == nil {
		t.Fatal("stale password accepted")
	}
	var n int
	if err = restored.QueryRow("SELECT count(*) FROM users").Scan(&n); err != nil || n != 2 {
		t.Fatal("failed cleanup did not roll back", err)
	}
	// Replay the verified rotation on the isolated copy before retrying.
	var currentHash string
	if err = db.QueryRow("SELECT password_hash FROM users WHERE id=$1", u.ID).Scan(&currentHash); err != nil {
		t.Fatal(err)
	}
	if _, err = restored.Exec("UPDATE users SET password_hash=$1 WHERE id=$2", currentHash, u.ID); err != nil {
		t.Fatal(err)
	}
	if err = cleanup(removed.ID, fingerprint); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"financial_states", "ai_chats", "sessions"} {
		if err = restored.QueryRow("SELECT count(*) FROM "+table+" WHERE user_id=$1", removed.ID).Scan(&n); err != nil || n != 0 {
			t.Fatal(table, err)
		}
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
