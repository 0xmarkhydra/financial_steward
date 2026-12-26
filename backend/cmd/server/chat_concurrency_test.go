package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Concurrent devices must not build a reply from a conversation that omits
// an earlier in-flight turn, then save the turns in completion order.
func TestConcurrentChatTurnsPreserveConversationContext(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"chat-concurrent@example.invalid","password":"test-only-password-123!"}`)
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
	thread, err := a.saveChat(t.Context(), owner.ID, "", "", "Bắt đầu cuộc trò chuyện", aiProposal{Message: "Xin chào"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	secondRequest := make(chan string, 1)
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		s := string(body)
		if strings.Contains(s, "Tin nhắn đầu tiên về chuyến du lịch") {
			close(firstEntered)
			<-releaseFirst
		} else if strings.Contains(s, "Tin nhắn tiếp theo về chuyến du lịch") {
			secondRequest <- s
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Đã hiểu\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}}]}`))}, nil
	})}
	result := make(chan string, 2)
	send := func(message string) {
		body, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "conversationId": thread, "messages": []aiMessage{{"user", message}}})
		request := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body)))
		w := httptest.NewRecorder()
		a.aiReminderProposal(w, request, session{user: owner})
		result <- fmt.Sprintf("%d %s", w.Code, w.Body.String())
	}
	go send("Tin nhắn đầu tiên về chuyến du lịch")
	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("first turn did not reach model")
	}
	go send("Tin nhắn tiếp theo về chuyến du lịch")
	var premature string
	select {
	case premature = <-secondRequest:
	case <-time.After(500 * time.Millisecond):
	}
	completed := 0
	if premature != "" {
		select {
		case got := <-result:
			if !strings.HasPrefix(got, "200 ") {
				t.Fatal(got)
			}
			completed++
		case <-time.After(5 * time.Second):
			close(releaseFirst)
			t.Fatal("second turn did not finish")
		}
	}
	close(releaseFirst)
	for i := completed; i < 2; i++ {
		select {
		case got := <-result:
			if !strings.HasPrefix(got, "200 ") {
				t.Fatal(got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("turn did not finish")
		}
	}
	if premature != "" && !strings.Contains(premature, "Tin nhắn đầu tiên về chuyến du lịch") {
		var history []byte
		if err := db.QueryRow("SELECT messages FROM ai_chats WHERE id=$1 AND user_id=$2", thread, owner.ID).Scan(&history); err != nil {
			t.Fatal(err)
		}
		first, second := strings.Index(string(history), "Tin nhắn đầu tiên về chuyến du lịch"), strings.Index(string(history), "Tin nhắn tiếp theo về chuyến du lịch")
		t.Fatalf("second request omitted first turn; stored second-before-first=%t", second >= 0 && first > second)
	}
}
