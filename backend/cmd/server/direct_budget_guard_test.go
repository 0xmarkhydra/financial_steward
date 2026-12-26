package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

// A direct chat answer must not present a daily limit as safe while unpaid
// expenses outside the ledger have not been checked or disclosed as unknown.
func TestDirectDailyAdviceDisclosesUnknownUnlistedBills(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"direct-budget-guard@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if json.Unmarshal(registration["token"], &token) != nil || json.Unmarshal(registration["user"], &owner) != nil {
		t.Fatal("registration failed")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: time.Now().In(spendZone).Format(time.DateOnly), Amount: 10e6}
	d.Preferences.MonthlyIncome = 15e6
	d.Preferences.Essentials = 4e6
	d.Preferences.PlanConfigured = true
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
		t.Fatal(err)
	}
	a := &server{db: db, aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/responses", aiClient: &http.Client{}}
	body, err := json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": true, "consent": true, "owner": owner.ID, "messages": []aiMessage{{"user", "Mỗi ngày tôi nên chi bao nhiêu?"}}})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	out := httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	if out.Code != 200 {
		t.Fatalf("chat status %d: %s", out.Code, out.Body.String())
	}
	answer := strings.ToLower(out.Body.String())
	if !strings.Contains(answer, "chưa ghi") && !strings.Contains(answer, "ngoài sổ") {
		t.Fatalf("daily advice omitted unknown unlisted obligations: %s", out.Body.String())
	}
}
