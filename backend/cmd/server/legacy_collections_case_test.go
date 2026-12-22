package main

import (
	"encoding/json"
	"testing"
)

func TestStateUpdateCaseVariantClearsAndRejectsConflictingKeys(t *testing.T) {
	base, _ := reminderTestServer(t)
	status, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"collections-case@example.invalid","password":"test-only-password-123!"}`)
	var token string
	if status != 201 || json.Unmarshal(registration["token"], &token) != nil {
		t.Fatalf("register: %d", status)
	}
	get := func() (json.RawMessage, map[string]json.RawMessage) {
		t.Helper()
		code, response := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
		var data map[string]json.RawMessage
		if code != 200 || json.Unmarshal(response["data"], &data) != nil {
			t.Fatalf("get: %d", code)
		}
		return response["revision"], data
	}
	put := func(rev json.RawMessage, data map[string]json.RawMessage) int {
		t.Helper()
		body, err := json.Marshal(map[string]any{"revision": rev, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		code, _ := reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
		return code
	}
	rev, data := get()
	data["debts"] = json.RawMessage(`[{"id":"card","name":"Thẻ","kind":"card","original":2000000,"balance":2000000,"minimum":100000,"dueDay":10,"createdAt":"2026-01-01"}]`)
	data["rollovers"] = json.RawMessage(`[{"id":"r","debtId":"card","kind":"card","dueDate":"2026-12-15","amount":100000,"fee":1000,"funding":"own","status":"planned"}]`)
	if code := put(rev, data); code != 200 {
		t.Fatalf("initial: %d", code)
	}
	rev, data = get()
	data["Rollovers"] = json.RawMessage(`[]`)
	if code := put(rev, data); code != 400 {
		t.Fatalf("conflicting names: got %d, want 400", code)
	}
	delete(data, "rollovers")
	data["Rollovers"] = json.RawMessage(`null`)
	if code := put(rev, data); code != 200 {
		t.Fatalf("case variant null: %d", code)
	}
	rev, data = get()
	var saved []json.RawMessage
	if err := json.Unmarshal(data["rollovers"], &saved); err != nil || len(saved) != 1 {
		t.Fatalf("case variant null lost records: %s (%v)", data["rollovers"], err)
	}
	delete(data, "rollovers")
	data["Rollovers"] = json.RawMessage(`[]`)
	if code := put(rev, data); code != 200 {
		t.Fatalf("case variant clear: %d", code)
	}
	_, data = get()
	if got := string(data["rollovers"]); got != "" && got != "[]" {
		t.Fatalf("case variant failed to clear: %s", got)
	}
}
