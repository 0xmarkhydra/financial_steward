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

func TestMessageContextLimit(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ctx        *messageContext
		doc        bool
		tool, want string
	}{
		{"image", &messageContext{Kind: "image"}, true, "", "[Ảnh] "},
		{"document", &messageContext{Kind: "document"}, true, "", "[Tài liệu] "},
		{"date", &messageContext{Kind: "date", Date: "2026-12-15"}, false, "", "Ghi giao dịch ngày 2026-12-15: "},
		{"tool", &messageContext{Kind: "tool"}, false, "record_transaction", "Ghi thu chi: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix, ok := messageContextPrefix(tc.ctx, tc.doc, tc.tool)
			if !ok || prefix != tc.want {
				t.Fatal(prefix, ok)
			}
			m := []aiMessage{{Role: "user", Content: prefix + strings.Repeat("ắ", 5000)}}
			if !validAIConversationPrefix(m, prefix) {
				t.Fatal("5000 user characters rejected")
			}
			m[0].Content += "ắ"
			if validAIConversationPrefix(m, prefix) {
				t.Fatal("5001 user characters accepted")
			}
		})
	}
	for _, tc := range []struct {
		c    *messageContext
		doc  bool
		tool string
	}{
		{&messageContext{Kind: "date", Date: "2026-02-30"}, false, ""},
		{&messageContext{Kind: "image"}, false, ""},
		{&messageContext{Kind: "tool"}, false, "unknown"},
	} {
		if _, ok := messageContextPrefix(tc.c, tc.doc, tc.tool); ok {
			t.Fatal("invalid context accepted", tc)
		}
	}
	legacy := []aiMessage{{Role: "user", Content: "Ghi giao dịch ngày 2026-12-15: " + strings.Repeat("ắ", 5000)}}
	if validAIConversation(legacy) {
		t.Fatal("legacy request limit changed")
	}
	if validAIConversationPrefix([]aiMessage{{Role: "user", Content: "different"}}, "[Ảnh] ") {
		t.Fatal("mismatched prefix accepted")
	}
	turns := []aiMessage{{Role: "user", Content: strings.Repeat("ắ", 4999)}, {Role: "assistant", Content: "x"}, {Role: "user", Content: "[Ảnh] " + strings.Repeat("ắ", 5000)}}
	if !validAIConversationPrefix(turns, "[Ảnh] ") {
		t.Fatal("10000 user and assistant characters rejected")
	}
	turns[0].Content += "ắ"
	if validAIConversationPrefix(turns, "[Ảnh] ") {
		t.Fatal("over 10000 total characters accepted")
	}
}

func TestMessageContextRequest(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"message-limit@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if err := json.Unmarshal(registered["user"], &owner); err != nil || owner.ID == "" {
		t.Fatal(err)
	}
	// The model is simulated; no external request is made.
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/responses"}
	var upstream string
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		upstream = string(body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Đã xem\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}]}]}`))}, nil
	})}
	for _, tc := range []struct {
		ctx              messageContext
		prefix, document string
		images           []string
	}{
		{messageContext{Kind: "date", Date: "2026-12-15"}, "Ghi giao dịch ngày 2026-12-15: ", "", nil},
		{messageContext{Kind: "document"}, "[Tài liệu] ", "hóa đơn", nil},
		{messageContext{Kind: "image"}, "[Ảnh] ", "[Ảnh đính kèm]", []string{"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}},
	} {
		for _, n := range []int{5000, 5001} {
			upstream = ""
			body, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "messages": []aiMessage{{Role: "user", Content: tc.prefix + strings.Repeat("ắ", n)}}, "document": tc.document, "images": tc.images, "messageContext": tc.ctx})
			out := httptest.NewRecorder()
			a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
			if n == 5001 && out.Code != 400 {
				t.Fatalf("%v: 5001 status %d", tc.ctx, out.Code)
			}
			if n == 5000 && (out.Code != 200 || !strings.Contains(upstream, tc.prefix)) {
				t.Fatalf("%v: 5000 status %d: %s", tc.ctx, out.Code, out.Body)
			}
		}
	}
	for _, input := range []map[string]any{
		{"messageContext": messageContext{Kind: "date", Date: "2026-02-30"}, "messages": []aiMessage{{Role: "user", Content: "Ghi giao dịch ngày 2026-02-30: " + strings.Repeat("ắ", 5000)}}},
		{"messageContext": messageContext{Kind: "date", Date: "2026-12-15"}, "messages": []aiMessage{{Role: "user", Content: "khác " + strings.Repeat("ắ", 5000)}}},
		{"messages": []aiMessage{{Role: "user", Content: "Ghi giao dịch ngày 2026-12-15: " + strings.Repeat("ắ", 5000)}}},
	} {
		input["mode"] = "chat"
		input["consent"] = true
		input["owner"] = owner.ID
		body, _ := json.Marshal(input)
		out := httptest.NewRecorder()
		upstream = ""
		a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
		if out.Code != 400 || upstream != "" {
			t.Fatalf("invalid or legacy oversized request: status %d", out.Code)
		}
	}
	text := strings.Repeat("ắ", 5000)
	first, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "conversationId": "", "messages": []aiMessage{{Role: "user", Content: "Ghi giao dịch ngày 2026-12-15: " + text}}, "messageContext": messageContext{Kind: "date", Date: "2026-12-15"}})
	out := httptest.NewRecorder()
	a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(first))), session{user: owner})
	var saved struct {
		Conversation string `json:"conversationId"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &saved); err != nil || out.Code != 200 || saved.Conversation == "" {
		t.Fatalf("save long turn: %d %s %v", out.Code, out.Body, err)
	}
	second, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "conversationId": saved.Conversation, "messages": []aiMessage{{Role: "user", Content: text}, {Role: "assistant", Content: "Đã xem"}, {Role: "user", Content: "Nói tiếp"}}})
	out = httptest.NewRecorder()
	upstream = ""
	a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(second))), session{user: owner})
	if out.Code != 200 || !strings.Contains(upstream, "Ghi giao dịch ngày 2026-12-15") {
		t.Fatalf("continued context missing: %d %s", out.Code, out.Body)
	}
}
