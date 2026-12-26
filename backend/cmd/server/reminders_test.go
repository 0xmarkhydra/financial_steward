package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The subprocess starts the real HTTP router against a disposable PostgreSQL.
func TestReminderServerProcess(t *testing.T) {
	if os.Getenv("REMINDER_SERVER_TEST_HELPER") != "1" {
		return
	}
	if err := run("127.0.0.1"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func reminderTestServer(t *testing.T) (string, string) {
	t.Helper()
	return isolatedServer(t)
}

func isolatedServer(t *testing.T, config ...string) (string, string) {
	t.Helper()
	if os.Getenv("REMINDER_TEST_LOCAL_POSTGRES") != "1" {
		t.Skip("set REMINDER_TEST_LOCAL_POSTGRES=1 to run isolated PostgreSQL test")
	}
	postgres, err := exec.LookPath("postgres")
	if err != nil {
		t.Fatal(err)
	}
	postgres, err = filepath.EvalSymlinks(postgres)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("/tmp", "fs-reminder-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	data := filepath.Join(dir, "db")
	run := func(binary string, args ...string) {
		t.Helper()
		if output, err := exec.Command(binary, args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", binary, err, output)
		}
	}
	run(filepath.Join(filepath.Dir(postgres), "initdb"), "-D", data, "-A", "trust", "-U", "test", "--no-locale", "-E", "UTF8")
	ctl := filepath.Join(filepath.Dir(postgres), "pg_ctl")
	run(ctl, "-D", data, "-l", filepath.Join(dir, "postgres.log"), "-o", "-h '' -k "+dir, "-w", "start")
	t.Cleanup(func() { _ = exec.Command(ctl, "-D", data, "-m", "fast", "-w", "stop").Run() })
	dbURL := url.URL{Scheme: "postgres", User: url.User("test"), Host: "localhost", Path: "/postgres"}
	query := dbURL.Query()
	query.Set("host", dir)
	query.Set("sslmode", "disable")
	dbURL.RawQuery = query.Encode()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestReminderServerProcess$")
	cmd.Env = []string{"REMINDER_SERVER_TEST_HELPER=1", "DATABASE_URL=" + dbURL.String(), fmt.Sprintf("PORT=%d", port), "APP_ENV=development", "TZ=UTC"}
	var logs bytes.Buffer
	cmd.Env = append(cmd.Env, "FEEDBACK_READ_KEY=isolated-test-only-feedback-read-key")
	cmd.Env = append(cmd.Env, config...)
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		res, err := client.Get(base + "/healthz")
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return base, dbURL.String()
			}
		}
	}
	t.Fatal("test server did not become healthy")
	return "", ""
}

func reminderRequest(t *testing.T, base, method, path, bearer, body string) (int, map[string]json.RawMessage) {
	t.Helper()
	req, err := http.NewRequest(method, base+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var data map[string]json.RawMessage
	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		t.Fatalf("%s %s: invalid JSON: %v", method, path, err)
	}
	return res.StatusCode, data
}

func TestReminderNotificationSnapshot(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const path = "/api/v1/reminders/notification-snapshot"
	register := func(email string) (string, string) {
		t.Helper()
		status, result := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", fmt.Sprintf(`{"email":%q,"password":"test-only-password-123!"}`, email))
		if status != http.StatusCreated {
			t.Fatalf("register %s: status %d", email, status)
		}
		var token string
		var user struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(result["token"], &token) != nil || token == "" || json.Unmarshal(result["user"], &user) != nil || user.ID == "" {
			t.Fatal("invalid registration response")
		}
		return token, user.ID
	}
	tokenA, userA := register("snapshot-a@example.invalid")
	tokenB, userB := register("snapshot-b@example.invalid")
	if _, err := db.Exec("UPDATE financial_states SET revision=7 WHERE user_id=$1", userA); err != nil {
		t.Fatal(err)
	}
	status, _ := reminderRequest(t, base, "GET", path, "", "")
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated snapshot: got %d, want 401", status)
	}
	status, empty := reminderRequest(t, base, "GET", path, tokenA, "")
	if string(empty["bookRevision"]) != "7" {
		t.Fatal("missing owner revision", empty)
	}
	if status != http.StatusOK || string(empty["reminders"]) != "[]" || string(empty["total"]) != "0" {
		t.Fatalf("empty snapshot: got %d, %s", status, empty)
	}
	start := time.Now().UTC().Truncate(time.Second).Add(48 * time.Hour)
	insert := func(user string, n, offset, revision int) {
		t.Helper()
		itemID := fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
		_, err := db.Exec(`INSERT INTO reminders(id,user_id,title,due_at,time_zone,revision) VALUES($1,$2,$3,$4,$5,$6)`, itemID, user, "private title", start.Add(time.Duration(offset)*time.Minute), "Asia/Ho_Chi_Minh", revision)
		if err != nil {
			t.Fatal(err)
		}
	}
	// Insert backwards to catch missing due-time ordering. IDs 1 and 2 tie on time.
	for i := 52; i >= 1; i-- {
		offset := i - 2
		if offset < 0 {
			offset = 0
		}
		insert(userA, i, offset, i%3+1)
	}
	insert(userA, 99, -7*24*60, 1)
	insert(userB, 900, 0, 1)
	status, result := reminderRequest(t, base, "GET", path+"?userId="+userB, tokenA, "")
	if status != http.StatusOK || string(result["total"]) != "52" {
		t.Fatalf("snapshot count: got %d, %s", status, result)
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(result["reminders"], &items); err != nil || len(items) != 50 {
		t.Fatalf("snapshot should contain 50 nearest: %s", result["reminders"])
	}
	for index, item := range items {
		n := index + 1
		var id string
		var due time.Time
		var revision int
		if len(item) != 3 || json.Unmarshal(item["id"], &id) != nil || json.Unmarshal(item["dueAt"], &due) != nil || json.Unmarshal(item["revision"], &revision) != nil {
			t.Fatalf("snapshot contains unexpected fields or values: %s", result["reminders"])
		}
		offset := n - 2
		if offset < 0 {
			offset = 0
		}
		if id != fmt.Sprintf("00000000-0000-4000-8000-%012d", n) || !due.Equal(start.Add(time.Duration(offset)*time.Minute)) || revision != n%3+1 {
			t.Fatalf("item %d is out of order or has wrong values: %s", n, result["reminders"])
		}
	}
	status, other := reminderRequest(t, base, "GET", path, tokenB, "")
	var otherItems []map[string]json.RawMessage
	if status != http.StatusOK || string(other["total"]) != "1" || json.Unmarshal(other["reminders"], &otherItems) != nil || len(otherItems) != 1 || string(otherItems[0]["id"]) != `"00000000-0000-4000-8000-000000000900"` {
		t.Fatalf("other account snapshot: got %d, %s", status, other)
	}
	body := `{"requestKey":"acf10fa7-8136-4f57-8602-02cee0c47110","title":"Techcombank","timeZone":"Asia/Ho_Chi_Minh","dueAt":"2099-01-31T08:00:00+07:00","monthly":true}`
	code, saved := reminderRequest(t, base, "POST", "/api/v1/reminders", tokenB, body)
	var recurring reminder
	if code != 201 || json.Unmarshal(saved["reminder"], &recurring) != nil || !recurring.Monthly {
		t.Fatal(code, saved)
	}
	_, schedule := reminderRequest(t, base, "GET", path, tokenB, "")
	var dates []reminder
	if json.Unmarshal(schedule["reminders"], &dates) != nil || len(dates) != 13 || dates[2].DueAt.Format(time.RFC3339) != "2099-02-28T01:00:00Z" || dates[3].DueAt.Day() != 31 || dates[1].ID == dates[2].ID {
		t.Fatal(dates)
	}
	if _, err := db.Exec("UPDATE reminders SET due_at='2020-01-31T08:00:00+07:00' WHERE id=$1", recurring.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		day    string
		status int
	}{{"30", 400}, {"31", 200}} {
		edit := fmt.Sprintf(`{"title":"Đổi giờ","dueAt":"2020-01-%sT12:30:00+07:00","timeZone":"Asia/Ho_Chi_Minh","revision":1}`, tc.day)
		status, result := reminderRequest(t, base, "PUT", "/api/v1/reminders/"+recurring.ID, tokenB, edit)
		if status != tc.status {
			t.Fatal(status, result)
		}
		if status == 200 && (json.Unmarshal(result["reminder"], &recurring) != nil || !recurring.Monthly || recurring.DueAt.Day() != 31 || recurring.DueAt.Hour() != 12) {
			t.Fatal(recurring)
		}
	}
	_, schedule = reminderRequest(t, base, "GET", path, tokenB, "")
	if json.Unmarshal(schedule["reminders"], &dates) != nil || len(dates) != 13 {
		t.Fatal(schedule)
	}
	for _, d := range dates {
		if d.ID == "00000000-0000-4000-8000-000000000900" {
			continue
		}
		if d.DueAt.In(spendZone).AddDate(0, 0, 1).Day() != 1 || d.DueAt.In(spendZone).Hour() != 12 {
			t.Fatal(d)
		}
	}
}

func TestReminderRejectsPastWrites(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	register := func(email string) (string, string) {
		t.Helper()
		status, result := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", fmt.Sprintf(`{"email":%q,"password":"test-only-password-123!"}`, email))
		var token string
		var user struct {
			ID string `json:"id"`
		}
		if status != http.StatusCreated || json.Unmarshal(result["token"], &token) != nil || token == "" || json.Unmarshal(result["user"], &user) != nil || user.ID == "" {
			t.Fatalf("registration: status %d", status)
		}
		return token, user.ID
	}

	t.Run("new past reminder is rejected without a receipt", func(t *testing.T) {
		token, user := register("past-create@example.invalid")
		body := `{"requestKey":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","title":"Quá hạn","dueAt":"2020-01-02T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`
		status, _ := reminderRequest(t, base, "POST", "/api/v1/reminders", token, body)
		if status != http.StatusBadRequest {
			t.Fatalf("past creation: got %d, want 400", status)
		}
		for _, table := range []string{"reminders", "reminder_requests"} {
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE user_id=$1", user).Scan(&count); err != nil || count != 0 {
				t.Fatalf("%s: got %d rows (%v)", table, count, err)
			}
		}
	})

	t.Run("past update leaves reminder and receipt unchanged", func(t *testing.T) {
		token, _ := register("past-update@example.invalid")
		original := `{"requestKey":"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb","title":"Chưa đến hạn","dueAt":"2099-01-02T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`
		status, created := reminderRequest(t, base, "POST", "/api/v1/reminders", token, original)
		var item struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			DueAt    string `json:"dueAt"`
			Revision int    `json:"revision"`
		}
		if status != http.StatusCreated || json.Unmarshal(created["reminder"], &item) != nil || item.ID == "" {
			t.Fatalf("create: got %d", status)
		}
		path := "/api/v1/reminders/" + item.ID
		status, _ = reminderRequest(t, base, "PUT", path, token, `{"title":"Đổi quá khứ","dueAt":"2020-01-02T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh","revision":1}`)
		if status != http.StatusBadRequest {
			t.Fatalf("past update: got %d, want 400", status)
		}
		status, result := reminderRequest(t, base, "GET", path, token, "")
		var got struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			DueAt    string `json:"dueAt"`
			Revision int    `json:"revision"`
		}
		if status != http.StatusOK || json.Unmarshal(result["reminder"], &got) != nil || got != item {
			t.Fatalf("rejected update changed reminder: status %d, %+v", status, got)
		}
		status, result = reminderRequest(t, base, "POST", "/api/v1/reminders", token, original)
		if status != http.StatusOK || json.Unmarshal(result["reminder"], &got) != nil || got != item {
			t.Fatalf("rejected update damaged receipt: status %d, %+v", status, got)
		}
	})

	t.Run("new reminder expiring while waiting for lock is rejected", func(t *testing.T) {
		token, user := register("past-lock@example.invalid")
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		var locked string
		if err := tx.QueryRow(`SELECT id FROM users WHERE id=$1 FOR UPDATE`, user).Scan(&locked); err != nil {
			t.Fatal(err)
		}
		var due time.Time
		if err := db.QueryRow(`SELECT clock_timestamp() + interval '5 seconds'`).Scan(&due); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"requestKey":"dddddddd-dddd-4ddd-8ddd-dddddddddddd","title":"Đợi khóa","dueAt":%q,"timeZone":"UTC"}`, due.UTC().Format(time.RFC3339Nano))
		req, err := http.NewRequest("POST", base+"/api/v1/reminders", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		results := make(chan int, 1)
		go func() {
			res, err := (&http.Client{Timeout: 12 * time.Second}).Do(req)
			if err != nil {
				results <- 0
				return
			}
			defer res.Body.Close()
			results <- res.StatusCode
		}()
		deadline := time.Now().Add(4 * time.Second)
		for {
			var blocked bool
			if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND query='SELECT id FROM users WHERE id=$1 FOR UPDATE')`).Scan(&blocked); err != nil {
				t.Fatal(err)
			}
			if blocked {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("request did not reach the user lock before due time")
			}
			time.Sleep(20 * time.Millisecond)
		}
		if _, err := db.Exec(`SELECT pg_sleep(GREATEST(0, EXTRACT(EPOCH FROM ($1::timestamptz - clock_timestamp()))) + 0.05)`, due); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if status := <-results; status != http.StatusBadRequest {
			t.Fatalf("past after lock: got %d, want 400", status)
		}
		for _, table := range []string{"reminders", "reminder_requests"} {
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE user_id=$1", user).Scan(&count); err != nil || count != 0 {
				t.Fatalf("%s: got %d rows (%v)", table, count, err)
			}
		}
	})

	t.Run("idempotent retry remains valid after due time", func(t *testing.T) {
		token, _ := register("past-retry@example.invalid")
		var due time.Time
		if err := db.QueryRow(`SELECT clock_timestamp() + interval '4 seconds'`).Scan(&due); err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"requestKey":"cccccccc-cccc-4ccc-8ccc-cccccccccccc","title":"Retry","dueAt":%q,"timeZone":"UTC"}`, due.UTC().Format(time.RFC3339Nano))
		status, created := reminderRequest(t, base, "POST", "/api/v1/reminders", token, body)
		var item struct {
			ID string `json:"id"`
		}
		if status != http.StatusCreated || json.Unmarshal(created["reminder"], &item) != nil || item.ID == "" {
			t.Fatalf("create before due: status %d", status)
		}
		deadline := time.Now().Add(8 * time.Second)
		for {
			var expired bool
			if err := db.QueryRow(`SELECT clock_timestamp() >= $1`, due).Scan(&expired); err != nil {
				t.Fatal(err)
			}
			if expired {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("database clock did not reach due time")
			}
			time.Sleep(20 * time.Millisecond)
		}
		status, replay := reminderRequest(t, base, "POST", "/api/v1/reminders", token, body)
		var replayed struct {
			ID string `json:"id"`
		}
		if status != http.StatusOK || json.Unmarshal(replay["reminder"], &replayed) != nil || replayed.ID != item.ID {
			t.Fatalf("retry after due: status %d, id %q", status, replayed.ID)
		}
		changed := strings.Replace(body, `"title":"Retry"`, `"title":"Khác"`, 1)
		status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", token, changed)
		if status != http.StatusConflict {
			t.Fatalf("changed retry after due: status %d, want 409", status)
		}
		status, _ = reminderRequest(t, base, "DELETE", "/api/v1/reminders/"+item.ID, token, `{"revision":1}`)
		if status != http.StatusOK {
			t.Fatalf("delete expired reminder: status %d", status)
		}
		status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", token, body)
		if status != http.StatusGone {
			t.Fatalf("retry after delete: status %d, want 410", status)
		}
	})
}

func TestReminderAPI(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"reminder-test@example.invalid","password":"test-only-password-123!"}`)
	if status != http.StatusCreated {
		t.Fatalf("register: got %d", status)
	}
	var bearer string
	if err := json.Unmarshal(registration["token"], &bearer); err != nil || bearer == "" {
		t.Fatal("registration did not return a session")
	}
	t.Run("requires session", func(t *testing.T) {
		status, _ := reminderRequest(t, base, "GET", "/api/v1/reminders", "", "")
		if status != http.StatusUnauthorized {
			t.Fatalf("got %d, want 401", status)
		}
	})
	for name, body := range map[string]string{
		"empty title":           `{"requestKey":"11111111-1111-4111-8111-111111111111","title":" ","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"long title":            `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"` + strings.Repeat("a", 201) + `","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"invalid time":          `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-02-30T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"missing key":           `{"title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"identifying key":       `{"requestKey":"dong-tien-cho-Nguyen-Van-A","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"wrong UUID version":    `{"requestKey":"11111111-1111-1111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"invalid timezone":      `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Unknown/Place"}`,
		"server local timezone": `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Local"}`,
		"mismatched offset":     `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+08:00","timeZone":"Asia/Ho_Chi_Minh"}`,
		"injected user":         `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh","userId":"any"}`,
		"extra JSON":            `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			status, _ := reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, body)
			if status != http.StatusBadRequest {
				t.Fatalf("got %d, want 400", status)
			}
		})
	}
	status, created := reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`)
	if status != http.StatusCreated {
		t.Fatalf("create reminder: got %d, want 201; response %s", status, created["error"])
	}
	status, listed := reminderRequest(t, base, "GET", "/api/v1/reminders", bearer, "")
	if status != http.StatusOK {
		t.Fatalf("list reminders: got %d", status)
	}
	var reminders []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		DueAt    string `json:"dueAt"`
		TimeZone string `json:"timeZone"`
		Revision int64  `json:"revision"`
	}
	if err := json.Unmarshal(listed["reminders"], &reminders); err != nil || len(reminders) != 1 {
		t.Fatalf("expected one reminder: %s", listed["reminders"])
	}
	when, err := time.Parse(time.RFC3339, reminders[0].DueAt)
	want, _ := time.Parse(time.RFC3339, "2099-12-15T09:00:00+07:00")
	if err != nil || !when.Equal(want) || reminders[0].ID == "" || reminders[0].Title != "Nộp tiền" || reminders[0].TimeZone != "Asia/Ho_Chi_Minh" || reminders[0].Revision != 1 {
		t.Fatalf("unexpected reminder: %+v", reminders[0])
	}
	const original = `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Nộp tiền","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`
	t.Run("retry returns original reminder", func(t *testing.T) {
		status, result := reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, original)
		var replay struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(result["reminder"], &replay)
		if status != http.StatusOK || replay.ID != reminders[0].ID {
			t.Fatalf("retry: status %d, id %q", status, replay.ID)
		}
	})
	t.Run("same key cannot change request", func(t *testing.T) {
		status, _ := reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Khác","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`)
		if status != http.StatusConflict {
			t.Fatalf("got %d, want 409", status)
		}
	})
	t.Run("concurrent retry creates only one", func(t *testing.T) {
		const body = `{"requestKey":"22222222-2222-4222-8222-222222222222","title":"Nhắc đôi","dueAt":"2099-12-16T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`
		codes := make(chan int, 2)
		for i := 0; i < 2; i++ {
			go func() {
				code := 0
				defer func() { codes <- code }()
				req, err := http.NewRequest("POST", base+"/api/v1/reminders", strings.NewReader(body))
				if err != nil {
					return
				}
				req.Header.Set("Authorization", "Bearer "+bearer)
				res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
				if err != nil {
					return
				}
				defer res.Body.Close()
				code = res.StatusCode
			}()
		}
		first, second := <-codes, <-codes
		if !((first == 201 && second == 200) || (first == 200 && second == 201)) {
			t.Fatalf("concurrent results: %d, %d", first, second)
		}
	})
	status, otherRegistration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"reminder-other@example.invalid","password":"test-only-password-123!"}`)
	if status != 201 {
		t.Fatalf("register other: %d", status)
	}
	var otherBearer string
	var otherUser struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(otherRegistration["token"], &otherBearer) != nil || otherBearer == "" || json.Unmarshal(otherRegistration["user"], &otherUser) != nil || otherUser.ID == "" {
		t.Fatal("other registration invalid")
	}
	path := "/api/v1/reminders/" + reminders[0].ID
	t.Run("retrieved reminder can be saved unchanged", func(t *testing.T) {
		status, created := reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, `{"requestKey":"33333333-3333-4333-8333-333333333333","title":"Giữ nguyên","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`)
		var item struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			DueAt    string `json:"dueAt"`
			TimeZone string `json:"timeZone"`
			Revision int64  `json:"revision"`
		}
		if status != 201 || json.Unmarshal(created["reminder"], &item) != nil || item.ID == "" {
			t.Fatalf("create: %d", status)
		}
		roundtripPath := "/api/v1/reminders/" + item.ID
		status, got := reminderRequest(t, base, "GET", roundtripPath, bearer, "")
		if status != 200 || json.Unmarshal(got["reminder"], &item) != nil {
			t.Fatalf("read: %d", status)
		}
		body, err := json.Marshal(map[string]any{"title": "Đã sửa", "dueAt": item.DueAt, "timeZone": item.TimeZone, "revision": item.Revision})
		if err != nil {
			t.Fatal(err)
		}
		status, _ = reminderRequest(t, base, "PUT", roundtripPath, bearer, string(body))
		if status != 200 {
			t.Fatalf("save unmodified response: %d (dueAt %s in %s)", status, item.DueAt, item.TimeZone)
		}
	})
	t.Run("owner isolation", func(t *testing.T) {
		status, _ := reminderRequest(t, base, "GET", path, bearer, "")
		if status != 200 {
			t.Fatalf("owner get: %d", status)
		}
		status, otherList := reminderRequest(t, base, "GET", "/api/v1/reminders", otherBearer, "")
		if status != 200 || string(otherList["reminders"]) != "[]" {
			t.Fatalf("other list: %d %s", status, otherList["reminders"])
		}
		for _, c := range []struct{ method, body string }{
			{"GET", ""},
			{"PUT", `{"title":"X","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh","revision":1}`},
			{"DELETE", `{"revision":1}`},
		} {
			status, _ = reminderRequest(t, base, c.method, path, otherBearer, c.body)
			if status != 404 {
				t.Errorf("other %s: got %d, want 404", c.method, status)
			}
		}
		status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", otherBearer, original)
		if status != 201 {
			t.Fatalf("same request key in other account: %d", status)
		}
	})
	t.Run("old client state update preserves reminders", func(t *testing.T) {
		status, state := reminderRequest(t, base, "GET", "/api/v1/state", bearer, "")
		if status != 200 {
			t.Fatalf("get state: %d", status)
		}
		body := `{"revision":` + string(state["revision"]) + `,"data":` + string(state["data"]) + `}`
		status, _ = reminderRequest(t, base, "PUT", "/api/v1/state", bearer, body)
		if status != 200 {
			t.Fatalf("put state: %d", status)
		}
		status, _ = reminderRequest(t, base, "GET", path, bearer, "")
		if status != 200 {
			t.Fatalf("reminder lost after state update: %d", status)
		}
	})
	t.Run("update and delete protect revision", func(t *testing.T) {
		for _, body := range []string{
			`{"title":"X","dueAt":"bad","timeZone":"UTC","revision":1}`,
			`{"title":"X","dueAt":"2099-12-16T10:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`,
			`{"title":"X","dueAt":"2099-12-16T10:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh","revision":1,"userId":"other"}`,
		} {
			status, _ := reminderRequest(t, base, "PUT", path, bearer, body)
			if status != 400 {
				t.Errorf("invalid update: %d", status)
			}
		}
		status, _ := reminderRequest(t, base, "DELETE", path, bearer, `{"revision":0}`)
		if status != 400 {
			t.Errorf("invalid delete: %d", status)
		}
		var fingerprint sql.NullString
		if err := db.QueryRow(`SELECT fingerprint FROM reminder_requests WHERE reminder_id=$1`, reminders[0].ID).Scan(&fingerprint); err != nil || !fingerprint.Valid {
			t.Fatalf("initial receipt missing: %v", err)
		}
		updatedBody := `{"title":"Nộp tiền mới","dueAt":"2099-12-16T10:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh","revision":1}`
		status, updated := reminderRequest(t, base, "PUT", path, bearer, updatedBody)
		var result struct {
			Title    string `json:"title"`
			Revision int64  `json:"revision"`
		}
		_ = json.Unmarshal(updated["reminder"], &result)
		if status != 200 || result.Title != "Nộp tiền mới" || result.Revision != 2 {
			t.Fatalf("update: %d %+v", status, result)
		}
		if err := db.QueryRow(`SELECT fingerprint FROM reminder_requests WHERE reminder_id=$1`, reminders[0].ID).Scan(&fingerprint); err != nil || fingerprint.Valid {
			t.Errorf("old fingerprint retained after update: %v", err)
		}
		status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, original)
		if status != 409 {
			t.Errorf("retry after edit: %d", status)
		}
		status, _ = reminderRequest(t, base, "PUT", path, bearer, updatedBody)
		if status != 409 {
			t.Errorf("stale update: %d", status)
		}
		status, _ = reminderRequest(t, base, "DELETE", path, bearer, `{"revision":1}`)
		if status != 409 {
			t.Errorf("stale delete: %d", status)
		}
		if err := db.QueryRow(`SELECT fingerprint FROM reminder_requests WHERE reminder_id=$1`, reminders[0].ID).Scan(&fingerprint); err != nil || fingerprint.Valid {
			t.Errorf("stale delete damaged receipt: %v", err)
		}
		status, _ = reminderRequest(t, base, "GET", path, bearer, "")
		if status != 200 {
			t.Errorf("stale request deleted reminder: %d", status)
		}
		status, _ = reminderRequest(t, base, "DELETE", path, bearer, `{"revision":2}`)
		if status != 200 {
			t.Fatalf("delete: %d", status)
		}
		status, _ = reminderRequest(t, base, "GET", path, bearer, "")
		if status != 404 {
			t.Errorf("deleted reminder: %d", status)
		}
		if err := db.QueryRow(`SELECT fingerprint FROM reminder_requests WHERE reminder_id=$1`, reminders[0].ID).Scan(&fingerprint); err != nil || fingerprint.Valid {
			t.Errorf("deleted reminder fingerprint retained: %v", err)
		}
		status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, original)
		if status != 410 {
			t.Errorf("retry resurrected deleted reminder: %d", status)
		}
		status, _ = reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, `{"requestKey":"11111111-1111-4111-8111-111111111111","title":"Khác","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`)
		if status != 410 {
			t.Errorf("deleted key was not tombstoned: %d", status)
		}
	})
	t.Run("concurrent updates do not lose changes", func(t *testing.T) {
		status, created := reminderRequest(t, base, "POST", "/api/v1/reminders", bearer, `{"requestKey":"44444444-4444-4444-8444-444444444444","title":"Cũ","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`)
		var item struct {
			ID string `json:"id"`
		}
		if status != 201 || json.Unmarshal(created["reminder"], &item) != nil || item.ID == "" {
			t.Fatalf("create: %d", status)
		}
		updatePath := "/api/v1/reminders/" + item.ID
		codes := make(chan int, 2)
		for _, title := range []string{"Một", "Hai"} {
			go func(title string) {
				code := 0
				defer func() { codes <- code }()
				body, _ := json.Marshal(map[string]any{"title": title, "dueAt": "2099-12-15T09:00:00+07:00", "timeZone": "Asia/Ho_Chi_Minh", "revision": 1})
				req, err := http.NewRequest("PUT", base+updatePath, bytes.NewReader(body))
				if err != nil {
					return
				}
				req.Header.Set("Authorization", "Bearer "+bearer)
				res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
				if err != nil {
					return
				}
				defer res.Body.Close()
				code = res.StatusCode
			}(title)
		}
		first, second := <-codes, <-codes
		if !((first == 200 && second == 409) || (first == 409 && second == 200)) {
			t.Fatalf("concurrent updates: %d, %d", first, second)
		}
		status, updated := reminderRequest(t, base, "GET", updatePath, bearer, "")
		var result struct {
			Title    string `json:"title"`
			Revision int64  `json:"revision"`
		}
		if status != 200 || json.Unmarshal(updated["reminder"], &result) != nil || result.Revision != 2 || (result.Title != "Một" && result.Title != "Hai") {
			t.Fatalf("updated result: %d %+v", status, result)
		}
	})
	t.Run("bounded stable pagination", func(t *testing.T) {
		status, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"reminder-pages@example.invalid","password":"test-only-password-123!"}`)
		var token string
		if status != 201 || json.Unmarshal(registered["token"], &token) != nil || token == "" {
			t.Fatalf("register: %d", status)
		}
		ids := make(map[string]bool)
		for i := 1; i <= 101; i++ {
			key := fmt.Sprintf("55555555-5555-4555-8555-%012x", i)
			body := fmt.Sprintf(`{"requestKey":%q,"title":"Nhắc","dueAt":"2099-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh"}`, key)
			status, result := reminderRequest(t, base, "POST", "/api/v1/reminders", token, body)
			var item struct {
				ID string `json:"id"`
			}
			if status != 201 || json.Unmarshal(result["reminder"], &item) != nil || item.ID == "" {
				t.Fatalf("create %d: %d", i, status)
			}
			ids[item.ID] = true
		}
		for _, path := range []string{"/api/v1/reminders?cursor=invalid", "/api/v1/reminders?limit=0", "/api/v1/reminders?limit=101", "/api/v1/reminders?limit=x", "/api/v1/reminders?limit=1&limit=2", "/api/v1/reminders?cursor=&cursor=x"} {
			status, _ := reminderRequest(t, base, "GET", path, token, "")
			if status != 400 {
				t.Errorf("invalid page %s: %d", path, status)
			}
		}
		status, first := reminderRequest(t, base, "GET", "/api/v1/reminders", token, "")
		var page []struct {
			ID string `json:"id"`
		}
		var cursor string
		if status != 200 || json.Unmarshal(first["reminders"], &page) != nil || len(page) != 100 || json.Unmarshal(first["nextCursor"], &cursor) != nil || cursor == "" {
			t.Fatalf("first page status=%d length=%d cursor=%q", status, len(page), cursor)
		}
		seen := make(map[string]bool)
		for _, item := range page {
			if !ids[item.ID] || seen[item.ID] {
				t.Fatalf("unexpected or duplicate id %q", item.ID)
			}
			seen[item.ID] = true
		}
		unseen := ""
		for id := range ids {
			if !seen[id] {
				unseen = id
			}
		}
		if unseen == "" {
			t.Fatal("missing unseen item")
		}
		status, _ = reminderRequest(t, base, "PUT", "/api/v1/reminders/"+unseen, token, `{"title":"Đổi ngày","dueAt":"2098-12-15T09:00:00+07:00","timeZone":"Asia/Ho_Chi_Minh","revision":1}`)
		if status != 200 {
			t.Fatalf("change due date while paging: %d", status)
		}
		status, last := reminderRequest(t, base, "GET", "/api/v1/reminders?cursor="+url.QueryEscape(cursor), token, "")
		var remainder []struct {
			ID string `json:"id"`
		}
		if status != 200 || json.Unmarshal(last["reminders"], &remainder) != nil || len(remainder) != 1 || remainder[0].ID != unseen || string(last["nextCursor"]) != "null" {
			t.Fatalf("last page status=%d items=%s next=%s", status, last["reminders"], last["nextCursor"])
		}
		if seen[remainder[0].ID] {
			t.Fatal("duplicate item across pages")
		}
	})
	t.Run("account deletion cascades reminder data", func(t *testing.T) {
		var before int
		if err := db.QueryRow(`SELECT COUNT(*) FROM reminders WHERE user_id=$1`, otherUser.ID).Scan(&before); err != nil || before != 1 {
			t.Fatalf("other reminders before delete: %d (%v)", before, err)
		}
		status, _ := reminderRequest(t, base, "DELETE", "/api/v1/account", otherBearer, `{"password":"test-only-password-123!"}`)
		if status != 200 {
			t.Fatalf("delete account: %d", status)
		}
		for _, table := range []string{"reminders", "reminder_requests"} {
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE user_id=$1", otherUser.ID).Scan(&count); err != nil || count != 0 {
				t.Errorf("%s left %d rows (%v)", table, count, err)
			}
		}
		status, _ = reminderRequest(t, base, "GET", "/api/v1/reminders", otherBearer, "")
		if status != 401 {
			t.Errorf("deleted session: %d", status)
		}
	})
}

func astraOnlyConfig(key string) []string {
	return []string{"OPENAI_API_KEY=" + key, "OPENAI_MODEL=gpt-6.3-astra",
		"OPENAI_BASE_URL=" + strings.TrimSuffix(astraEndpoint, "/chat/completions"),
		"OPENAI_API_MODE=chat_completions", "AI_PROVIDER_LABEL=CodeLocal: GPT-6.3 Astra (APIShop)"}
}

func TestAstraOnlyRouting(t *testing.T) {
	t.Setenv("AI_REMINDERS_ENABLED", "1")
	t.Setenv("APISHOP_API_KEY", "")
	for _, pair := range astraOnlyConfig("isolated") {
		k, v, _ := strings.Cut(pair, "=")
		t.Setenv(k, v)
	}
	var a server
	a.configureAI()
	if a.aiEndpoint != astraEndpoint || a.aiProvider() == "" || a.aiKey != "isolated" || a.aiModel != "gpt-6.3-astra" || a.astraKey != "" {
		t.Fatal("expected a single Astra provider")
	}
	calls := 0
	a.aiClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != astraEndpoint || req.Header.Get("Authorization") != "Bearer isolated" {
			t.Fatal("unexpected provider")
		}
		return &http.Response{StatusCode: 429, Body: http.NoBody}, nil
	})
	_, err := a.converse(context.Background(), []aiMessage{{"user", "Lập ngân sách giúp tôi"}}, nil, "", nil, "", "agent")
	if calls != 1 || err != errAstraUnavailable {
		t.Fatalf("unexpected fallback: %d calls, %v", calls, err)
	}
}

// Run the agent against the real router and a disposable, socket-only database.
func TestMCPHouseholdAndStatementOAuth(t *testing.T) {
	base, _ := isolatedServer(t, "MCP_PUBLIC_ORIGIN=https://mcp.example.test")
	cmd := exec.Command("node", "../../../scripts/cu-mcp-check.mjs", base)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SMOKE_ALLOW_OAUTH_CLIENT=1"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestAgentChatAPI(t *testing.T) {
	cases := strings.Fields(os.Getenv("CU_TEST_CASES"))
	if len(cases) == 0 {
		t.Skip("set CU_TEST_CASES to named chat scenarios")
	}
	for _, name := range cases {
		if strings.HasPrefix(name, "-") {
			t.Fatal("expected case names, not CLI flags")
		}
	}
	cfg := []string{"AI_REMINDERS_ENABLED=1"}
	switch os.Getenv("STEWARD_LIVE_AI") {
	case "astra":
		key := strings.TrimSpace(os.Getenv("CU_ASTRA_TEST_KEY"))
		if key == "" {
			t.Fatal("Astra-only runs require CU_ASTRA_TEST_KEY")
		}
		cfg = append(cfg, astraOnlyConfig(key)...)
		t.Log("Astra only; no fallback")
	case "1":
		if os.Getenv("CU_TEST_API_KEY") == "" || os.Getenv("CU_TEST_MODEL") == "" {
			t.Fatal("live runs require CU_TEST_API_KEY and CU_TEST_MODEL")
		}
		if key := os.Getenv("CU_ASTRA_TEST_KEY"); key != "" {
			cfg = append(cfg, "APISHOP_API_KEY="+key)
		}
		cfg = append(cfg, "OPENAI_API_KEY="+os.Getenv("CU_TEST_API_KEY"), "OPENAI_MODEL="+os.Getenv("CU_TEST_MODEL"),
			"OPENAI_BASE_URL="+os.Getenv("CU_TEST_BASE_URL"), "OPENAI_API_MODE="+os.Getenv("CU_TEST_API_MODE"))
	case "", "0":
		cfg = append(cfg, "OPENAI_API_MODE=chat_completions", "OPENAI_API_KEY=offline", "OPENAI_MODEL=offline", "OPENAI_BASE_URL=https://127.0.0.1:1", "AI_PROVIDER_LABEL=Local test")
		cases = append([]string{"--reads"}, cases...)
	default:
		t.Fatal("STEWARD_LIVE_AI must be 0, 1 or astra")
	}
	base, _ := isolatedServer(t, cfg...)
	cmd := exec.Command("node", append([]string{"../../../scripts/cu-chat.mjs", base}, cases...)...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

// Send only the newest message so the server must recover each account's own plan.
func TestConcurrentBudgetChats(t *testing.T) {
	base, _ := isolatedServer(t, "AI_REMINDERS_ENABLED=1", "OPENAI_API_KEY=offline", "OPENAI_MODEL=offline", "OPENAI_BASE_URL=https://127.0.0.1:1")
	for i := range 32 {
		code, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", fmt.Sprintf(`{"email":"budget%d@example.invalid","password":"local-test-password!"}`, i))
		var token string
		var owner user
		if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil || owner.ID == "" || token == "" {
			t.Fatalf("registration %d: HTTP %d", i, code)
		}
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			var thread string
			questions := []string{"Lập ngân sách tháng này", fmt.Sprintf("%d triệu", 12+i), "4 triệu", "1 triệu", "2 triệu", "Nhầm, hóa đơn chưa ghi là 1 triệu"}
			for turn, q := range questions {
				body, err := json.Marshal(map[string]any{"owner": owner.ID, "conversationId": thread, "consent": true, "agent": true, "mode": "chat", "noModel": true, "messages": []aiMessage{{"user", q}}})
				if err != nil {
					t.Fatal(err)
				}
				status, res := reminderRequest(t, base, "POST", "/api/v1/ai/chat", token, string(body))
				var next string
				if status != 200 || json.Unmarshal(res["conversationId"], &next) != nil || next == "" || thread != "" && thread != next {
					t.Fatalf("turn %d: HTTP %d, missing or changed thread", turn, status)
				}
				thread = next
				if turn >= 4 {
					var card financeCard
					bill := []int{2, 1}[turn-4]
					want := float64(12+i-4-1-bill) * 1e6
					if json.Unmarshal(res["report"], &card) != nil || card.Amount == nil || *card.Amount != want {
						t.Fatalf("turn %d: expected %v, got %s", turn, want, res["report"])
					}
				}
			}
			status, history := reminderRequest(t, base, "GET", "/api/v1/ai/chats/"+thread+"?owner="+owner.ID, token, "")
			var messages []aiMessage
			if status != 200 || json.Unmarshal(history["messages"], &messages) != nil || len(messages) != 2*len(questions) {
				t.Fatalf("incomplete history: HTTP %d, %d messages", status, len(messages))
			}
			for j, q := range questions {
				if messages[2*j].Role != "user" || messages[2*j].Content != q {
					t.Fatalf("wrong history at turn %d", j)
				}
			}
		})
	}
}
