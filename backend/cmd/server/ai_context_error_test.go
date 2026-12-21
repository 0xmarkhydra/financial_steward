package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestContextLengthErrorIsDistinctAndSafe(t *testing.T) {
	for _, tc := range []struct {
		name, body          string
		status              int
		stream, wantContext bool
	}{
		{"http", `{"error":{"code":"context_length_exceeded","message":"private secret"}}`, 400, false, true},
		{"http-stream", `{"error":{"code":"context_length_exceeded","message":"private secret"}}`, 400, true, true},
		{"sse", "data: {\"error\":{\"code\":\"context_length_exceeded\",\"message\":\"private secret\"}}\n\n", 200, true, true},
		{"other", `{"error":{"code":"invalid_api_key","message":"context_length_exceeded private secret"}}`, 400, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}
			var emit func(string) error
			if tc.stream {
				emit = func(string) error { t.Error("unexpected visible data"); return nil }
			}
			_, err := aiConversation(context.Background(), client, "https://example.invalid/chat/completions", "key", "model", []aiMessage{{Role: "user", Content: "Hi"}}, emit, "", nil)
			if err == nil || (err.Error() == "AI context too long") != tc.wantContext || strings.Contains(err.Error(), "private secret") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestContextLengthFailurePreservesHistoryAndLedger(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"context-error@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if err := json.Unmarshal(registered["user"], &owner); err != nil || owner.ID == "" {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/chat/completions"}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"context_length_exceeded","message":"private secret"}}`)), Header: make(http.Header)}, nil
	})}
	thread, err := a.saveChat(context.Background(), owner.ID, "", "", "Thông tin cũ", aiProposal{Message: "Đã hiểu"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var history, book string
	if err = db.QueryRow("SELECT messages::text FROM ai_chats WHERE id=$1", thread).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT data::text FROM financial_states WHERE user_id=$1", owner.ID).Scan(&book); err != nil {
		t.Fatal(err)
	}
	for _, stream := range []bool{false, true} {
		input, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": thread, "messages": []aiMessage{{Role: "user", Content: "Hãy ghi khoản mua sách"}}})
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(input)))
		if stream {
			req.Header.Set("Accept", "application/x-ndjson")
		}
		out := httptest.NewRecorder()
		a.aiReminderProposal(out, req, session{user: owner})
		if out.Code != 422 || !strings.Contains(out.Body.String(), "context_length_exceeded") || strings.Contains(out.Body.String(), "private secret") {
			t.Fatalf("stream=%v status=%d body=%s", stream, out.Code, out.Body.String())
		}
		var newHistory, newBook string
		if err = db.QueryRow("SELECT messages::text FROM ai_chats WHERE id=$1", thread).Scan(&newHistory); err != nil {
			t.Fatal(err)
		}
		if err = db.QueryRow("SELECT data::text FROM financial_states WHERE user_id=$1", owner.ID).Scan(&newBook); err != nil {
			t.Fatal(err)
		}
		if newHistory != history || newBook != book {
			t.Fatal("history or ledger changed on failed model call")
		}
	}
	calls := 0
	a.aiClient = &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"type\":\"function\",\"function\":{\"name\":\"list_financial_records\",\"arguments\":\"{\\\"kind\\\":\\\"transaction\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"context_length_exceeded","message":"private secret"}}`)), Header: make(http.Header)}, nil
	})}
	input, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "toolEvents": true, "consent": true, "owner": owner.ID, "conversationId": thread, "messages": []aiMessage{{Role: "user", Content: "Phân tích tình hình của tôi"}}})
	req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(input)))
	req.Header.Set("Accept", "application/x-ndjson")
	out := httptest.NewRecorder()
	a.aiReminderProposal(out, req, session{user: owner})
	if calls != 2 || out.Code != 200 || !strings.Contains(out.Body.String(), `"error":"context_length_exceeded"`) || strings.Contains(out.Body.String(), "private secret") {
		t.Fatalf("after tool: calls=%d status=%d body=%s", calls, out.Code, out.Body.String())
	}
	var newHistory, newBook string
	if err = db.QueryRow("SELECT messages::text FROM ai_chats WHERE id=$1", thread).Scan(&newHistory); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow("SELECT data::text FROM financial_states WHERE user_id=$1", owner.ID).Scan(&newBook); err != nil {
		t.Fatal(err)
	}
	if newHistory != history || newBook != book {
		t.Fatal("history or ledger changed after read tool and failed model call")
	}
}
