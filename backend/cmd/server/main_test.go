package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidEmail(t *testing.T) {
	for _, email := range []string{"user@example.com", "UPPER@EXAMPLE.COM"} {
		if !validEmail(email) {
			t.Errorf("valid email rejected: %s", email)
		}
	}
	for _, email := range []string{"", "bad value@example.com", "just-text", "a@", "foo@example.com\n"} {
		if validEmail(email) {
			t.Errorf("invalid email accepted: %q", email)
		}
	}
}
func TestCORS(t *testing.T) {
	a := &server{origins: map[string]bool{"https://financial.example": true}}
	handler := a.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	allowed := httptest.NewRequest("GET", "/api/v1/state", nil)
	allowed.Header.Set("Origin", "https://financial.example")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, allowed)
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "https://financial.example" {
		t.Fatalf("allowed CORS: %d, %s", w.Code, w.Header().Get("Access-Control-Allow-Origin"))
	}
	disallowed := httptest.NewRequest("GET", "/api/v1/state", nil)
	disallowed.Header.Set("Origin", "https://evil.example")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, disallowed)
	if w.Code != 403 {
		t.Errorf("disallowed origin got status %d", w.Code)
	}
}
func TestRateLimitSeparatesAccounts(t *testing.T) {
	_, url := reminderTestServer(t)
	var replicas [2]server
	for i := range replicas {
		db, err := sql.Open("pgx", url)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		replicas[i].db = db
	}
	request := func(a *server, email string) int {
		r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
		r.RemoteAddr = "127.0.0.1:51234"
		w := httptest.NewRecorder()
		a.throttle(w, r, email)
		if w.Code == 429 && w.Header().Get("Retry-After") == "" {
			return -1
		}
		return w.Code
	}
	results := make(chan int, 20)
	for i := 0; i < cap(results); i++ {
		go func(i int) {
			results <- request(&replicas[i%2], []string{"somebody@example.com", " SOMEBODY@example.com "}[i%2])
		}(i)
	}
	counts := map[int]int{}
	for i := 0; i < cap(results); i++ {
		counts[<-results]++
	}
	if counts[200] != 12 || counts[429] != 8 {
		t.Fatal(counts)
	}
	if code := request(&replicas[1], "different@example.com"); code != 200 {
		t.Fatal(code)
	}
	db := replicas[0].db
	var n int
	if err := db.QueryRow("SELECT attempts FROM auth_limits WHERE bucket=$1", oauthHash("ip:127.0.0.1")).Scan(&n); err != nil || n != 13 {
		t.Fatal(err, n)
	}
	if _, err := db.Exec("UPDATE auth_limits SET attempts=1000 WHERE bucket=$1", oauthHash("ip:127.0.0.1")); err != nil {
		t.Fatal(err)
	}
	if code := request(&replicas[0], "third@example.com"); code != 429 {
		t.Fatal(code)
	}
	if _, err := db.Exec("UPDATE auth_limits SET expires_at=now()-interval '1 minute'"); err != nil {
		t.Fatal(err)
	}
	if code := request(&replicas[1], "somebody@example.com"); code != 200 {
		t.Fatal(code)
	}
	if err := db.QueryRow("SELECT count(*) FROM auth_limits").Scan(&n); err != nil || n != 2 {
		t.Fatal(err, n)
	}
	db.Close()
	if code := request(&replicas[0], "different@example.com"); code != 503 {
		t.Fatal(code)
	}
}
