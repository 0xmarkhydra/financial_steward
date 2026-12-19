package main

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEmailRecovery(t *testing.T) {
	base, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const email = "email@example.invalid"
	status, auth := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"email@example.invalid","password":"Test-Only-Password-001","device":"iOS"}`)
	var u user
	var bearer string
	if status != 201 || json.Unmarshal(auth["user"], &u) != nil || json.Unmarshal(auth["token"], &bearer) != nil {
		t.Fatal(status)
	}
	a := server{db: db}
	call := func(owner user, code string) int {
		body := map[string]string{"email": email, "code": code}
		if code != "" && owner.ID == "" {
			body["newPassword"] = "Test-Only-Password-002"
		}
		buf, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		a.emailCode(w, httptest.NewRequest("POST", "/api/v1/auth/reset-password", strings.NewReader(string(buf))), owner)
		return w.Code
	}
	check := func(got, want int) {
		t.Helper()
		if got != want {
			t.Fatalf("status %d want %d", got, want)
		}
	}
	check(call(u, ""), 503)
	type message struct {
		address, code string
		reset         bool
	}
	sent := make(chan message, 10)
	a.sendCode = func(address, code string, reset bool) error { sent <- message{address, code, reset}; return nil }
	receive := func(reset bool) string {
		t.Helper()
		select {
		case m := <-sent:
			if m.address != email || m.reset != reset || len(m.code) != 35 || !disclosedSecret.MatchString("mã của tôi: "+m.code) {
				t.Fatal("unexpected message")
			}
			return m.code
		case <-time.After(time.Second):
			t.Fatal("missing code")
		}
		return ""
	}
	age := func() {
		t.Helper()
		if _, err := db.Exec("UPDATE email_codes SET issued_at=now()-interval '11 minutes'"); err != nil {
			t.Fatal(err)
		}
	}
	check(call(user{}, ""), 202)
	check(call(u, ""), 202)
	verify := receive(false)
	check(call(user{}, verify), 400)
	check(call(u, verify), 200)
	check(call(u, verify), 400)
	check(call(user{}, ""), 202)
	expired := receive(true)
	age()
	check(call(user{}, expired), 400)
	check(call(user{}, ""), 202)
	locked := receive(true)
	for i := 0; i < 5; i++ {
		check(call(user{}, "wrong"), 400)
	}
	check(call(user{}, locked), 400)
	age()
	check(call(user{}, ""), 202)
	code := receive(true)
	check(call(user{}, ""), 202)
	result := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() { result <- call(user{}, code) }()
	}
	first, second := <-result, <-result
	if first+second != 600 || first != 200 && second != 200 {
		t.Fatal(first, second)
	}
	check(call(user{}, code), 400)
	status, _ = reminderRequest(t, base, "GET", "/api/v1/me", bearer, "")
	check(status, 401)
	status, _ = reminderRequest(t, base, "POST", "/api/v1/auth/login", "", `{"email":"email@example.invalid","password":"Test-Only-Password-002"}`)
	check(status, 200)
	if len(sent) != 0 {
		t.Fatal("unexpected resend")
	}
}
