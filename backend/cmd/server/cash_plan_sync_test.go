package main

import (
	"encoding/json"
	"testing"
)

func TestOldClientStateUpdatePreservesCashPlans(t *testing.T) {
	base, _ := reminderTestServer(t)
	status, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"cash-plan-sync@example.invalid","password":"test-only-password-123!"}`)
	var token string
	if status != 201 || json.Unmarshal(registration["token"], &token) != nil {
		t.Fatalf("registration: %d %s", status, registration)
	}
	status, state := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
	if status != 200 {
		t.Fatalf("get state: %d", status)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(state["data"], &data); err != nil {
		t.Fatal(err)
	}
	data["cashPlans"] = json.RawMessage(`[{"id":"rent","title":"Tiền nhà","direction":"out","amount":3000000,"dueDate":"2026-12-25","status":"planned","note":""}]`)
	put := func(revision json.RawMessage, book map[string]json.RawMessage) int {
		t.Helper()
		body, err := json.Marshal(map[string]any{"revision": revision, "data": book})
		if err != nil {
			t.Fatal(err)
		}
		code, _ := reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
		return code
	}
	get := func() (json.RawMessage, map[string]json.RawMessage) {
		t.Helper()
		code, got := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
		if code != 200 {
			t.Fatalf("get state: %d", code)
		}
		var book map[string]json.RawMessage
		if err := json.Unmarshal(got["data"], &book); err != nil {
			t.Fatal(err)
		}
		return got["revision"], book
	}
	if code := put(state["revision"], data); code != 200 {
		t.Fatalf("initial save: %d", code)
	}
	revision, data := get()
	delete(data, "cashPlans")
	if code := put(revision, data); code != 200 {
		t.Fatalf("old client save: %d", code)
	}
	if code := put(revision, data); code != 409 {
		t.Fatalf("stale save: got %d, want 409", code)
	}
	revision, data = get()
	var plans []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data["cashPlans"], &plans); err != nil || len(plans) != 1 || plans[0].ID != "rent" {
		t.Fatalf("old client lost cash plan: %s (%v)", data["cashPlans"], err)
	}
	data["cashPlans"] = json.RawMessage(`[]`)
	if code := put(revision, data); code != 200 {
		t.Fatalf("explicit clear: %d", code)
	}
	_, data = get()
	if got := string(data["cashPlans"]); got != "" && got != "[]" {
		t.Fatalf("explicit clear retained plans: %s", got)
	}
}
