package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// Opt-in isolated database. Never use the application's DATABASE_URL.
func TestMCPPostgresIntegration(t *testing.T) {
	if os.Getenv("MCP_TEST_LOCAL_POSTGRES") != "1" {
		t.Skip("set MCP_TEST_LOCAL_POSTGRES=1 to run isolated PostgreSQL test")
	}
	postgres, err := exec.LookPath("postgres")
	if err != nil {
		t.Fatal(err)
	}
	postgres, err = filepath.EvalSymlinks(postgres)
	if err != nil {
		t.Fatal(err)
	}
	init := filepath.Join(filepath.Dir(postgres), "initdb")
	ctl := filepath.Join(filepath.Dir(postgres), "pg_ctl")
	dir, err := os.MkdirTemp("/tmp", "fs-mcp-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	data := filepath.Join(dir, "db")
	run := func(binary string, args ...string) {
		t.Helper()
		b, e := exec.Command(binary, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("%s: %v: %s", binary, e, b)
		}
	}
	run(init, "-D", data, "-A", "trust", "-U", "test", "--no-locale", "-E", "UTF8")
	run(ctl, "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-o", "-h '' -k "+dir, "-w", "start")
	defer func() { _ = exec.Command(ctl, "-D", data, "-m", "fast", "-w", "stop").Run() }()
	u := url.URL{Scheme: "postgres", User: url.User("test"), Host: "localhost", Path: "/postgres"}
	q := u.Query()
	q.Set("host", dir)
	q.Set("sslmode", "disable")
	u.RawQuery = q.Encode()
	db, err := sql.Open("pgx", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err = migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://mcp.example.test")
	a := &server{db: db, aiKey: "test-category"}
	seed := func(email, scope string) (string, string) {
		t.Helper()
		uid, _ := id()
		tid, _ := id()
		raw, _ := oauthRandom()
		if _, e := db.Exec("INSERT INTO users(id,email,password_hash) VALUES($1,$2,'test')", uid, email); e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(finance.Empty())
		if _, e := db.Exec("INSERT INTO financial_states(user_id,revision,data) VALUES($1,0,$2)", uid, b); e != nil {
			t.Fatal(e)
		}
		if _, e := db.Exec("INSERT INTO mcp_oauth_tokens(id,user_id,client_id,access_hash,scope,resource,access_expires_at) VALUES($1,$2,'test-client',$3,$4,$5,now()+interval '15 minutes')", tid, uid, oauthHash(raw), scope, oauthResource()); e != nil {
			t.Fatal(e)
		}
		return uid, raw
	}
	if _, e := db.Exec("INSERT INTO mcp_oauth_clients(client_id,client_name,redirect_uris) VALUES('test-client','Test','[]')"); e != nil {
		t.Fatal(e)
	}
	uid, write := seed("test1@example.invalid", oauthReadScope+" "+oauthWriteScope)
	other, read := seed("test2@example.invalid", oauthReadScope)
	t.Run("recent social web session requires explicit same-account consent", func(t *testing.T) {
		const email = "social@example.invalid"
		owner, _ := seed(email, oauthReadScope)
		if _, err := db.Exec("UPDATE users SET provider='apple', password_hash='!' WHERE id=$1", owner); err != nil {
			t.Fatal(err)
		}
		auth, err := createSession(ctx, db, user{ID: owner}, true, "")
		if err != nil {
			t.Fatal(err)
		}
		requestID, _ := oauthRandom()
		if _, err = db.Exec(`INSERT INTO mcp_oauth_pending VALUES ($1,'test-client','https://chatgpt.com/connector_platform_oauth_redirect','challenge','finance:read',$2,'opaque-state',now()+interval '10 minutes')`, oauthHash(requestID), oauthResource()); err != nil {
			t.Fatal(err)
		}
		post := func(origin, form string, code int, contains string) {
			t.Helper()
			r := httptest.NewRequest("POST", "/oauth/authorize", strings.NewReader("request_id="+requestID+"&"+form))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Origin", origin)
			r.AddCookie(&http.Cookie{Name: webCookieName, Value: auth.Token})
			w := httptest.NewRecorder()
			a.oauthAuthorize(w, r)
			if w.Code != code || !strings.Contains(w.Body.String(), contains) || strings.Contains(w.Body.String(), auth.Token) {
				t.Fatalf("unexpected response %d, want %d (%s)", w.Code, code, contains)
			}
		}
		post("", "preview_web=yes", 403, "invalid_web_origin")
		post(oauthOrigin(), "preview_web=yes&consent=yes", 200, `name="web_account" value="social@example.invalid"`)
		post(oauthOrigin(), "web_account="+email, 400, "consent_required")
		post(oauthOrigin(), "web_account=other@example.invalid&consent=yes", 200, "Chưa tìm thấy phiên")
		if _, err = db.Exec("UPDATE sessions SET created_at=now()-interval '11 minutes' WHERE user_id=$1", owner); err != nil {
			t.Fatal(err)
		}
		post(oauthOrigin(), "web_account="+email+"&consent=yes", 200, "Chưa tìm thấy phiên")
		if _, err = db.Exec("UPDATE users SET provider='google' WHERE id=$1", owner); err != nil {
			t.Fatal(err)
		}
		auth, err = createSession(ctx, db, user{ID: owner}, true, "")
		if err != nil {
			t.Fatal(err)
		}
		post(oauthOrigin(), "preview_web=yes", 200, email)
		post(oauthOrigin(), "web_account="+email+"&consent=yes", 303, "")
		var scope string
		if err = db.QueryRow("SELECT scope FROM mcp_oauth_codes WHERE user_id=$1", owner).Scan(&scope); err != nil || scope != oauthReadScope {
			t.Fatal(err, scope)
		}
		post(oauthOrigin(), "web_account="+email+"&consent=yes", 400, "consent_session_expired_or_used")
	})
	t.Run("account scoped connection permissions and revocation", func(t *testing.T) {
		account, _ := seed("revoke@example.invalid", oauthReadScope+" "+oauthWriteScope)
		check := func(owner string, count, writers int) {
			t.Helper()
			rec := httptest.NewRecorder()
			a.mcpOAuthStatus(rec, httptest.NewRequest("GET", "/api/v1/mcp/status", nil), session{user: user{ID: owner}})
			var status struct {
				AuthorizedConnections, WriteConnections int
				Catalog                                 map[string][]string
			}
			if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &status) != nil || status.AuthorizedConnections != count || status.WriteConnections != writers || len(status.Catalog[oauthReadScope]) != 10 || len(status.Catalog[oauthWriteScope]) != 43 || len(status.Catalog[oauthReminderScope]) != 4 {
				t.Fatal(rec.Body.String())
			}
		}
		check(account, 1, 1)
		check(other, 1, 0)
		if _, err := db.Exec("UPDATE mcp_oauth_tokens SET access_expires_at=now()-interval '1 hour' WHERE user_id=$1", account); err != nil {
			t.Fatal(err)
		}
		check(account, 0, 0)
		if _, err := db.Exec("UPDATE mcp_oauth_tokens SET refresh_expires_at=now()+interval '1 day',refresh_hash='live' WHERE user_id=$1", account); err != nil {
			t.Fatal(err)
		}
		check(account, 1, 1)
		rec := httptest.NewRecorder()
		a.revokeMCPAccess(rec, httptest.NewRequest("POST", "/api/v1/mcp/revoke", nil), session{user: user{ID: account}})
		if rec.Code != 200 {
			t.Fatal(rec.Body.String())
		}
		check(account, 0, 0)
		check(uid, 1, 1)
		check(other, 1, 0)
	})
	call := func(tok, name string, args map[string]any) (map[string]any, error) {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(string(b)))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		a.mcpWithAuth(a.mcp)(rec, req)
		var reply struct {
			Result struct {
				IsError           bool           `json:"isError"`
				StructuredContent map[string]any `json:"structuredContent"`
				Content           []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"result"`
		}
		if e := json.Unmarshal(rec.Body.Bytes(), &reply); e != nil || len(reply.Result.Content) != 1 {
			return nil, &testMCPError{rec.Body.String()}
		}
		if reply.Result.IsError {
			return nil, &testMCPError{reply.Result.Content[0].Text}
		}
		var out map[string]any
		if e := json.Unmarshal([]byte(reply.Result.Content[0].Text), &out); e != nil {
			return nil, e
		}
		if name == "reconcile_debt_balance" && !reflect.DeepEqual(out["card"], reply.Result.StructuredContent["card"]) {
			return nil, &testMCPError{"structured debt receipt mismatch"}
		}
		return out, nil
	}
	t.Run("contract statement remaining costs", func(t *testing.T) {
		owner, token := seed("contract-statement@example.invalid", oauthReadScope+" "+oauthWriteScope)
		now := time.Now().In(spendZone)
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, spendZone)
		d := finance.Empty()
		d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 3e6, Balance: 3e6, Minimum: 1110000, DueDay: 1, CreatedAt: first.AddDate(0, -1, 0).Format(time.DateOnly), RepaymentType: "installment", FixedPlan: &finance.FixedPlan{FirstDueDate: first.Format(time.DateOnly), Months: 3, LastPayment: 1110000, Fees: 30000, PeriodicFee: 10000}}}
		raw, _ := json.Marshal(d)
		if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner); err != nil {
			t.Fatal(err)
		}
		args := map[string]any{"debtId": "loan", "confirmed": true, "source": "statement", "requestKey": "contract-snapshot", "asOf": now.Format(time.DateOnly), "balance": 2e6, "paidPeriods": 1, "totalPeriods": 3, "nextDueDate": first.AddDate(0, 1, 0).Format(time.DateOnly), "nextAmount": 1110000}
		if _, err := call(token, "reconcile_debt_balance", args); err != nil {
			t.Fatal(err)
		}
		list, err := call(token, "list_financial_records", map[string]any{"kind": "debt"})
		if err != nil {
			t.Fatal(err)
		}
		loan := list["records"].([]any)[0].(map[string]any)
		if loan["plannedTotalRemaining"] != float64(2220000) || loan["financingCostPaid"] != float64(0) || loan["nonCashPrincipalReduction"] != 1e6 {
			t.Fatal(loan)
		}
	})
	t.Run("installment statement retry and schedule readback", func(t *testing.T) {
		owner, token := seed("loan-schedule@example.invalid", oauthReadScope+" "+oauthWriteScope)
		now := time.Now().In(spendZone)
		next := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, spendZone).Format(time.DateOnly)
		d := finance.Empty()
		d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "installment", RepaymentType: "installment", Original: 30000000, Balance: 30000000, Minimum: 1900000, DueDay: 21, CreatedAt: now.AddDate(-1, 0, 0).Format(time.DateOnly)}}
		raw, _ := json.Marshal(d)
		if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner); err != nil {
			t.Fatal(err)
		}
		send := func(name string, args map[string]any) map[string]any {
			t.Helper()
			out, err := call(token, name, args)
			if err != nil {
				t.Fatal(name, err)
			}
			return out
		}
		send("update_debt", map[string]any{"debtId": "loan", "requestKey": "loan-schedule-day", "confirmed": true, "reason": "new schedule", "dueDay": 1})
		args := map[string]any{"debtId": "loan", "requestKey": "loan-schedule-confirm", "confirmed": true, "source": "statement", "asOf": now.Format(time.DateOnly), "balance": 29501270, "paidPeriods": 1, "totalPeriods": 30, "nextDueDate": next, "nextAmount": 1823731}
		first := send("reconcile_debt_balance", args)
		second := send("reconcile_debt_balance", args)
		for _, receipt := range []map[string]any{first, second} {
			card, ok := receipt["card"].(map[string]any)
			if !ok || card["type"] != "debt" || card["id"] != "loan" || card["amount"] != float64(29501270) || card["revision"] != first["revision"] {
				t.Fatal(receipt)
			}
			detail, _ := card["detail"].(string)
			for _, expected := range []string{"1/30", "Còn 29 kỳ", next, vnd(1823731), "Không ghi thanh toán"} {
				if !strings.Contains(detail, expected) {
					t.Fatal(detail)
				}
			}
		}
		if first["saved"] != true || first["revision"] != second["revision"] {
			t.Fatal(first, second)
		}
		list := send("list_financial_records", map[string]any{"kind": "debt"})
		rows := list["records"].([]any)
		if len(rows) != 1 {
			t.Fatal(list)
		}
		loan := rows[0].(map[string]any)
		if loan["principalPaidRecorded"] != float64(0) || loan["nonCashPrincipalReduction"] != float64(498730) || loan["financingCostPaid"] != float64(0) || !strings.Contains(first["debtReceipt"].(string), "Không ghi thanh toán") || first["debtReceipt"] != second["debtReceipt"] {
			t.Fatal(loan, first, second)
		}
		if loan["balance"] != float64(29501270) || loan["dueDay"] != float64(1) || loan["installmentStatement"] == nil {
			t.Fatal(loan)
		}
		schedule := send("list_upcoming_payments", map[string]any{"period": "next_month"})
		if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		saved, err := finance.Decode(raw)
		if err != nil || len(saved.Debts) != 1 || len(saved.DebtReconciliations) != 1 || len(saved.Payments) != 0 || len(saved.Transactions) != 0 {
			t.Fatal("unexpected ledger after retry", err)
		}
		snapshot := withStatements(saved, now.Format(time.DateOnly))
		v := snapshot.Debts[0]
		firstMonth, _ := time.Parse(time.DateOnly, next)
		lastMonth := firstMonth.AddDate(0, 28, 0)
		after := lastMonth.AddDate(0, 1, 0)
		if expiredPlan(v, lastMonth) || v.MonthlyDue(lastMonth, 0) != 1900000 || !expiredPlan(v, after) || v.MonthlyDue(after, 0) != 0 {
			t.Fatal("statement must stop after 29 remaining periods")
		}
		if question := missingPaymentQuestion(saved, after); question != expiredQuestion(v) {
			t.Fatal("remaining principal needs reconciliation before spending advice", question)
		}
		if schedule["plannedOutflow"] != float64(1823731) {
			t.Fatal(schedule)
		}
		revised := next[:8] + "15"
		send("update_debt", map[string]any{"debtId": "loan", "confirmed": true, "reason": "revised statement date", "requestKey": "loan-schedule-revised", "dueDay": 15, "firstDueDate": revised})
		readback := send("list_financial_records", map[string]any{"kind": "debt"})
		record := readback["records"].([]any)[0].(map[string]any)
		statement := record["installmentStatement"].(map[string]any)
		if statement["nextDueDate"] != revised || statement["originalNextDueDate"] != next || record["balance"] != float64(29501270) {
			t.Fatal(record)
		}
		updated := send("list_upcoming_payments", map[string]any{"period": "next_month"})
		dates := updated["deadlines"].([]any)
		if len(dates) != 1 || dates[0].(map[string]any)["date"] != revised || updated["plannedOutflow"] != float64(1823731) {
			t.Fatal(updated)
		}
	})
	t.Run("spending assumptions are explicit and never saved", func(t *testing.T) {
		owner, token := seed("unlisted-mcp@example.invalid", oauthReadScope)
		now := time.Now().In(spendZone)
		d := finance.Empty()
		d.CashOpening = &finance.CashOpening{Date: now.Format(time.DateOnly), Amount: 10e6}
		d.Preferences.PlanConfigured, d.Preferences.Reserve = true, 1e6
		d.Debts = []finance.Debt{{ID: "personal", Name: "Loan", Kind: "personal", CreatedAt: now.Format(time.DateOnly), Original: 9e6, Balance: 9e6, RepaymentType: "flexible", APR: 12}}
		d.CashPlans = []finance.CashPlan{{ID: "bill", Title: "Hóa đơn", Direction: "out", Amount: 1e6, DueDate: now.Format(time.DateOnly), Status: "planned"}}
		raw, _ := json.Marshal(d)
		if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner); err != nil {
			t.Fatal(err)
		}
		args := map[string]any{"view": "extraDebt"}
		before, err := call(token, "suggest_spending_budget", args)
		if err != nil || before["card"].(map[string]any)["amount"] != nil || !strings.Contains(before["message"].(string), debtBillsPrompt) {
			t.Fatal(before, err)
		}
		args["unlistedBills"] = []float64{2e6}
		debtResult, err := call(token, "suggest_spending_budget", args)
		if err != nil || debtResult["card"].(map[string]any)["amount"] != float64(6e6) {
			t.Fatal(debtResult, err)
		}
		args["trialReserve"] = 3e6
		withReserve, err := call(token, "suggest_spending_budget", args)
		if err != nil || withReserve["card"].(map[string]any)["amount"] != float64(4e6) {
			t.Fatal(withReserve, err)
		}
		history, err := call(token, "analyze_spending_behavior", map[string]any{"view": "recorded"})
		if err != nil || history["card"].(map[string]any)["type"] != "spending" || history["purchaseAdvice"] != nil {
			t.Fatal(history, err)
		}
		unknown, err := call(token, "analyze_spending_behavior", map[string]any{"purchasePrice": 5e6})
		if err != nil || unknown["assumptionsRequired"] != "unlistedBills" || unknown["cashRoom"] != nil || unknown["purchaseAdvice"] != nil {
			t.Fatal(unknown, err)
		}
		living := map[string]any{"label": "Sinh hoạt", "amount": 9e6}
		family := map[string]any{"view": "household", "trialIncome": 24e6, "trialSaving": 5e6, "monthlyCosts": []any{
			map[string]any{"label": "Thuê nhà", "amount": 7e6}, living, map[string]any{"label": "Trả nợ", "amount": 4e6},
		}}
		for _, title := range []string{"Thiếu mỗi tháng", "Còn lại mỗi tháng"} {
			out, err := call(token, "suggest_spending_budget", family)
			if err != nil {
				t.Fatal(err)
			}
			card := out["card"].(map[string]any)
			if card["title"] != title || card["amount"] != 1e6 {
				t.Fatal(card)
			}
			if title == "Thiếu mỗi tháng" && !strings.Contains(card["detail"].(string), "4.000.000") {
				t.Fatal(card)
			}
			living["amount"] = 7e6
		}
		family["planMonths"], family["openingCash"] = 2.0, 3e6
		projected, err := call(token, "suggest_spending_budget", family)
		if err != nil {
			t.Fatal(err)
		}
		if card := projected["card"].(map[string]any); card["householdNet"] != 5e6 || card["amount"] != 5e6 {
			t.Fatal(card)
		}
		delete(family, "planMonths")
		delete(family, "openingCash")
		family["trialCash"] = 50e6
		if _, err := call(token, "suggest_spending_budget", family); err == nil {
			t.Fatal("mixed household and ledger inputs")
		}
		known, err := call(token, "analyze_spending_behavior", map[string]any{"purchasePrice": 5e6, "unlistedBills": []float64{2e6}})
		if err != nil {
			t.Fatal(err)
		}
		room, ok := known["cashRoom"].(map[string]any)
		if !ok || room["unpaidThroughMonthEnd"] != float64(3e6) {
			t.Fatal(known)
		}
		var after []byte
		if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&after); err != nil {
			t.Fatal(err)
		}
		var actual finance.Data
		if err := json.Unmarshal(after, &actual); err != nil || len(actual.CashPlans) != 1 || actual.Preferences.Reserve != 1e6 {
			t.Fatal(actual.CashPlans, err)
		}
	})
	t.Run("financing reports respect scope and match monthly chat", func(t *testing.T) {
		owner, token := seed("costs@example.invalid", oauthReadScope+" "+oauthWriteScope)
		now := time.Now().In(spendZone)
		from, today := spendRange(now, "month")
		d := finance.Empty()
		d.Debts = []finance.Debt{
			{ID: "card", Name: "Thẻ đỏ", Kind: "card", Original: 1e6, DueDay: 25, CreatedAt: from},
			{ID: "loan", Name: "Vay xe", Kind: "bank", Original: 2e6, DueDay: 25, CreatedAt: from},
		}
		d.Payments = []finance.Payment{
			{ID: "a", DebtID: "card", Date: today, Principal: 1e6, Interest: 20000, Fee: 5000},
			{ID: "b", DebtID: "loan", Date: today, Principal: 2e6, Interest: 70000, Fee: 15000},
		}
		raw, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner); err != nil {
			t.Fatal(err)
		}
		for kind, want := range map[string]float64{"card_costs": 25000, "loan_costs": 85000} {
			args := map[string]any{"kind": kind, "fromDate": from, "toDate": today}
			if _, err := call(read, "list_financial_records", args); err == nil || !strings.Contains(err.Error(), oauthWriteScope) {
				t.Fatal(err)
			}
			if other, err := call(write, "list_financial_records", args); err != nil || len(other["records"].([]any)) != 0 {
				t.Fatal(err, other)
			}
			result, err := call(token, "list_financial_records", args)
			if err != nil {
				t.Fatal(err)
			}
			rows := result["records"].([]any)
			report := financingReport(d, now, kind, "month").report
			if len(rows) != 1 || rows[0].(map[string]any)["financingCostPaid"] != want || *report.Amount != want {
				t.Fatal(kind, rows, report)
			}
		}
	})
	t.Run("atomic equal price purchases in different branches", func(t *testing.T) {
		owner, tok := seed("equal-batch@example.invalid", oauthReadScope+" "+oauthWriteScope)
		const name = "record_transactions"
		today := time.Now().In(spendZone).Format(time.DateOnly)
		items := []map[string]any{}
		for _, label := range []string{"Công tác > Cafe", "Ăn uống > Cafe"} {
			items = append(items, map[string]any{"type": "expense", "date": today, "category": label, "amount": 50000})
		}
		args := map[string]any{"requestKey": "equal-batch", "items": items}
		if _, err := call(read, name, args); err == nil || !strings.Contains(err.Error(), oauthWriteScope) {
			t.Fatal(err)
		}
		items[0]["need"] = "essential"
		items[0]["note"] = "Họp khách hàng"
		items[1]["need"] = "flexible"
		items[1]["trigger"] = "promotion"
		items[1]["amount"] = -1
		if _, err := call(tok, name, args); err == nil {
			t.Fatal("accepted invalid second row")
		}
		items[1]["amount"] = 50000
		for range 2 {
			out, err := call(tok, name, args)
			if err != nil || out["revision"] != 1.0 || out["saved"] != true {
				t.Fatal(out, err)
			}
			rows := out["record"].([]any)
			if len(rows) != 2 {
				t.Fatal(rows)
			}
			for i, row := range rows {
				if row.(map[string]any)["category"] != items[i]["category"] || i == 0 && row.(map[string]any)["note"] != items[i]["note"] {
					t.Fatal(rows)
				}
			}
		}
		analysis, err := call(tok, "analyze_spending_behavior", nil)
		if err != nil || analysis["essentialSpentRecorded"] != 50000.0 || analysis["flexibleOrUnclassifiedSpent"] != 50000.0 || analysis["impulsiveOrEmotionDrivenSpent"] != 50000.0 {
			t.Fatal(analysis, err)
		}
		items[0]["amount"] = 60000
		if _, err := call(tok, name, args); err == nil {
			t.Fatal("reused key with changed price")
		}
		if check, err := a.checkLedger(ctx, owner); err != nil || !check.Matched || check.Pairs != 2 || check.Revision != 1 {
			t.Fatal(check, err)
		}
	})
	t.Run("personal reminders share app records and require separate consent", func(t *testing.T) {
		const list, create, update, remove = "list_personal_reminders", "create_personal_reminder", "update_personal_reminder", "delete_personal_reminder"
		owner, tok := seed("calendar@example.invalid", oauthReadScope+" "+oauthReminderScope)
		_, otherTok := seed("calendar2@example.invalid", oauthReadScope+" "+oauthReminderScope)
		for _, token := range []string{read, write} {
			if _, e := call(token, list, nil); e == nil || !strings.Contains(e.Error(), oauthReminderScope) {
				t.Fatal("financial token read personal reminders", e)
			}
		}
		run := func(name string, args map[string]any) map[string]any {
			t.Helper()
			out, e := call(tok, name, args)
			if e != nil {
				t.Fatal(e)
			}
			return out
		}
		confirm := func(name string, args map[string]any) map[string]any {
			t.Helper()
			args["confirmed"] = false
			p := run(name, args)
			if p["saved"] != false || p["previewToken"] == nil || name == remove && p["appliesTo"] == nil {
				t.Fatal(p)
			}
			args["confirmed"] = true
			args["previewToken"] = p["previewToken"]
			args["previewExpires"] = p["previewExpires"]
			return args
		}
		key, _ := id()
		in := map[string]any{"title": "Trả thẻ", "dueAt": "2099-01-31T09:00:00+07:00", "timeZone": "Asia/Ho_Chi_Minh", "requestKey": key, "monthly": true, "confirmed": true}
		if _, e := call(tok, create, in); e == nil {
			t.Fatal("no preview")
		}
		confirm(create, in)
		if len(run(list, nil)["reminders"].([]any)) != 0 {
			t.Fatal("preview saved")
		}
		bad := maps.Clone(in)
		bad["title"] = "Khác"
		if _, e := call(tok, create, bad); e == nil {
			t.Fatal("changed after preview")
		}
		first := run(create, in)["reminder"].(map[string]any)
		if first["monthly"] != true || run(create, in)["reminder"].(map[string]any)["id"] != first["id"] {
			t.Fatal("duplicate or recurrence lost")
		}
		id := first["id"].(string)
		rec := httptest.NewRecorder()
		a.listReminders(rec, httptest.NewRequest("GET", "/api/v1/reminders", nil), session{user: user{ID: owner}})
		if strings.Count(rec.Body.String(), id) != 1 {
			t.Fatal(rec.Body.String())
		}
		if _, e := call(otherTok, remove, map[string]any{"id": id, "confirmed": false}); e == nil {
			t.Fatal("cross-account preview")
		}
		del := confirm(remove, map[string]any{"id": id})
		change := confirm(update, map[string]any{"id": id, "title": "Trả thẻ mới", "dueAt": "2099-01-31T10:30:00+07:00", "timeZone": "Asia/Ho_Chi_Minh"})
		after := run(update, change)["reminder"].(map[string]any)
		if after["monthly"] != true || after["revision"] != 2.0 {
			t.Fatal(after)
		}
		if _, e := call(tok, remove, del); e == nil {
			t.Fatal("stale delete")
		}
		if run(remove, confirm(remove, map[string]any{"id": id}))["deleted"] != true {
			t.Fatal("not deleted")
		}
		if _, e := call(tok, create, in); e == nil {
			t.Fatal("recreated deleted reminder")
		}
		if len(run(list, nil)["reminders"].([]any)) != 0 {
			t.Fatal("unexpected reminder")
		}
	})
	args := map[string]any{"borrower": "Test borrower", "amount": 3000000, "requestKey": "same-key"}
	if _, e := call(read, "record_loan_given", args); e == nil {
		t.Fatal("read-only token write allowed")
	}
	var wg sync.WaitGroup
	results := make(chan string, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, e := call(write, "record_loan_given", args)
			if e != nil {
				errs <- e
				return
			}
			record, ok := out["record"].(map[string]any)
			if !ok {
				errs <- &testMCPError{"missing record"}
				return
			}
			results <- record["id"].(string)
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	first := ""
	for v := range results {
		if first != "" && first != v {
			t.Fatal("duplicate record")
		}
		first = v
	}
	if first == "" {
		t.Fatal("no result")
	}
	if _, e := call(write, "record_loan_given", map[string]any{"borrower": "Other", "amount": 1, "requestKey": "same-key"}); e == nil {
		t.Fatal("changed key accepted")
	}
	if _, e := call(write, "record_loan_repayment", map[string]any{"loanId": first, "amount": 1000000, "requestKey": "repay-key"}); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		token string
		want  float64
	}{{write, 2e6}, {read, 0}} {
		out, err := call(tc.token, "query_net_worth", map[string]any{})
		if err != nil || out["receivablePrincipal"] != tc.want || out["netWorthRecorded"] != nil {
			t.Fatal("net worth must use only the caller's book and require total cash", out, err)
		}
	}
	if _, err := call(read, "query_net_worth", map[string]any{"owner": uid}); err == nil {
		t.Fatal("unexpected net worth argument accepted")
	}
	var rev int64
	var raw []byte
	if e := db.QueryRow("SELECT revision,data FROM financial_states WHERE user_id=$1", uid).Scan(&rev, &raw); e != nil {
		t.Fatal(e)
	}
	d, e := finance.Decode(raw)
	if e != nil || rev != 2 || len(d.Receivables) != 1 || len(d.Receivables[0].Receipts) != 1 {
		t.Fatal(rev, e, d)
	}
	var count int
	if e = db.QueryRow("SELECT count(*) FROM financial_journal WHERE user_id=$1", uid).Scan(&count); e != nil || count != 3 {
		t.Fatal(count, e)
	}
	if e = db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", other).Scan(&rev); e != nil || rev != 0 {
		t.Fatal("cross-user write", rev, e)
	}
	if e = db.QueryRow("SELECT count(*) FROM ledger_pairs WHERE user_id=$1", uid).Scan(&count); e != nil || count != 2 {
		t.Fatal(count, e)
	}
	if out, err := call(read, "reconcile_ledger", map[string]any{}); err != nil || out["activePairs"] != float64(0) || out["matched"] != true {
		t.Fatal(out, err)
	}
	if out, err := call(write, "reconcile_ledger", map[string]any{}); err != nil || out["activePairs"] != float64(2) || out["matched"] != true {
		t.Fatal(out, err)
	}
	t.Run("statement references", func(t *testing.T) {
		owner, _ := seed("statement@example.invalid", oauthReadScope)
		testStatementRefs(t, a, owner, other)
	})
	t.Run("ledger lifecycle", func(t *testing.T) {
		owner, _ := seed("ledger@example.invalid", oauthReadScope)
		testLedger(t, a, owner)
	})
	t.Run("undo last transaction via MCP", func(t *testing.T) {
		owner, token := seed("undo@example.invalid", oauthReadScope+" "+oauthWriteScope)
		send := func(name string, args map[string]any) map[string]any {
			t.Helper()
			out, err := call(token, name, args)
			if err != nil {
				t.Fatal(name, err)
			}
			return out
		}
		id := send("record_transaction", map[string]any{"requestKey": "tea-original", "type": "expense", "category": "Trà sữa", "amount": 60000})["record"].(map[string]any)["id"]
		del := map[string]any{"kind": "transaction", "recordId": id, "requestKey": "tea-removed", "reason": "ghi nhầm", "confirmed": true}
		send("void_financial_record", previewChange(t, call, token, "void_financial_record", del))
		undo := map[string]any{"transactionId": id, "deletionKey": "tea-removed", "requestKey": "tea-restore", "confirmed": true}
		reject := func(tok string, params map[string]any) {
			t.Helper()
			if _, err := call(tok, "restore_transaction", params); err == nil {
				t.Fatal("unexpected restore", params)
			}
		}
		reject(read, undo)
		reject(write, undo)
		for k, v := range map[string]any{"confirmed": false, "transactionId": "unrelated", "deletionKey": "wrong-key", "amount": 10000} {
			bad := maps.Clone(undo)
			bad[k] = v
			reject(token, bad)
		}
		for range 2 {
			out := send("restore_transaction", undo)
			card := out["card"].(map[string]any)
			if card["id"] != id || card["status"] != "Đã khôi phục" || card["amount"] != -60000.0 || out["revision"] != 3.0 {
				t.Fatal(out)
			}
		}
		if report, err := a.checkLedger(context.Background(), owner); err != nil || !report.Matched || report.Revision != 3 {
			t.Fatal(report, err)
		}
		del["requestKey"] = "tea-removed-again"
		send("void_financial_record", previewChange(t, call, token, "void_financial_record", del))
		undo["requestKey"] = "tea-new-restore"
		reject(token, undo)
		undo["deletionKey"] = del["requestKey"]
		send("record_transaction", map[string]any{"requestKey": "other-expense", "type": "expense", "category": "Taxi", "amount": 50000})
		reject(token, undo)
	})
	t.Run("receipt cutoff", func(t *testing.T) {
		owner, token := seed("cutoff@example.invalid", oauthReadScope+" "+oauthWriteScope)
		now := time.Now().In(spendZone)
		today, later := now.Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)
		book := finance.Empty()
		book.Debts = []finance.Debt{{ID: "visa", Kind: "card", Name: "Visa", Original: 100000, Balance: 140000, DueDay: 25, CreatedAt: today}}
		book.Transactions = []finance.Transaction{{ID: "future", Type: "expense", Category: "Sách", CardID: "visa", Date: later, Amount: 40000}}
		book.Receivables = []finance.Receivable{{ID: "loan", Borrower: "An", Date: today, Amount: 500000, Receipts: []finance.LoanReceipt{{ID: "later", Amount: 100000, Date: later}}}}
		data, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("UPDATE financial_states SET data=$2 WHERE user_id=$1", owner, data); err != nil {
			t.Fatal(err)
		}
		check := func(tool string, args map[string]any, want string) map[string]any {
			t.Helper()
			out, err := call(token, tool, args)
			if err != nil || !strings.Contains(fmt.Sprint(out), want) {
				t.Fatal(tool, err, out)
			}
			return out
		}
		out := check("record_card_purchase", map[string]any{"requestKey": "purchase-now", "debtId": "visa", "amount": 20000, "category": "Ăn"}, "Dư nợ 120.000 ₫")
		id := out["record"].(map[string]any)["id"]
		check("correct_transaction", map[string]any{"transactionId": id, "amount": 30000, "requestKey": "correct-now", "reason": "sửa", "confirmed": false}, "sau sửa 130.000 ₫")
		check("void_financial_record", map[string]any{"kind": "transaction", "recordId": id, "requestKey": "delete-now", "reason": "xóa", "confirmed": false}, "sau xóa 100.000 ₫")
		check("record_loan_repayment", map[string]any{"loanId": "loan", "amount": 50000, "requestKey": "collect-now"}, "Còn phải thu 450.000 ₫")
	})
	t.Run("credit expense, repayment and refund", func(t *testing.T) {
		_, token := seed("purchase@example.invalid", oauthReadScope+" "+oauthWriteScope)
		send := func(tool string, args map[string]any) map[string]any {
			t.Helper()
			res, err := call(token, tool, args)
			if err != nil {
				t.Fatal(tool, err)
			}
			return res
		}
		debt := send("record_debt", map[string]any{"requestKey": "card-open", "name": "VCB", "kind": "card", "amount": 0, "dueDay": 25})["record"].(map[string]any)["id"]
		charge := map[string]any{"requestKey": "card-charge", "debtId": debt, "amount": 120000, "category": "Sách"}
		purchase := send("record_card_purchase", charge)["record"].(map[string]any)["id"]
		send("record_card_purchase", charge)
		check := func(wantDebt, expense, net float64) {
			t.Helper()
			res := send("get_financial_summary", map[string]any{})
			if res["debtBalance"] != wantDebt || res["monthExpenseRecorded"] != expense || res["monthNetRecorded"] != net || res["monthIncomeRecorded"] != 0.0 {
				t.Fatal(res)
			}
			if got := send("query_spending", map[string]any{"period": "day"})["expense"]; got != expense {
				t.Fatal(got)
			}
		}
		check(120000, 120000, 0)
		send("correct_transaction", previewChange(t, call, token, "correct_transaction", map[string]any{"requestKey": "card-edit", "transactionId": purchase, "amount": 150000, "confirmed": true, "reason": "sai số"}))
		check(150000, 150000, 0)
		refund := send("record_refund", map[string]any{"requestKey": "card-refund", "transactionId": purchase, "amount": 50000})["record"].(map[string]any)["id"]
		check(100000, 100000, 0)
		edit := map[string]any{"requestKey": "edit-refunded", "transactionId": purchase, "category": "Giáo dục", "confirmed": true, "reason": "đổi nhóm"}
		if _, err := call(token, "correct_transaction", edit); err == nil {
			t.Fatal("missing preview accepted")
		}
		edit["confirmed"] = false
		preview := send("correct_transaction", edit)
		for _, word := range []string{"Trước: Sách", "Sau: Giáo dục", "Đã hoàn 50.000 ₫", "Chi ròng sau sửa 100.000 ₫", "Dư nợ thẻ VCB sau sửa 100.000 ₫"} {
			if !strings.Contains(fmt.Sprint(preview["preview"]), word) {
				t.Fatal(word, preview)
			}
		}
		edit["confirmed"], edit["previewToken"], edit["previewRevision"] = true, preview["previewToken"], preview["previewRevision"]
		send("correct_transaction", edit)
		send("correct_transaction", edit)
		for _, raw := range send("list_financial_records", map[string]any{"kind": "transaction"})["records"].([]any) {
			if raw.(map[string]any)["category"] != "Giáo dục" {
				t.Fatal(raw)
			}
		}
		check(100000, 100000, 0)
		send("record_debt_payment", map[string]any{"requestKey": "card-paid", "debtId": debt, "principal": 100000, "interest": 0, "fee": 0, "wallet": "Tiền mặt"})
		check(0, 100000, -100000)
		send("void_financial_record", previewChange(t, call, token, "void_financial_record", map[string]any{"requestKey": "card-void", "kind": "transaction", "recordId": refund, "reason": "nhầm", "confirmed": true}))
		check(50000, 150000, -100000)
		if _, err := call(token, "void_financial_record", map[string]any{"requestKey": "card-void-buy", "kind": "transaction", "recordId": purchase, "reason": "nhầm", "confirmed": false}); err == nil {
			t.Fatal("negative card debt")
		}
		check(50000, 150000, -100000)
		send("update_financial_preferences", map[string]any{"requestKey": "bill-wallet", "defaultWallet": "VCB"})
		args := map[string]any{"requestKey": "card-share", "amount": 600000, "category": "Ăn tối", "equal": true, "debtId": debt, "shares": []any{map[string]any{"name": "Lan"}, map[string]any{"name": "Bình"}}}
		split := send("record_shared_expense", args)
		send("record_shared_expense", args)
		check(650000, 350000, -100000)
		if send("reconcile_ledger", map[string]any{})["matched"] != true {
			t.Fatal("card posting mismatch")
		}
		args["requestKey"] = "double-source"
		args["wallet"] = "VCB"
		if _, err := call(token, "record_shared_expense", args); err == nil {
			t.Fatal("two sources")
		}
		loan := split["record"].(map[string]any)["others"].([]any)[0].(map[string]any)
		send("record_loan_repayment", map[string]any{"requestKey": "card-reimburse", "amount": 50000, "loanId": loan["id"]})
		check(650000, 350000, -50000)
		if got := send("get_financial_summary", map[string]any{}); got["receivableBalance"] != 350000.0 || got["monthLoanDisbursed"] != 0.0 {
			t.Fatal(got)
		}
		send("record_debt_payment", map[string]any{"requestKey": "card-settle", "debtId": debt, "principal": 650000, "interest": 0, "fee": 0})
		check(0, 350000, -700000)
		if send("reconcile_ledger", map[string]any{})["matched"] != true {
			t.Fatal("settlement mismatch")
		}
	})
	t.Run("goal retry does not move money", func(t *testing.T) {
		_, token := seed("savings@example.invalid", oauthReadScope+" "+oauthWriteScope)
		writeGoal := func(args map[string]any) {
			t.Helper()
			args["name"] = "Du lịch"
			if _, err := call(token, "manage_savings_goal", args); err != nil {
				t.Fatal(err)
			}
		}
		writeGoal(map[string]any{"operation": "create", "target": 10e6, "requestKey": "create-goal"})
		for i := 0; i < 2; i++ {
			writeGoal(map[string]any{"operation": "add", "amount": 2e6, "requestKey": "add-goal"})
		}
		if _, err := call(token, "manage_savings_goal", map[string]any{"name": "Du lịch", "operation": "delete", "requestKey": "del-goal"}); err == nil {
			t.Fatal("unconfirmed delete")
		}
		for _, tc := range []struct {
			token string
			want  float64
		}{{token, 2e6}, {read, 0}} {
			out, err := call(tc.token, "query_savings_goals", map[string]any{})
			if err != nil || out["allocatedSavings"] != tc.want {
				t.Fatal(err, out)
			}
		}
		monthly, err := call(token, "query_savings_goals", map[string]any{"view": "monthly"})
		if err != nil || monthly["allocatedSavings"] != 2e6 || !strings.Contains(fmt.Sprint(monthly["card"]), "Mức góp đều") {
			t.Fatal(monthly, err)
		}
		if _, err := call(token, "query_savings_goals", map[string]any{"view": "monthly", "amount": 1}); err == nil {
			t.Fatal("unexpected write parameter")
		}
		del := map[string]any{"operation": "delete", "name": "Du lịch", "requestKey": "del-goal", "confirmed": false}
		preview, err := call(token, "manage_savings_goal", del)
		if err != nil || !strings.Contains(fmt.Sprint(preview["preview"]), "2.000.000 ₫") {
			t.Fatal(preview, err)
		}
		del["confirmed"], del["previewRevision"], del["previewToken"] = true, preview["previewRevision"], preview["previewToken"]
		writeGoal(del)
		if got, err := call(token, "query_savings_goals", map[string]any{}); err != nil || got["allocatedSavings"] != 0.0 {
			t.Fatal(got, err)
		}
		out, err := call(token, "get_financial_summary", map[string]any{})
		if err != nil || out["monthNetRecorded"] != 0.0 || out["monthExpenseRecorded"] != 0.0 {
			t.Fatal(err, out)
		}
	})
	t.Run("wallet preference and retry", func(t *testing.T) {
		_, token := seed("wallet@example.invalid", oauthReadScope+" "+oauthWriteScope)
		send := func(name string, args map[string]any) map[string]any {
			t.Helper()
			res, err := call(token, name, args)
			if err != nil {
				t.Fatal(err)
			}
			return res["record"].(map[string]any)
		}
		send("update_financial_preferences", map[string]any{"requestKey": "wallet-first", "defaultWallet": "VCB"})
		tx := map[string]any{"requestKey": "wallet-cacao", "type": "expense", "amount": 40000, "category": "Cacao"}
		row := send("record_transaction", tx)
		send("update_financial_preferences", map[string]any{"requestKey": "wallet-other", "defaultWallet": "Tiền mặt"})
		retry := send("record_transaction", tx)
		tx["requestKey"] = "wallet-second"
		if row["wallet"] != "VCB" || retry["id"] != row["id"] || retry["wallet"] != "VCB" || send("record_transaction", tx)["wallet"] != "Tiền mặt" {
			t.Fatal(row, retry)
		}
	})
	t.Run("shared bill, duplicate and reimbursement", func(t *testing.T) {
		uid, token := seed("bill@example.invalid", oauthReadScope+" "+oauthWriteScope)
		send := func(name string, args map[string]any) map[string]any {
			t.Helper()
			result, err := call(token, name, args)
			if err != nil {
				t.Fatal(err)
			}
			return result
		}
		const tool = "record_shared_expense"
		args := map[string]any{"requestKey": "bill-first", "category": "Ăn tối", "wallet": "VCB", "amount": 600000, "equal": true, "shares": []any{map[string]any{"name": "An"}, map[string]any{"name": "Bình"}}}
		receipt := send(tool, args)
		if send(tool, args)["revision"] != receipt["revision"] {
			t.Fatal("duplicate bill")
		}
		check := func(net float64, rev int) {
			t.Helper()
			var raw []byte
			var revision int
			if err := db.QueryRow("select data,revision from financial_states where user_id=$1", uid).Scan(&raw, &revision); err != nil {
				t.Fatal(err)
			}
			d, err := finance.Decode(raw)
			if err != nil || revision != rev || len(d.Transactions) != 1 || len(d.Receivables) != 2 {
				t.Fatal(revision, d, err)
			}
			if d.Transactions[0].Wallet != "VCB" || d.Receivables[0].Wallet != "VCB" || d.Receivables[1].Amount != 200000 || finance.CashMovement(d, "2000-01-01", "2099-12-31").Net != net {
				t.Fatal(d)
			}
			summary := send("get_financial_summary", map[string]any{})
			if summary["monthExpenseRecorded"] != 2e5 || summary["monthIncomeRecorded"] != 0.0 || send("query_spending", map[string]any{"period": "day"})["expense"] != 2e5 {
				t.Fatal(summary)
			}
		}
		check(-6e5, 1)
		args["requestKey"] = "bad-bill"
		args["amount"] = 600001
		if _, err := call(token, tool, args); err == nil {
			t.Fatal("uneven split")
		}
		check(-6e5, 1)
		id := receipt["record"].(map[string]any)["others"].([]any)[0].(map[string]any)["id"]
		send("record_loan_repayment", map[string]any{"requestKey": "reimburse", "loanId": id, "wallet": "VCB", "amount": 50000})
		check(-55e4, 2)
		personal := receipt["record"].(map[string]any)["personal"].(map[string]any)["id"]
		del := map[string]any{"kind": "shared_bill", "recordId": personal, "reason": "nhầm", "confirmed": false, "requestKey": "paid-bill"}
		if _, err := call(token, "void_financial_record", del); err == nil {
			t.Fatal("deleted reimbursed shares")
		}
		check(-55e4, 2)
		card := send("record_debt", map[string]any{"requestKey": "bill-credit", "name": "Card", "kind": "card", "amount": 0, "dueDay": 15})["record"].(map[string]any)["id"]
		delete(args, "wallet")
		args["requestKey"], args["amount"], args["debtId"] = "second-bill", 900000, card
		split := send(tool, args)["record"].(map[string]any)
		target := split["personal"].(map[string]any)["id"]
		send("correct_transaction", previewChange(t, call, token, "correct_transaction", map[string]any{"requestKey": "change-own", "transactionId": target, "confirmed": true, "reason": "phần tôi", "amount": 200000, "category": "Taxi"}))
		if got := send("get_financial_summary", map[string]any{}); got["debtBalance"] != 8e5 || got["monthExpenseRecorded"] != 4e5 {
			t.Fatal(got)
		}
		filter := map[string]any{"kind": "transaction", "query": "taxi", "amount": 800000}
		found := send("list_financial_records", filter)
		if found["matchCount"] != float64(1) || found["expenseVND"] != "200000" || found["records"].([]any)[0].(map[string]any)["id"] != target {
			t.Fatal(found)
		}
		if _, err := call(read, "list_financial_records", filter); err == nil {
			t.Fatal("missing extended consent")
		}
		if other, err := call(write, "list_financial_records", filter); err != nil || other["matchCount"] != float64(0) {
			t.Fatal("cross-account match", other, err)
		}
		del["recordId"], del["requestKey"], del["kind"] = target, "void-bill", "transaction"
		if _, err := call(token, "void_financial_record", del); err == nil {
			t.Fatal("partial bill deletion")
		}
		del["kind"], del["confirmed"] = "shared_bill", false
		del = previewChange(t, call, token, "void_financial_record", del)
		send("void_financial_record", del)
		send("void_financial_record", del)
		check(-55e4, 6)
		if got := send("get_financial_summary", map[string]any{}); got["debtBalance"] != 0.0 || got["receivableBalance"] != 35e4 || send("reconcile_ledger", map[string]any{})["matched"] != true {
			t.Fatal(got)
		}
	})
	t.Run("transfer fee and retry", func(t *testing.T) {
		_, token := seed("transfer@example.invalid", oauthReadScope+" "+oauthWriteScope)
		send := func(tool string, args map[string]any) map[string]any {
			res, err := call(token, tool, args)
			if err != nil {
				t.Fatal(err)
			}
			return res
		}
		args := map[string]any{"requestKey": "transfer-one", "from": "Bank", "to": "Tiền mặt", "amount": 2000000, "fee": 3000}
		receipt := send("record_transfer", args)
		card := receipt["card"].(map[string]any)
		if card["type"] != "transfer" || card["amount"] != 2e6 || card["title"] != "Bank → Tiền mặt" {
			t.Fatal(card)
		}
		changes := receipt["accountChanges"].(map[string]any)
		if changes["Bank"] != -2003000.0 || changes["Tiền mặt"] != 2000000.0 {
			t.Fatal(changes)
		}
		id := receipt["record"].(map[string]any)["id"]
		send("record_transfer", args)
		check := func(want float64) {
			res := send("get_financial_summary", map[string]any{})
			if res["monthIncomeRecorded"] != 0.0 || res["monthExpenseRecorded"] != want || res["monthNetRecorded"] != -want {
				t.Fatal(res)
			}
			if got := send("query_spending", map[string]any{"period": "day"})["expense"]; got != want {
				t.Fatal(got)
			}
		}
		check(3000)
		del := map[string]any{"kind": "transfer", "recordId": id, "reason": "nhầm", "confirmed": true, "requestKey": "void-approved"}
		if _, err := call(token, "void_financial_record", del); err == nil {
			t.Fatal("no preview")
		}
		signed := previewChange(t, call, token, "void_financial_record", del)
		check(3000)
		tampered := maps.Clone(signed)
		tampered["reason"] = "changed"
		if _, err := call(token, "void_financial_record", tampered); err == nil {
			t.Fatal("changed fields accepted")
		}
		send("set_budget", map[string]any{"category": "Taxi", "amount": 500000, "requestKey": "update-between"})
		if _, err := call(token, "void_financial_record", signed); err == nil {
			t.Fatal("stale preview accepted")
		}
		check(3000)
		send("void_financial_record", previewChange(t, call, token, "void_financial_record", del))
		check(0)
	})
	t.Run("reserve warning survives retry and clears on cancellation", func(t *testing.T) {
		_, token := seed("reserve-plan@example.invalid", oauthReadScope+" "+oauthWriteScope)
		send := func(name string, args map[string]any) map[string]any {
			t.Helper()
			got, err := call(token, name, args)
			if err != nil {
				t.Fatal(name, err)
			}
			return got
		}
		today := time.Now().In(spendZone).Format(time.DateOnly)
		send("set_cash_opening", map[string]any{"requestKey": "opening-reserve", "date": today, "amount": 5e6})
		send("update_financial_preferences", map[string]any{"requestKey": "set-reserve", "reserve": 3e6})
		args := map[string]any{"requestKey": "rent-plan", "title": "Tiền thuê", "direction": "out", "amount": 4e6, "dueDate": today}
		created := send("create_cash_plan", args)
		if !strings.Contains(created["debtReceipt"].(string), "cần bù tối đa 2.000.000") || send("create_cash_plan", args)["debtReceipt"] != created["debtReceipt"] {
			t.Fatal(created)
		}
		id := created["record"].(map[string]any)["id"]
		cancelled := send("cancel_cash_plan", map[string]any{"requestKey": "cancel-rent", "planId": id, "confirmed": true})
		if !strings.Contains(cancelled["debtReceipt"].(string), "không còn ngày dự kiến hụt quỹ") {
			t.Fatal(cancelled)
		}
	})
	t.Run("recurring plan replay and cancellation scope", func(t *testing.T) {
		owner, token := seed("recurring@example.invalid", oauthReadScope+" "+oauthWriteScope)
		args := map[string]any{"requestKey": "schedule-jan", "title": "Nhà", "amount": 3e6, "direction": "out", "frequency": "monthly", "occurrences": 3, "dueDate": "2096-01-31"}
		var planID string
		for range 2 {
			got, err := call(token, "create_cash_plan", args)
			if err != nil || got["revision"] != float64(1) {
				t.Fatal(got, err)
			}
			rows := got["record"].([]any)
			if len(rows) != 3 || rows[1].(map[string]any)["dueDate"] != "2096-02-29" {
				t.Fatal(rows)
			}
			planID = rows[1].(map[string]any)["id"].(string)
		}
		stop := map[string]any{"requestKey": "stop-feb", "planId": planID, "confirmed": true, "following": true}
		if _, err := call(write, "cancel_cash_plan", stop); err == nil {
			t.Fatal("cross-owner cancellation")
		}
		got, err := call(token, "cancel_cash_plan", stop)
		if err != nil || len(got["record"].([]any)) != 2 {
			t.Fatal(got, err)
		}
		if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Pairs != 0 || report.Revision != 2 {
			t.Fatal(report, err)
		}
	})
	t.Run("unusual purchases use separate days and full paths", func(t *testing.T) {
		_, token := seed("unusual@example.invalid", oauthReadScope+" "+oauthWriteScope)
		now := time.Now().In(spendZone)
		post := func(key, category string, days, amount int, want bool) {
			t.Helper()
			out, err := call(token, "record_transaction", map[string]any{"requestKey": "unusual-" + key, "date": now.AddDate(0, 0, -days).Format(time.DateOnly), "type": "expense", "category": category, "amount": amount})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(out["spendingAlerts"])
			if want && !strings.Contains(string(raw), "trung vị") || !want && string(raw) != "null" {
				t.Fatal(key, string(raw))
			}
		}
		for i := 1; i <= 4; i++ {
			post(fmt.Sprint(i), "Cafe", i, 30000+i, false)
		}
		post("extra", "Cafe", 1, 31000, false)
		post("early", "Cà phê", 0, 140000, false)
		post("fifth", "Cafe", 5, 32000, false)
		post("branch", "Công tác > Cafe", 0, 160000, false)
		post("normal", "Cafe", 0, 50000, false)
		post("high", "Cà phê", 0, 150000, true)
	})
	t.Run("weekly budget through chat, alerts and older clients", func(t *testing.T) {
		owner, token := seed("weekly-budget@example.invalid", oauthReadScope+" "+oauthWriteScope)
		out, err := call(token, "set_budget", map[string]any{"requestKey": "weekly-budget", "category": "Ăn uống", "amount": 1400000, "period": "week"})
		if err != nil || !strings.Contains(fmt.Sprint(out["debtReceipt"]), "ngân sách tuần") {
			t.Fatal(out, err)
		}
		for _, tc := range []struct {
			key    string
			amount int
			notice string
		}{{"week-start", 900000, ""}, {"week-near", 300000, "Ngân sách tuần còn"}, {"week-over", 300000, "Vượt ngân sách tuần"}} {
			out, err := call(token, "record_transaction", map[string]any{"requestKey": tc.key, "category": "Đi chợ", "type": "expense", "amount": tc.amount})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(out["spendingAlerts"])
			if tc.notice == "" && string(raw) != "null" || !strings.Contains(string(raw), tc.notice) {
				t.Fatal(tc.key, string(raw))
			}
		}
		chat := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid", aiClient: http.DefaultClient}
		body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": true, "consent": true, "owner": owner, "messages": []aiMessage{{"user", "Ngân sách ăn uống tuần này còn bao nhiêu?"}}})
		w := httptest.NewRecorder()
		chat.aiReminderProposal(w, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: user{ID: owner}})
		if w.Code != 200 || !strings.Contains(w.Body.String(), "đã chi 1.500.000 ₫, vượt 100.000 ₫") {
			t.Fatal(w.Code, w.Body.String())
		}
		got, err := call(token, "query_spending", map[string]any{"period": "week", "view": "budgets"})
		if err != nil || !strings.Contains(fmt.Sprint(got["summary"]), "vượt 100.000") {
			t.Fatal(got, err)
		}
		// Older installed apps send the whole book back without the new collection.
		save := func(change func(map[string]any)) finance.Data {
			t.Helper()
			var raw []byte
			var revision int64
			if err := db.QueryRow("SELECT data,revision FROM financial_states WHERE user_id=$1", owner).Scan(&raw, &revision); err != nil {
				t.Fatal(err)
			}
			var book map[string]any
			json.Unmarshal(raw, &book)
			change(book)
			body, _ := json.Marshal(map[string]any{"data": book, "revision": revision})
			w := httptest.NewRecorder()
			chat.putState(w, httptest.NewRequest("PUT", "/api/v1/state", strings.NewReader(string(body))), session{user: user{ID: owner}})
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&raw)
			var d finance.Data
			json.Unmarshal(raw, &d)
			return d
		}
		if d := save(func(b map[string]any) { delete(b, "periodBudgets") }); len(d.PeriodBudgets) != 1 || len(d.Budgets) != 0 {
			t.Fatal("older client removed the weekly cap", d.PeriodBudgets, d.Budgets)
		}
		if d := save(func(b map[string]any) { b["periodBudgets"] = []any{} }); len(d.PeriodBudgets) != 0 {
			t.Fatal("cap not removed", d.PeriodBudgets)
		}
	})
	t.Run("monthly budget crossing on compact writes", func(t *testing.T) {
		owner, token := seed("budget-alert@example.invalid", oauthReadScope+" "+oauthWriteScope)
		if _, err := call(token, "set_budget", map[string]any{"requestKey": "monthly-budget", "category": "Ăn uống", "amount": 100000}); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			key    string
			amount int
			notice string
		}{
			{"below-budget", 79000, ""}, {"near-budget", 1000, "còn"}, {"still-near", 5000, ""},
			{"budget-used", 15000, "Đã dùng hết"}, {"over-budget", 1000, "Vượt"}, {"still-over", 2000, ""},
		} {
			out, err := call(token, "record_transaction", map[string]any{"requestKey": tc.key, "category": "Cà phê", "type": "expense", "amount": tc.amount})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(out["spendingAlerts"])
			if tc.notice == "" && string(raw) != "null" || tc.notice != "" && !strings.Contains(string(raw), tc.notice) {
				t.Fatal(tc.key, string(raw))
			}
		}
		if _, err := call(token, "set_budget", map[string]any{"requestKey": "travel-budget", "category": "Đi lại", "amount": 100000}); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.ExecContext(ctx, "INSERT INTO spend_rules(user_id,period,group_key,limit_vnd) VALUES($1,'month',$2,100000)", owner, budgetKey("Đi lại")); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			key        string
			cost, want int
			label      string
		}{
			{"near-travel", 80000, 20000, "còn"}, {"full-travel", 20000, 100000, "Đã dùng hết"}, {"over-travel", 10000, 10000, "vượt"},
		} {
			out, err := call(token, "record_transaction", map[string]any{"requestKey": tc.key, "category": "Đi lại", "type": "expense", "amount": tc.cost})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(out["spendingAlerts"])
			var alerts []cardRow
			if json.Unmarshal(raw, &alerts) != nil || len(alerts) != 1 || !strings.Contains(alerts[0].Label, tc.label) || alerts[0].Amount != float64(tc.want) {
				t.Fatal(tc.key, string(raw))
			}
		}
	})
	t.Run("compact child alerts respect sibling spending", func(t *testing.T) {
		_, token := seed("shared-alert@example.invalid", oauthReadScope+" "+oauthWriteScope)
		for i, category := range []string{"Ăn uống > Ăn sáng", "Ăn uống > Ăn tối", "Ăn uống"} {
			if _, err := call(token, "set_budget", map[string]any{"requestKey": fmt.Sprintf("cap-shared-%d", i), "category": category, "amount": 100000}); err != nil {
				t.Fatal(err)
			}
		}
		post := func(key, category string, amount int) []cardRow {
			t.Helper()
			out, err := call(token, "record_transaction", map[string]any{"requestKey": key, "type": "expense", "category": category, "amount": amount})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(out["spendingAlerts"])
			var alerts []cardRow
			if json.Unmarshal(raw, &alerts) != nil {
				t.Fatal(string(raw))
			}
			return alerts
		}
		post("spent-lunch", "Ăn uống > Ăn trưa", 15000)
		now := time.Now().In(spendZone)
		days := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, spendZone).Day() - now.Day() + 1
		alerts := post("spent-breakfast", "Ăn uống > Ăn sáng", 80000)
		if len(alerts) != 1 || alerts[0].Amount != 5000 || !strings.Contains(alerts[0].Label, "Ăn uống ·") || !strings.Contains(alerts[0].Detail, "Chung với Ăn uống > Ăn sáng") || !strings.Contains(alerts[0].Detail, vnd(float64(5000/days))+"/ngày") {
			t.Fatal(alerts)
		}
		alerts = post("spent-dinner", "Ăn uống > Ăn tối", 80000)
		if len(alerts) != 2 || alerts[0].Amount != 0 || !strings.Contains(alerts[0].Label, "hạn mức chung") || alerts[1].Amount != 75000 || !strings.Contains(alerts[1].Label, "Vượt") {
			t.Fatal(alerts)
		}
		for i, category := range []string{"Đi lại", "Đi lại > Xăng xe"} {
			if _, err := call(token, "set_budget", map[string]any{"requestKey": fmt.Sprintf("cap-distinct-%d", i), "category": category, "amount": 110000 - i*10000}); err != nil {
				t.Fatal(err)
			}
		}
		alerts = post("spent-gas", "Đi lại > Xăng xe", 90000)
		if len(alerts) != 2 || alerts[0].Amount != 20000 || alerts[1].Amount != 10000 {
			t.Fatal(alerts)
		}
	})
	t.Run("spend queries and limits", func(t *testing.T) {
		owner, token := seed("spending@example.invalid", oauthReadScope+" "+oauthWriteScope)
		testSpendDatabase(t, a, owner, token, read, call)
		c := map[string]any{"kind": "expense", "operation": "rename", "fromCategory": "Đi chợ", "toCategory": "Chợ sáng", "requestKey": "market-rename", "confirmed": false}
		p, e := call(token, "manage_category", c)
		if e != nil || p["saved"] != false {
			t.Fatal(p, e)
		}
		c["confirmed"], c["previewRevision"], c["previewToken"] = true, p["previewRevision"], p["previewToken"]
		c["toCategory"] = "Khác"
		if _, e := call(token, "manage_category", c); e == nil {
			t.Fatal("changed target accepted")
		}
		c["toCategory"] = "Chợ sáng"
		for range 2 {
			out, e := call(token, "manage_category", c)
			if e != nil || out["revision"] != p["previewRevision"].(float64)+1 {
				t.Fatal(out, e)
			}
		}
		for name, want := range map[string]float64{"Chợ sáng": 90000, "Đi chợ": 0} {
			got, e := call(token, "query_spending", map[string]any{"period": "month", "category": name})
			if e != nil || got["expense"] != want {
				t.Fatal(got, e)
			}
		}
		var logs int
		if e := db.QueryRow("SELECT count(*) FROM financial_journal WHERE user_id=$1 AND event_type='category_change'", owner).Scan(&logs); e != nil || logs != 1 {
			t.Fatal(logs, e)
		}
	})
	t.Run("create_category nested", func(t *testing.T) {
		_, token := seed("child-test@example.invalid", oauthReadScope+" "+oauthWriteScope)
		c := map[string]any{"kind": "expense", "name": "Đi lại > Taxi/thuê xe > Đi công tác", "requestKey": "create-trip", "confirmed": false}
		preview, err := call(token, "create_category", c)
		if err != nil || preview["saved"] != false {
			t.Fatal(err, preview)
		}
		c["confirmed"], c["previewRevision"], c["previewToken"] = true, preview["previewRevision"], preview["previewToken"]
		for range 2 {
			if _, err = call(token, "create_category", c); err != nil {
				t.Fatal(err)
			}
		}
		edit := map[string]any{"kind": "expense", "name": "Đi lại > Taxi/thuê xe", "newName": "Đi lại > Xe dịch vụ", "includeChildren": true, "requestKey": "rename-trip", "confirmed": false}
		pr, e := call(token, "edit_category", edit)
		if e != nil {
			t.Fatal(e)
		}
		edit["confirmed"], edit["previewRevision"], edit["previewToken"] = true, pr["previewRevision"], pr["previewToken"]
		if _, e = call(token, "edit_category", edit); e != nil {
			t.Fatal(e)
		}
		out, err := call(token, "list_financial_records", map[string]any{"kind": "category"})
		if err != nil || len(out["personal"].([]any)) != 1 || out["personal"].([]any)[0].(map[string]any)["name"] != "Đi lại > Xe dịch vụ > Đi công tác" {
			t.Fatal(err, out)
		}
	})
	t.Run("create empty category", func(t *testing.T) {
		owner, token := seed("empty-category@example.invalid", oauthReadScope+" "+oauthWriteScope)
		c := map[string]any{"kind": "expense", "operation": "create", "fromCategory": "Gia đình > Học đàn", "requestKey": "music-class", "confirmed": false}
		preview, err := call(token, "manage_category", c)
		if err != nil || preview["saved"] != false || preview["previewToken"] == nil {
			t.Fatal(preview, err)
		}
		check := func(n int) {
			out, e := call(token, "list_financial_records", map[string]any{"kind": "category"})
			if e != nil || len(out["records"].([]any)) != n {
				t.Fatal(out, e)
			}
		}
		check(0)
		c["confirmed"], c["previewRevision"], c["previewToken"] = true, preview["previewRevision"], preview["previewToken"]
		for range 2 {
			if _, err := call(token, "manage_category", c); err != nil {
				t.Fatal(err)
			}
		}
		check(1)
		if report, e := a.checkLedger(ctx, owner); e != nil || !report.Matched || report.Pairs != 0 || report.Revision != 1 {
			t.Fatal(report, e)
		}
	})
	t.Run("chat receipt lifecycle", func(t *testing.T) {
		owner, _ := seed("turn@example.invalid", oauthReadScope+" "+oauthWriteScope)
		testReceiptLifecycle(t, a, owner, other)
	})
	t.Run("persistent web session", func(t *testing.T) { testWebSessionDatabase(t, a) })
}

type testMCPError struct{ message string }

func (e *testMCPError) Error() string { return e.message }

func previewChange(t *testing.T, call func(string, string, map[string]any) (map[string]any, error), token, tool string, args map[string]any) map[string]any {
	t.Helper()
	fields := maps.Clone(args)
	fields["confirmed"] = false
	out, err := call(token, tool, fields)
	if err != nil || out["saved"] != false || out["previewToken"] == nil || !strings.Contains(fmt.Sprint(out["preview"]), "₫") {
		t.Fatal(out, err)
	}
	fields["confirmed"], fields["previewRevision"], fields["previewToken"] = true, out["previewRevision"], out["previewToken"]
	return fields
}
