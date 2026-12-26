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

func TestDailyBillTrialReservesOnceWithoutWriting(t *testing.T) {
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-26", Amount: 10e6}
	d.Preferences.MonthlyIncome, d.Preferences.Essentials, d.Preferences.PlanConfigured = 15e6, 4e6, true
	first := dailyReply(d, now)
	if first.report == nil || !strings.HasSuffix(first.Message, dailyBillPrompt) {
		t.Fatal(first.Message)
	}
	bill := float64(3e6)
	reply := dailyBillEstimate(d, now, false, false, &bill)
	if reply.report == nil || *reply.report.Amount != 500000 || len(reply.report.Rows) == 0 || reply.report.Rows[len(reply.report.Rows)-1].Amount != 3e6 || len(d.CashPlans) != 0 || strings.HasSuffix(reply.Message, dailyBillPrompt) {
		t.Fatal(reply.Message)
	}
}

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
	body, err := json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": true, "consent": true, "owner": owner.ID, "conversationId": "", "messages": []aiMessage{{"user", "Mỗi ngày tôi nên chi bao nhiêu?"}}})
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
	var result struct {
		ConversationID string
		Proposal       aiProposal
		Report         financeCard
	}
	if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	for _, answer := range []string{result.Proposal.Message, result.Report.Detail} {
		if !strings.Contains(answer, "chưa ghi") && !strings.Contains(answer, "ngoài sổ") {
			t.Fatalf("daily advice omitted unknown unlisted obligations: %s", out.Body.String())
		}
	}
	if strings.Contains(result.Report.Title, "tối đa") || result.Report.Amount == nil {
		t.Fatal(result.Report)
	}
	if result.ConversationID == "" {
		t.Fatal("missing saved chat")
	}
	for _, answer := range []string{"Chưa rõ", "Không còn"} {
		body, _ = json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": true, "consent": true, "owner": owner.ID, "conversationId": result.ConversationID, "messages": []aiMessage{{"user", answer}}})
		req = httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		out = httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, req)
		var next struct{ Report financeCard }
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &next) != nil || next.Report.Amount == nil || *next.Report.Amount != *result.Report.Amount || strings.HasSuffix(next.Report.Detail, dailyBillPrompt) != (answer == "Chưa rõ") {
			t.Fatal(answer, out.Body)
		}
		if answer == "Không còn" && (len(next.Report.Rows) == 0 || next.Report.Rows[len(next.Report.Rows)-1].Amount != 6e6) {
			t.Fatal(next.Report)
		}
	}
	result.ConversationID, err = a.saveChat(req.Context(), owner.ID, "", "", "Mỗi ngày tôi nên chi bao nhiêu?", aiProposal{Message: result.Proposal.Message, report: &result.Report}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": true, "consent": true, "owner": owner.ID, "conversationId": result.ConversationID, "messages": []aiMessage{{"user", "3 triệu"}}})
	req = httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	out = httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	var follow struct{ Report financeCard }
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &follow) != nil || follow.Report.Amount == nil || *follow.Report.Amount != float64(int(*result.Report.Amount)/2) {
		t.Fatal(out.Code, out.Body.String())
	}
	var unchanged bool
	if err := db.QueryRow("SELECT data=$1::jsonb FROM financial_states WHERE user_id=$2", raw, owner.ID).Scan(&unchanged); err != nil || !unchanged {
		t.Fatal("simulation changed ledger", err)
	}
}
