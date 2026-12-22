package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamMessageIDAcknowledgesOnlySavedTurn(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"stream-id@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if err := json.Unmarshal(registration["user"], &owner); err != nil || owner.ID == "" {
		t.Fatal("registration", err)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/chat/completions"}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"content\":\"Xin chào\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))}, nil
	})}
	request := func(conversation bool) map[string]any {
		t.Helper()
		body := map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "messages": []aiMessage{{"user", "Xin chào Cú"}}}
		if conversation {
			body["conversationId"] = ""
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(raw)))
		r.Header.Set("Accept", "application/x-ndjson")
		w := httptest.NewRecorder()
		a.aiReminderProposal(w, r, session{user: owner})
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/x-ndjson") {
			t.Fatalf("stream: %d %s", w.Code, w.Body.String())
		}
		var result map[string]any
		for _, line := range strings.Split(strings.TrimSpace(w.Body.String()), "\n") {
			var event map[string]any
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatalf("invalid event %q: %v", line, err)
			}
			if _, ok := event["proposal"]; ok {
				result = event
			}
		}
		if result == nil {
			t.Fatalf("missing final response: %s", w.Body.String())
		}
		return result
	}
	result := request(true)
	id, _ := result["messageId"].(string)
	thread, _ := result["conversationId"].(string)
	if !validReminderUUID(id) || !validReminderUUID(thread) {
		t.Fatalf("missing ack: %#v", result)
	}
	var raw []byte
	if err := db.QueryRow("SELECT messages FROM ai_chats WHERE id=$1 AND user_id=$2", thread, owner.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var turns []struct {
		MessageID string `json:"messageId"`
	}
	if err := json.Unmarshal(raw, &turns); err != nil || len(turns) != 2 || turns[0].MessageID != id {
		t.Fatalf("ack mismatch: %s (%v)", raw, err)
	}
	legacy := request(false)
	if _, ok := legacy["messageId"]; ok {
		t.Fatalf("legacy request unexpectedly acknowledged a saved turn: %#v", legacy)
	}
	if _, err := db.Exec(`ALTER TABLE ai_chats ADD CONSTRAINT test_reject_new_chats CHECK (false) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	failed := request(true)
	if failed["historySaved"] != false || failed["messageId"] != nil || failed["conversationId"] != nil {
		t.Fatalf("failed save acknowledged: %#v", failed)
	}
}
