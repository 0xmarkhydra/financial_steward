package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// Old clients can edit unrelated state without dropping a server-owned schedule.
func TestStateUpdatePreservesDebtDueDayHistory(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status, result := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"debt-sync@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var user struct {
		ID string `json:"id"`
	}
	if status != http.StatusCreated || json.Unmarshal(result["token"], &token) != nil || json.Unmarshal(result["user"], &user) != nil {
		t.Fatal("register", status)
	}
	_, err = db.Exec(`UPDATE financial_states SET data=jsonb_set(data, '{debts}', $1::jsonb) WHERE user_id=$2`, `[{"id":"loan","name":"Loan","kind":"installment","original":30000000,"balance":30000000,"minimum":1000000,"dueDay":1,"repaymentType":"installment","createdAt":"2026-11-01","dueDayHistory":[{"fromMonth":"2026-11","day":21},{"fromMonth":"2027-01","day":1}]}]`, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	status, state := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
	if status != 200 {
		t.Fatal("get", status)
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(state["data"], &data); err != nil {
		t.Fatal(err)
	}
	// Simulate an old client that has no knowledge of the schedule history.
	data["debts"] = json.RawMessage(`[{"id":"loan","name":"Renamed","kind":"installment","original":30000000,"balance":30000000,"minimum":1000000,"dueDay":1,"repaymentType":"installment","createdAt":"2026-11-01"}]`)
	body, err := json.Marshal(map[string]any{"revision": state["revision"], "data": data})
	if err != nil {
		t.Fatal(err)
	}
	status, result = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
	if status != 200 {
		t.Fatalf("put: %d %s", status, result)
	}
	var raw []byte
	if err := db.QueryRow(`SELECT data FROM financial_states WHERE user_id=$1`, user.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Debts []struct {
			Name    string `json:"name"`
			History []struct {
				Month string `json:"fromMonth"`
				Day   int    `json:"day"`
			} `json:"dueDayHistory"`
		} `json:"debts"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Debts) != 1 || got.Debts[0].Name != "Renamed" || len(got.Debts[0].History) != 2 || got.Debts[0].History[0].Day != 21 || got.Debts[0].History[1].Month != "2027-01" || got.Debts[0].History[1].Day != 1 {
		t.Fatal(fmt.Sprintf("history lost on old-client sync: %s", raw))
	}
	status, state = reminderRequest(t, base, "GET", "/api/v1/state", token, "")
	if status != 200 || json.Unmarshal(state["data"], &data) != nil {
		t.Fatal("get", status)
	}
	var debts []map[string]json.RawMessage
	if json.Unmarshal(data["debts"], &debts) != nil {
		t.Fatal("debts")
	}
	for _, change := range []struct{ field, value string }{{"dueDay", "21"}, {"dueDayHistory", `[]`}} {
		clone := make(map[string]json.RawMessage)
		for k, v := range debts[0] {
			clone[k] = v
		}
		clone[change.field] = json.RawMessage(change.value)
		data["debts"], _ = json.Marshal([]map[string]json.RawMessage{clone})
		body, _ = json.Marshal(map[string]any{"revision": state["revision"], "data": data})
		status, _ = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
		if status != 400 {
			t.Fatalf("mutating %s: got %d", change.field, status)
		}
	}
}

func TestStateUpdateDoesNotClearDebtReconciliations(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	status, result := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"debt-reconcile-sync@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var user struct {
		ID string `json:"id"`
	}
	if status != 201 || json.Unmarshal(result["token"], &token) != nil || json.Unmarshal(result["user"], &user) != nil {
		t.Fatal("register", status)
	}
	_, err = db.Exec(`UPDATE financial_states SET data=jsonb_set(jsonb_set(data, '{debts}', $1::jsonb), '{debtReconciliations}', $2::jsonb) WHERE user_id=$3`, `[{"id":"d","name":"Loan","kind":"bank","original":30000000,"balance":29501270,"minimum":1000000,"dueDay":1,"repaymentType":"installment","createdAt":"2026-11-01"}]`, `[{"id":"r","debtId":"d","asOf":"2026-12-23","before":30000000,"after":29501270,"source":"bank statement"}]`, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	status, state := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
	if status != 200 {
		t.Fatal("get", status, state)
	}
	var data map[string]json.RawMessage
	if json.Unmarshal(state["data"], &data) != nil {
		t.Fatal("data")
	}
	for _, value := range []string{"[]", "null"} {
		data["debtReconciliations"] = json.RawMessage(value)
		body, _ := json.Marshal(map[string]any{"revision": state["revision"], "data": data})
		status, _ = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
		if status != 400 {
			t.Fatalf("clear reconciliation %s: %d", value, status)
		}
	}
	delete(data, "debtReconciliations")
	body, _ := json.Marshal(map[string]any{"revision": state["revision"], "data": data})
	status, result = reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body))
	if status != 200 {
		t.Fatalf("old client save: %d %s", status, result)
	}
	var raw []byte
	if err := db.QueryRow(`SELECT data FROM financial_states WHERE user_id=$1`, user.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Rows []json.RawMessage `json:"debtReconciliations"`
	}
	if json.Unmarshal(raw, &got) != nil || len(got.Rows) != 1 {
		t.Fatalf("adjustment lost: %s", raw)
	}
}
