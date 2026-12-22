package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestChatMessageIDsAreStableAndOwnerScoped(t *testing.T) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const other = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	for _, uid := range []string{owner, other} {
		if _, err := db.Exec("INSERT INTO users(id,email,password_hash) VALUES($1,$2,'x')", uid, uid+"@example.invalid"); err != nil {
			t.Fatal(err)
		}
	}
	a := server{db: db}
	thread, ack, err := a.saveChatWithID(context.Background(), owner, "", "", "same", aiProposal{Message: "ok"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// A lost response does not permit correlation by content: retry is a new turn.
	_, retryAck, err := a.saveChatWithID(context.Background(), owner, thread, "", "same", aiProposal{Message: "ok"}, time.Now())
	if err != nil || retryAck == ack || !validReminderUUID(retryAck) {
		t.Fatal("invalid retry ID", err, ack, retryAck)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := a.saveChat(context.Background(), owner, thread, "", "same", aiProposal{Message: "ok"}, time.Now())
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	read := func(uid string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/v1/ai/chats/"+thread+"?owner="+uid, nil)
		r.SetPathValue("id", thread)
		w := httptest.NewRecorder()
		a.chats(w, r, session{user: user{ID: uid}})
		return w
	}
	if w := read(other); w.Code != 404 {
		t.Fatalf("cross-account status %d", w.Code)
	}
	ids := map[string]bool{}
	for pass := 0; pass < 2; pass++ {
		w := read(owner)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		var result struct {
			Messages []struct {
				Role      string `json:"role"`
				MessageID string `json:"messageId"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, m := range result.Messages {
			if m.Role == "user" {
				if !validReminderUUID(m.MessageID) || seen[m.MessageID] {
					t.Fatalf("missing or duplicate ID %q", m.MessageID)
				}
				seen[m.MessageID] = true
			}
		}
		if len(seen) != 10 {
			t.Fatal(len(seen))
		}
		if !seen[ack] {
			t.Fatal("ack ID not in saved history", ack)
		}
		if !seen[retryAck] {
			t.Fatal("retry ack ID not in saved history", retryAck)
		}
		if pass == 1 {
			for id := range seen {
				if !ids[id] {
					t.Fatal("ID changed", id)
				}
			}
		}
		ids = seen
	}
	// Existing chats remain readable and do not acquire fabricated IDs.
	legacy := "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	if _, err := db.Exec(`INSERT INTO ai_chats(id,user_id,messages,updated_at) VALUES($1,$2,'[{"role":"user","content":"ảnh cũ"}]'::jsonb,now())`, legacy, owner); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/api/v1/ai/chats/"+legacy+"?owner="+owner, nil)
	r.SetPathValue("id", legacy)
	w := httptest.NewRecorder()
	a.chats(w, r, session{user: user{ID: owner}})
	var old struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &old); err != nil || w.Code != 200 || len(old.Messages) != 1 || old.Messages[0]["messageId"] != nil {
		t.Fatal("legacy history changed", w.Code, w.Body, err)
	}
}

func TestChatMessageIDAckMatchesSavedTurn(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"chat-id@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if err := json.Unmarshal(registered["user"], &owner); err != nil || owner.ID == "" {
		t.Fatal("register", err)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/responses"}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Đã xem\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}]}]}`))}, nil
	})}
	body, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "conversationId": "", "messages": []aiMessage{{"user", "[Ảnh] Xem giúp"}}, "document": "[Ảnh đính kèm]"})
	w := httptest.NewRecorder()
	a.aiReminderProposal(w, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var result struct {
		ConversationID string `json:"conversationId"`
		MessageID      string `json:"messageId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || !validReminderUUID(result.MessageID) {
		t.Fatal("missing ack", err, w.Body)
	}
	var raw []byte
	if err := db.QueryRow("SELECT messages FROM ai_chats WHERE id=$1 AND user_id=$2", result.ConversationID, owner.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var turns []struct {
		MessageID string `json:"messageId"`
	}
	if err := json.Unmarshal(raw, &turns); err != nil || len(turns) != 2 || turns[0].MessageID != result.MessageID {
		t.Fatal("ack mismatch", err, string(raw), result)
	}
}
