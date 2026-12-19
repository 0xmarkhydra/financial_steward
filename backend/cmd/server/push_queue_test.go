package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestStartedPushIsNotRepeatedAfterSessionDeletion(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','deletion@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ('old','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day'),('new','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','old')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now(),'Asia/Ho_Chi_Minh')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	sends := 0
	client := &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		sends++
		return &http.Response{StatusCode: 200, ProtoMajor: 2, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if err := processPushOnce(ctx, db, client, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM sessions WHERE token_hash='old'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','new')`); err != nil {
		t.Fatal(err)
	}
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	if err := processPushOnce(ctx, db, client, "test"); err != nil {
		t.Fatal(err)
	}
	if sends != 1 {
		t.Fatalf("sent %d times after session deletion, want 1", sends)
	}
	var hash string
	if err := db.QueryRow(`SELECT token_hash FROM push_receipts`).Scan(&hash); err != nil || hash == "aa" || len(hash) != 64 {
		t.Fatalf("receipt hash=%q err=%v", hash, err)
	}
	if _, err := db.Exec(`DELETE FROM users WHERE id='aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'`); err != nil {
		t.Fatal(err)
	}
	var receipts int
	if err := db.QueryRow(`SELECT count(*) FROM push_receipts`).Scan(&receipts); err != nil || receipts != 0 {
		t.Fatalf("receipts after account deletion=%d err=%v", receipts, err)
	}
}

func TestPushOutcomeSurvivesSessionDeletionAfterAttemptStarted(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','inflight@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ('old','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','old')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now(),'Asia/Ho_Chi_Minh')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	claim, err := claimDuePush(ctx, db, "")
	if err != nil || claim == nil {
		t.Fatalf("claim: %v", err)
	}
	if started, err := beginPushAttempt(ctx, db, *claim); err != nil || !started {
		t.Fatalf("begin: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM sessions WHERE token_hash='old'`); err != nil {
		t.Fatal(err)
	}
	if recorded, err := finishPushAttempt(ctx, db, *claim, 200, nil); err != nil || !recorded {
		t.Fatalf("finish: %v", err)
	}
	var outcome string
	if err := db.QueryRow(`SELECT outcome FROM push_receipts`).Scan(&outcome); err != nil || outcome != "accepted" {
		t.Fatalf("receipt outcome=%q err=%v", outcome, err)
	}
}

func TestPushSendDoesNotOverlapCompletedLogout(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','locking@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ('session','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','session')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now(),'Asia/Ho_Chi_Minh')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	var deleted bool
	client := &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL lock_timeout = '100ms'`); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(`DELETE FROM sessions WHERE token_hash='session'`)
		deleted = err == nil
		if err != nil && !strings.Contains(err.Error(), "lock timeout") {
			t.Errorf("unexpected delete error: %v", err)
		}
		return &http.Response{StatusCode: 200, ProtoMajor: 2, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if err := processPushOnce(ctx, db, client, "test"); err != nil {
		t.Fatal(err)
	}
	if deleted {
		t.Fatal("logout completed while the push was in flight")
	}
	if _, err := db.Exec(`DELETE FROM sessions WHERE token_hash='session'`); err != nil {
		t.Fatal(err)
	}
}

func TestEnqueueRebindsUnstartedPushToCurrentSession(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','rebind@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ('old','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day'),('new','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','old')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now(),'Asia/Ho_Chi_Minh')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	old, err := claimDuePush(ctx, db, "")
	if err != nil || old == nil {
		t.Fatalf("old claim: %v", err)
	}
	if _, err := db.Exec(`UPDATE push_devices SET session_hash='new' WHERE token='aa'`); err != nil {
		t.Fatal(err)
	}
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	if ok, err := beginPushAttempt(ctx, db, *old); err != nil || ok {
		t.Fatalf("old claim started: %v", err)
	}
	current, err := claimDuePush(ctx, db, "")
	if err != nil || current == nil || current.sessionHash != "new" {
		t.Fatalf("new session claim=%+v err=%v", current, err)
	}
	if ok, err := beginPushAttempt(ctx, db, *current); err != nil || !ok {
		t.Fatalf("new claim not started: %v", err)
	}
	if _, err := db.Exec(`UPDATE push_devices SET session_hash='old' WHERE token='aa'`); err != nil {
		t.Fatal(err)
	}
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	if again, err := claimDuePush(ctx, db, ""); err != nil || again != nil {
		t.Fatalf("started push claimed again: %+v err=%v", again, err)
	}
}

func TestProcessPushOnceSendsAndRecordsOutcome(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','worker@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES('session','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aabb','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','session')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private',now()-interval '1 minute','Asia/Ho_Chi_Minh')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := enqueueDuePushes(context.Background(), db, ""); err != nil {
		t.Fatal(err)
	}
	sends := 0
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		sends++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "private") || r.URL.Host != "api.sandbox.push.apple.com" {
			t.Error("unexpected push contents or destination")
		}
		return &http.Response{StatusCode: 200, ProtoMajor: 2, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	for i := 0; i < 2; i++ {
		if err := processPushOnce(context.Background(), db, client, "test-provider-token"); err != nil {
			t.Fatal(err)
		}
	}
	var outcome string
	if err := db.QueryRow(`SELECT outcome FROM push_queue`).Scan(&outcome); err != nil || outcome != "accepted" || sends != 1 {
		t.Fatalf("outcome=%q sends=%d err=%v", outcome, sends, err)
	}
	if _, err := db.Exec(`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('cccccccc-cccc-4ccc-8ccc-cccccccccccc','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private',now()-interval '1 minute','Asia/Ho_Chi_Minh')`); err != nil {
		t.Fatal(err)
	}
	if err := enqueueDuePushes(context.Background(), db, ""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	failedClient := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) { cancel(); return nil, errors.New("connection lost") })}
	if err := processPushOnce(ctx, db, failedClient, "test-provider-token"); err == nil {
		t.Fatal("missing transport error")
	}
	if err := db.QueryRow(`SELECT outcome FROM push_queue WHERE reminder_id='cccccccc-cccc-4ccc-8ccc-cccccccccccc'`).Scan(&outcome); err != nil || outcome != "unknown" {
		t.Fatalf("cancelled request outcome=%q err=%v", outcome, err)
	}
	if err := processPushOnce(context.Background(), db, client, "test-provider-token"); err != nil || sends != 1 {
		t.Fatalf("unknown result retried: sends=%d err=%v", sends, err)
	}
}

func TestAPNSGoneRetiresOnlyMatchingRegistration(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','expired@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) SELECT v,'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day'
		 FROM (VALUES ('aasandbox'),('aaproduction'),('bbsandbox')) sessions(v)`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash)
		 SELECT '-infinity',token,env,'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',token||env FROM
		 (VALUES ('aa','sandbox'),('aa','production'),('bb','sandbox')) devices(token,env)`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now(),'Asia/Ho_Chi_Minh')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := enqueueDuePushes(ctx, db, ""); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		status := 403
		if r.URL.Host == "api.sandbox.push.apple.com" && strings.HasSuffix(r.URL.Path, "/aa") {
			// A refresh cannot replace the registration between send and removal.
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err = tx.Exec(`SET LOCAL lock_timeout = '100ms'`); err != nil {
				t.Fatal(err)
			}
			if _, err = tx.Exec(`UPDATE push_devices SET session_hash='aasandbox' WHERE token='aa' AND environment='sandbox'`); err == nil || !strings.Contains(err.Error(), "lock timeout") {
				t.Fatalf("registration was not serialized: %v", err)
			}
			status = 410
		}
		return &http.Response{StatusCode: status, ProtoMajor: 2, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	for i := 0; i < 3; i++ {
		if err := processPushOnce(ctx, db, client, "test"); err != nil {
			t.Fatal(err)
		}
	}
	var active, expired, receipts int
	err = db.QueryRow(`SELECT count(*),count(*) FILTER(WHERE token='aa' AND environment='sandbox'),
		(SELECT count(*) FROM push_receipts WHERE outcome='rejected' AND response_status=410)
		FROM push_devices`).Scan(&active, &expired, &receipts)
	if err != nil || active != 2 || expired != 0 || receipts != 1 {
		t.Fatal(active, expired, receipts, err)
	}
}

func TestEnqueueDuePushesConcurrentAndActiveSessions(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	statements := []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','queue@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ('active1','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day'),('active2','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day'),('expired','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()-interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES ('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','active1'),('-infinity', 'bb','production','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','active2'),('-infinity', 'cc','production','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','expired')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES ('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now()-interval '1 minute','Asia/Ho_Chi_Minh'),('cccccccc-cccc-4ccc-8ccc-cccccccccccc','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','future',now()+interval '1 hour','Asia/Ho_Chi_Minh')`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := enqueueDuePushes(context.Background(), db, ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	var total, active int
	if err := db.QueryRow(`SELECT count(*), count(*) FILTER (WHERE token IN ('aa','bb') AND reminder_id='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb') FROM push_queue`).Scan(&total, &active); err != nil {
		t.Fatal(err)
	}
	if total != 2 || active != 2 {
		t.Fatalf("total=%d active=%d", total, active)
	}
	if _, err := db.Exec(`UPDATE sessions SET expires_at=now()-interval '1 second' WHERE token_hash='active2'`); err != nil {
		t.Fatal(err)
	}
	claims := make(chan *pushClaim, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			claim, err := claimDuePush(context.Background(), db, "")
			if err != nil {
				t.Error(err)
			}
			claims <- claim
		}()
	}
	wg.Wait()
	close(claims)
	claimed := 0
	var original *pushClaim
	for claim := range claims {
		if claim != nil {
			claimed++
			original = claim
			if claim.token != "aa" {
				t.Error("claimed expired session")
			}
		}
	}
	if claimed != 1 {
		t.Fatalf("claimed=%d, want 1", claimed)
	}
	if _, err := db.Exec(`UPDATE push_queue SET claimed_at=now()-interval '1 minute' WHERE token='aa'`); err != nil {
		t.Fatal(err)
	}
	recovered, err := claimDuePush(context.Background(), db, "")
	if err != nil || recovered == nil {
		t.Fatalf("cannot recover unstarted claim: %v", err)
	}
	if ok, err := beginPushAttempt(context.Background(), db, *original); err != nil || ok {
		t.Fatal("old claim started after recovery")
	}
	if ok, err := beginPushAttempt(context.Background(), db, *recovered); err != nil || !ok {
		t.Fatalf("new claim could not start: %v", err)
	}
	if ok, err := finishPushAttempt(context.Background(), db, *original, 200, nil); err != nil || ok {
		t.Fatal("old claim recorded outcome")
	}
	if ok, err := finishPushAttempt(context.Background(), db, *recovered, 0, errors.New("timeout")); err != nil || !ok {
		t.Fatalf("could not record unknown outcome: %v", err)
	}
	if ok, err := finishPushAttempt(context.Background(), db, *recovered, 200, nil); err != nil || ok {
		t.Fatal("outcome was overwritten")
	}
	var outcome string
	if err := db.QueryRow(`SELECT outcome FROM push_queue WHERE token='aa'`).Scan(&outcome); err != nil || outcome != "unknown" {
		t.Fatalf("outcome=%q err=%v", outcome, err)
	}
	for _, tc := range []struct {
		id, want string
		status   int
	}{
		{"11111111-1111-4111-8111-111111111111", "accepted", 200},
		{"22222222-2222-4222-8222-222222222222", "rejected", 410},
		{"33333333-3333-4333-8333-333333333333", "unknown", 503},
	} {
		if _, err := db.Exec(`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES($1,'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','test',now(),'Asia/Ho_Chi_Minh')`, tc.id); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO push_queue(reminder_id,revision,token,environment,session_hash,claimed_at,claim_generation,started_at) VALUES($1,1,'aa','sandbox','active1',now(),1,now())`, tc.id); err != nil {
			t.Fatal(err)
		}
		item := pushClaim{reminderID: tc.id, revision: 1, token: "aa", environment: "sandbox", sessionHash: "active1", generation: 1}
		if ok, err := finishPushAttempt(context.Background(), db, item, tc.status, nil); err != nil || !ok {
			t.Fatalf("finish %d: %v", tc.status, err)
		}
		if err := db.QueryRow(`SELECT outcome FROM push_queue WHERE reminder_id=$1`, tc.id).Scan(&outcome); err != nil || outcome != tc.want {
			t.Fatalf("status=%d outcome=%q err=%v", tc.status, outcome, err)
		}
	}
	if _, err := db.Exec(`UPDATE push_queue SET claimed_at=now()-interval '1 minute' WHERE token='aa'`); err != nil {
		t.Fatal(err)
	}
	if again, err := claimDuePush(context.Background(), db, ""); err != nil || again != nil {
		t.Fatalf("started attempt reclaimed: %v", err)
	}
	if _, err := db.Exec(`UPDATE sessions SET expires_at=now()+interval '1 day' WHERE token_hash='active2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE reminders SET revision=revision+1 WHERE id='bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb'`); err != nil {
		t.Fatal(err)
	}
	claim, err := claimDuePush(context.Background(), db, "")
	if err != nil || claim != nil {
		t.Fatalf("stale revision claimed: %v", err)
	}
}

func TestMonthlyPushOccurrences(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, tc := range []struct {
		at   string
		want int
	}{
		{"2024-01-31 23:57+07", -1},
		{"2024-02-01 00:01+07", 0},
		{"2024-02-28 23:58+07", -1},
		{"2024-03-01 00:02+07", 1},
		{"2024-03-01 00:04+07", -1},
		{"2024-03-30 23:58+07", -1},
		{"2024-03-31 23:58+07", 2},
		{"2025-01-01 00:02+07", 11},
		{"2025-02-28 23:58+07", 13},
	} {
		var n int
		err := db.QueryRow(`SELECT coalesce((SELECT due_push_occurrences('2024-01-31 23:58+07',true,$1)),-1)`, tc.at).Scan(&n)
		if err != nil || n != tc.want {
			t.Fatal(tc.at, n, err)
		}
	}
	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','monthly@example.invalid','x')`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES('session','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day')`,
		`INSERT INTO push_devices(remote_since,token,environment,user_id,session_hash) VALUES('-infinity', 'aa','sandbox','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','session')`,
		`INSERT INTO reminders(id,user_id,title,due_at,time_zone,monthly)
		 VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','monthly',
		 ((now()-interval '1 minute') AT TIME ZONE 'Asia/Ho_Chi_Minh' - interval '4 years') AT TIME ZONE 'Asia/Ho_Chi_Minh','Asia/Ho_Chi_Minh',true)`,
		`INSERT INTO push_queue(reminder_id,revision,token,environment,session_hash,started_at,outcome)
		 SELECT id,revision,'aa','sandbox','session',now(),'accepted' FROM reminders`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	sends := 0
	client := &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		sends++
		return &http.Response{StatusCode: 200, ProtoMajor: 2, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	for i := 0; i < 2; i++ {
		if err := enqueueDuePushes(ctx, db, ""); err != nil {
			t.Fatal(err)
		}
		if err := processPushOnce(ctx, db, client, "test"); err != nil {
			t.Fatal(err)
		}
		if err := migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	var receipts int
	if err := db.QueryRow(`SELECT count(*) FROM push_receipts WHERE occurrence IN (0,48) AND outcome='accepted'`).Scan(&receipts); err != nil || receipts != 2 || sends != 1 {
		t.Fatal(receipts, sends, err)
	}
}

func processPushOnce(ctx context.Context, db *sql.DB, client *http.Client, providerToken string) error {
	claim, err := claimDuePush(ctx, db, "")
	if err != nil || claim == nil {
		return err
	}
	return sendClaim(ctx, db, client, providerToken, claim)
}
