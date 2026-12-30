package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// A dropped model reply is retried, a lasting failure says that nothing was
// posted, and one request with several entries carries on after the first.
func TestAgentRetriesAndContinues(t *testing.T) {
	a, owner := scanLoanServer(t)
	a.aiEndpoint = "https://example.invalid/chat/completions"
	entry := aiCall{Name: "record_transaction", Arguments: `{"amount":35000,"type":"expense","category":"Ăn uống > Cafe","date":"2025-12-29","moreToDo":true}`}
	const broken = "data: {\"choices\":[{\"delta\":{\"content\":\"Mình đang\"}}]}\n\n"
	type reply struct {
		Proposal aiProposal
		Next     string
	}
	ask := func(bodies ...string) (reply, string, int) {
		t.Helper()
		calls := 0
		a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			body := bodies[min(calls, len(bodies)-1)]
			calls++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		raw, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "revision": 0, "conversationId": "",
			"messages": []aiMessage{{"user", "cà phê 35k hôm 29/12, rồi cho An vay 2 triệu"}}})
		req := httptest.NewRequest("POST", "/api/v1/ai/chat?turn=long", bytes.NewReader(raw))
		req.Header.Set("Accept", "application/x-ndjson")
		out := httptest.NewRecorder()
		a.aiReminderProposal(out, req, session{user: owner})
		lines := bytes.Split(bytes.TrimSpace(out.Body.Bytes()), []byte("\n"))
		var got reply
		if json.Unmarshal(lines[len(lines)-1], &got) != nil {
			t.Fatalf("no final answer: %s", out.Body)
		}
		return got, out.Body.String(), calls
	}
	got, _, calls := ask(broken, streamCalls(entry))
	act := got.Proposal.Action
	if calls != 2 || act == nil || act.Args["moreToDo"] != nil || got.Next != continueWork || !slices.Contains(got.Proposal.Suggestions, continueWork) {
		t.Fatal("did not recover and continue", calls, got)
	}
	got, body, calls := ask(broken)
	if calls != 2 || got.Proposal.Action != nil || got.Proposal.Message != aiUnavailable || got.Next != "" || strings.Contains(body, `"error"`) || !strings.Contains(body, `"messageId"`) {
		t.Fatal("failure left the user guessing", calls, body)
	}
	var used int
	if err := a.db.QueryRow("SELECT COALESCE(sum(requests),0) FROM ai_request_quota WHERE user_id=$1", owner.ID).Scan(&used); err != nil || used != 1 {
		t.Fatal("failed turn was charged", used, err)
	}
}
