package main

import (
	"encoding/json"
	"testing"
)

func TestStateUpdatePreservesOmittedFinancialCollections(t *testing.T) {
	base, _ := reminderTestServer(t)
	status, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"collections-sync@example.invalid","password":"test-only-password-123!"}`)
	var token string
	if status != 201 || json.Unmarshal(registration["token"], &token) != nil {
		t.Fatalf("register: %d", status)
	}
	get := func() (json.RawMessage, map[string]json.RawMessage) {
		t.Helper()
		status, response := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
		if status != 200 {
			t.Fatalf("get: %d", status)
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal(response["data"], &data); err != nil {
			t.Fatal(err)
		}
		return response["revision"], data
	}
	put := func(rev json.RawMessage, data map[string]json.RawMessage) int {
		t.Helper()
		body, err := json.Marshal(map[string]any{"revision": rev, "data": data})
		if err != nil {
			t.Fatal(err)
		}
		status, _ := reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
		return status
	}
	rev, data := get()
	data["debts"] = json.RawMessage(`[{"id":"card","name":"Thẻ","kind":"card","original":2000000,"balance":2000000,"minimum":100000,"dueDay":10,"createdAt":"2026-01-01"}]`)
	data["rollovers"] = json.RawMessage(`[{"id":"r","debtId":"card","kind":"card","dueDate":"2026-12-15","amount":100000,"fee":1000,"funding":"own","status":"planned"}]`)
	data["phuongGroups"] = json.RawMessage(`[{"id":"g","name":"Dây A","role":"member","contribution":100000,"cycle":"daily","startDate":"2026-12-01","rounds":3,"status":"active"}]`)
	data["phuongEntries"] = json.RawMessage(`[{"id":"e","groupId":"g","date":"2026-12-01","round":1,"kind":"contribution","amount":100000}]`)
	if status := put(rev, data); status != 200 {
		t.Fatalf("initial save: %d", status)
	}
	rev, data = get()
	delete(data, "phuongGroups") // Existing entries still require their group during validation.
	delete(data, "rollovers")
	if status := put(rev, data); status != 200 {
		t.Fatalf("omitted collections: %d", status)
	}
	if status := put(rev, data); status != 409 {
		t.Fatalf("stale revision: %d", status)
	}
	rev, data = get()
	for _, key := range []string{"rollovers", "phuongGroups", "phuongEntries"} {
		var rows []json.RawMessage
		if err := json.Unmarshal(data[key], &rows); err != nil || len(rows) != 1 {
			t.Fatalf("%s lost: %s (%v)", key, data[key], err)
		}
	}
	data["phuongEntries"] = json.RawMessage(`null`)
	if status := put(rev, data); status != 200 {
		t.Fatalf("null entries: %d", status)
	}
	rev, data = get()
	var entries []json.RawMessage
	if err := json.Unmarshal(data["phuongEntries"], &entries); err != nil || len(entries) != 1 {
		t.Fatalf("null lost entries: %s (%v)", data["phuongEntries"], err)
	}
	data["phuongGroups"] = json.RawMessage(`[]`)
	if status := put(rev, data); status != 400 {
		t.Fatalf("orphaned entries should be rejected: %d", status)
	}
	data["phuongEntries"] = json.RawMessage(`[]`)
	data["rollovers"] = json.RawMessage(`[]`)
	if status := put(rev, data); status != 200 {
		t.Fatalf("explicit clears: %d", status)
	}
	_, data = get()
	for _, key := range []string{"rollovers", "phuongGroups", "phuongEntries"} {
		if raw := string(data[key]); raw != "" && raw != "[]" {
			t.Fatalf("%s not cleared: %s", key, raw)
		}
	}
}
