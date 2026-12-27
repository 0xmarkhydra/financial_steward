package main

import (
	"database/sql"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestBackupMovesEverythingToAnotherAccount(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	register := func(email string) (token, owner string) {
		status, result := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"`+email+`","password":"test-only-password-123!"}`)
		var user struct {
			ID string `json:"id"`
		}
		if status != 201 || json.Unmarshal(result["token"], &token) != nil || json.Unmarshal(result["user"], &user) != nil {
			t.Fatal("register", status)
		}
		return token, user.ID
	}
	from, fromID := register("backup-from@example.invalid")
	to, toID := register("backup-to@example.invalid")
	// Categories and schedule history are server managed: PUT /state would refuse them.
	book := `{"version":1,"debts":[{"id":"loan","name":"Loan","kind":"installment","original":30000000,"balance":30000000,"minimum":1000000,"dueDay":1,"repaymentType":"installment","createdAt":"2026-11-01","dueDayHistory":[{"fromMonth":"2026-11","day":21},{"fromMonth":"2027-01","day":1}]}],
		"transactions":[{"id":"meal","type":"expense","amount":85000,"category":"Ăn uống","date":"2026-12-01","note":""}],"payments":[],"budgets":[],
		"preferences":{"monthlyIncome":0,"essentials":0,"reserve":0,"strategy":"avalanche","categories":[{"id":"cat-1","kind":"expense","name":"Trà sữa"}]}}`
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"UPDATE financial_states SET data=$1 WHERE user_id=$2", []any{book, fromID}},
		{"INSERT INTO reminders(id,user_id,title,due_at,time_zone,monthly) VALUES('11111111-1111-4111-8111-111111111111',$1,'Đóng tiền nhà','2027-01-05T02:00:00Z','Asia/Ho_Chi_Minh',true)", []any{fromID}},
		{`INSERT INTO ai_chats(id,user_id,messages,updated_at) VALUES('22222222-2222-4222-8222-222222222222',$1,'[{"role":"user","content":"ăn trưa 85k","messageId":"m"},{"role":"assistant","content":"Đã ghi","pendingKey":"private-key"}]','2026-12-01T03:00:00Z')`, []any{fromID}},
	} {
		if _, err = db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	export := func(token string) map[string]json.RawMessage {
		t.Helper()
		status, out := reminderRequest(t, base, "GET", "/api/v1/backup", token, "")
		if status != 200 {
			t.Fatal("export", status, out)
		}
		return out
	}
	post := func(token, owner string, file any) (int, map[string]json.RawMessage) {
		t.Helper()
		_, state := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
		body, err := json.Marshal(map[string]any{"owner": owner, "revision": state["revision"], "backup": file})
		if err != nil {
			t.Fatal(err)
		}
		return reminderRequest(t, base, "POST", "/api/v1/backup", token, string(body))
	}
	file := export(from)
	whole, _ := json.Marshal(file)
	for _, private := range []string{"private-key", "backup-from@", fromID} {
		if strings.Contains(string(whole), private) {
			t.Fatal("export leaks", private)
		}
	}
	for i, added := range []string{"1", "0"} { // The second import must not duplicate anything.
		status, out := post(to, toID, file)
		if status != 200 || string(out["reminders"]) != added || string(out["chats"]) != added {
			t.Fatalf("import %d: %d %s", i, status, out)
		}
	}
	moved := export(to)
	var a, b any
	if json.Unmarshal(file["finance"], &a) != nil || json.Unmarshal(moved["finance"], &b) != nil {
		t.Fatal("finance")
	}
	want, got := a.(map[string]any), b.(map[string]any)
	if !reflect.DeepEqual(want["transactions"], got["transactions"]) || !reflect.DeepEqual(want["preferences"].(map[string]any)["categories"], got["preferences"].(map[string]any)["categories"]) ||
		!strings.Contains(string(moved["finance"]), `"dueDayHistory"`) {
		t.Fatalf("book changed\n%s\n%s", file["finance"], moved["finance"])
	}
	if !strings.Contains(string(moved["reminders"]), "Đóng tiền nhà") || !strings.Contains(string(moved["chats"]), "ăn trưa 85k") {
		t.Fatal("reminders or chats missing", string(moved["reminders"]), string(moved["chats"]))
	}
	// Importing into the source account keeps its own rows.
	if status, out := post(from, fromID, file); status != 200 || string(out["reminders"]) != "0" || string(out["chats"]) != "0" {
		t.Fatalf("self import: %d %s", status, out)
	}

	before := export(to)["finance"]
	with := func(key, value string) map[string]json.RawMessage {
		out := map[string]json.RawMessage{}
		for k, v := range file {
			out[k] = v
		}
		out[key] = json.RawMessage(value)
		return out
	}
	for name, bad := range map[string]any{
		"format": with("format", `"other"`), "version": with("version", "9"), "finance": with("finance", `{"version":1}`),
		"field": with("extra", "1"), "role": with("chats", `[{"id":"x","updatedAt":"2026-12-01T03:00:00Z","messages":[{"role":"system","content":"x"}]}]`),
		"reminder": with("reminders", `[{"id":"x","title":"","dueAt":"2027-01-05T02:00:00Z","timeZone":"UTC"}]`),
	} {
		if status, _ := post(to, toID, bad); status != 400 {
			t.Fatal(name, status)
		}
	}
	if status, _ := post(to, fromID, file); status != 409 {
		t.Fatal("owner", status)
	}
	stale, _ := json.Marshal(map[string]any{"owner": toID, "revision": 0, "backup": file})
	if status, _ := reminderRequest(t, base, "POST", "/api/v1/backup", to, string(stale)); status != 409 {
		t.Fatal("stale", status)
	}
	if string(export(to)["finance"]) != string(before) {
		t.Fatal("rejected import changed the book")
	}
	// The older web file has no reminders or chats; null cashOpening means none.
	old := map[string]any{"format": backupFormat, "version": 2, "finance": json.RawMessage(strings.Replace(book, `{"version":1,`, `{"version":1,"cashOpening":null,"receivables":[],`, 1))}
	if status, out := post(to, toID, old); status != 200 {
		t.Fatal("version 2", status, out)
	}
	if status, _ := reminderRequest(t, base, "GET", "/api/v1/backup", "", ""); status != 401 {
		t.Fatal("anonymous", status)
	}
}
