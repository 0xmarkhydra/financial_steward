package main

import (
	"database/sql"
	"encoding/json"
	"testing"
)

func TestMobileRotation(t *testing.T) {
	base, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	call := func(status int, method, path, bearer, body string) map[string]json.RawMessage {
		got, v := reminderRequest(t, base, method, "/api/v1/"+path, bearer, body)
		if got != status {
			t.Fatalf("%s: %d want %d", path, got, status)
		}
		return v
	}
	field := func(data map[string]json.RawMessage, k string) string {
		var v string
		if err := json.Unmarshal(data[k], &v); err != nil || v == "" {
			t.Fatal(k)
		}
		return v
	}
	exec := func(q string) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	const creds = `{"email":"session@example.invalid","password":"Test-Only-Password-001","device":"iOS"}`
	first := call(201, "POST", "auth/register", "", creds)
	access := field(first, "token")
	refresh := func(status int, v map[string]json.RawMessage) map[string]json.RawMessage {
		return call(status, "POST", "auth/refresh", "", "{\"refreshToken\":"+string(v["refreshToken"])+"}")
	}
	call(200, "GET", "me", access, "")
	call(401, "GET", "me", field(first, "refreshToken"), "")
	var stable string
	if err := db.QueryRow(`SELECT token_hash FROM sessions WHERE access_expires_at BETWEEN now()+interval '14 minutes' AND now()+interval '15 minutes' AND expires_at>now()+interval '89 days'`).Scan(&stable); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE sessions SET access_expires_at=now()-interval '1 minute'")
	call(401, "GET", "me", access, "")
	retry := func(status int, v map[string]json.RawMessage, key string) map[string]json.RawMessage {
		body, _ := json.Marshal(map[string]any{"refreshToken": v["refreshToken"], "retryKey": key})
		return call(status, "POST", "auth/refresh", "", string(body))
	}
	const key = "009ecf3d-ce57-48a5-a614-61f73dcf5e51"
	retry(400, first, "invalid")
	next := retry(200, first, key)
	replayed := retry(200, first, key)
	for _, k := range []string{"token", "refreshToken"} {
		if field(next, k) != field(replayed, k) {
			t.Fatal("duplicate rotation")
		}
	}
	retry(401, first, "009ecf3d-ce57-48a5-a614-61f73dcf5e52")
	exec("UPDATE sessions SET access_expires_at=now()+interval '14 minutes'")
	retry(401, first, key)
	refresh(401, first)
	token := field(next, "token")
	call(200, "GET", "me", token, "")
	var exists bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM sessions WHERE token_hash=$1)", stable).Scan(&exists); err != nil || !exists {
		t.Fatal("session binding lost")
	}
	other := call(200, "POST", "auth/login", "", creds)
	devices := call(200, "GET", "auth/devices", token, "")
	var rows []struct {
		ID      string
		Current bool
	}
	if json.Unmarshal(devices["devices"], &rows) != nil || len(rows) != 2 || !rows[1].Current {
		t.Fatal("devices")
	}
	call(404, "DELETE", "auth/devices/"+rows[1].ID, token, "")
	call(200, "DELETE", "auth/devices/"+rows[0].ID, token, "")
	refresh(401, other)
	next = retry(200, next, key)
	retry(401, first, key)
	token = field(next, "token")
	call(200, "POST", "auth/logout", token, "")
	retry(401, replayed, key)
	refresh(401, next)
	expired := call(200, "POST", "auth/login", "", creds)
	exec("UPDATE sessions SET expires_at=now()-interval '1 minute'")
	refresh(401, expired)
	last := call(200, "POST", "auth/login", "", creds)
	current := field(retry(200, last, key), "token")
	legacy := call(200, "POST", "auth/login", "", `{"email":"session@example.invalid","password":"Test-Only-Password-001"}`)
	exec(`INSERT INTO mcp_oauth_clients VALUES ('client','test','[]')`)
	exec(`INSERT INTO mcp_oauth_codes SELECT 'code',id,'client','uri','challenge','read','resource',now()+interval '5 minutes' FROM users`)
	exec(`INSERT INTO mcp_oauth_tokens SELECT id,id,'client','access','refresh','read','resource',now()+interval '5 minutes' FROM users`)
	call(403, "POST", "auth/password", current, `{"password":"wrong","newPassword":"Test-Only-Password-002"}`)
	call(400, "POST", "auth/password", current, `{"password":"Test-Only-Password-001","newPassword":"short"}`)
	call(200, "GET", "me", current, "")
	call(200, "POST", "auth/password", current, `{"password":"Test-Only-Password-001","newPassword":"Test-Only-Password-002"}`)
	refresh(401, last)
	retry(401, last, key)
	call(401, "GET", "me", field(legacy, "token"), "")
	call(401, "POST", "auth/login", "", creds)
	fresh := call(200, "POST", "auth/login", "", `{"email":"session@example.invalid","password":"Test-Only-Password-002"}`)
	for i := 0; i < 9; i++ {
		call(403, "DELETE", "account", field(fresh, "token"), `{"password":"Test-Only-Password-001"}`)
	}
	call(429, "POST", "auth/password", field(fresh, "token"), `{"password":"wrong","newPassword":"Test-Only-Password-003"}`)
	call(200, "GET", "me", field(fresh, "token"), "")
	if err = db.QueryRow("SELECT EXISTS(SELECT FROM mcp_oauth_codes) OR EXISTS(SELECT FROM mcp_oauth_tokens)").Scan(&exists); err != nil || exists {
		t.Fatal("old grants survived password change", err)
	}
}
