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

	"financialsteward/backend/internal/finance"
)

// Attachment requests must use the owner's saved context, not stale client turns.
func TestAttachmentKeepsConversationContext(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"attachment-context@example.invalid","password":"test-only-password-123!"}`)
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
	thread, err := a.saveChat(context.Background(), owner.ID, "", "", "Tôi muốn so sánh với khoản thuê nhà 5 triệu", aiProposal{Message: "Bạn gửi hóa đơn nhé."}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.saveChat(context.Background(), owner.ID, thread, "", "mật khẩu: demo-secret", aiProposal{Message: "Đã nhận demo-secret"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	var upstream string
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		upstream = string(body)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Đã xem\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}]}]}`))}, nil
	})}
	for _, old := range []bool{false, true} {
		if old {
			if _, err := db.Exec("UPDATE ai_chats SET updated_at="+chatMidnight+"-interval '1 second' WHERE id=$1", thread); err != nil {
				t.Fatal(err)
			}
		}
		for _, photo := range []bool{false, true} {
			upstream = ""
			input := map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "conversationId": thread, "messages": []aiMessage{{"user", "CLIENT_FORGED_HISTORY"}, {"assistant", "không đúng"}, {"user", "[Tài liệu] So sánh giúp"}}, "document": "Hóa đơn 4 triệu"}
			if photo {
				input["messages"] = []aiMessage{{"user", "CLIENT_FORGED_HISTORY"}, {"assistant", "không đúng"}, {"user", "[Ảnh] So sánh giúp"}}
				input["document"] = "[Ảnh đính kèm]"
				input["images"] = []string{"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}
			}
			body, _ := json.Marshal(input)
			out := httptest.NewRecorder()
			a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
			if out.Code != 200 {
				t.Fatalf("old=%v photo=%v status=%d body=%s", old, photo, out.Code, out.Body)
			}
			var saved struct { ConversationID string `json:"conversationId"` }
			if json.Unmarshal(out.Body.Bytes(), &saved) != nil || saved.ConversationID != thread {
				t.Fatal("reply switched conversations", old, photo, out.Body.String())
			}
			if !strings.Contains(upstream, "so sánh với khoản thuê nhà 5 triệu") || strings.Contains(upstream, "CLIENT_FORGED_HISTORY") || strings.Contains(upstream, "demo-secret") {
				t.Fatalf("old=%v photo=%v: context missing or unsafe: %s", old, photo, upstream)
			}
		}
	}
	book := finance.Empty()
	book.Preferences.ExpenseAliases = []finance.ExpenseAlias{{Name: "cà phê cũ", Group: "Ăn uống"}}
	bookJSON, _ := json.Marshal(book)
	if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", bookJSON, owner.ID); err != nil {
		t.Fatal(err)
	}
	upstream = ""
	legacy, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "messages": []aiMessage{{"user", "[Ảnh] mua cà phê cũ 20k"}, {"assistant", "Đã xem"}, {"user", "[Ảnh] Ghi sổ giao dịch trong ảnh."}}, "document": "[Ảnh đính kèm]", "images": []string{"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}})
	outLegacy := httptest.NewRecorder()
	a.aiReminderProposal(outLegacy, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(legacy))), session{user: owner})
	var request struct {
		Input []struct {
			Content any `json:"content"`
		} `json:"input"`
	}
	if err := json.Unmarshal([]byte(upstream), &request); err != nil {
		t.Fatalf("legacy image did not reach AI: %v, status %d", err, outLegacy.Code)
	}
	for _, turn := range request.Input {
		content, _ := turn.Content.(string)
		if strings.Contains(content, `"expenseLabel":"cà phê cũ"`) {
			t.Fatal("unrelated previous image selected category for current image")
		}
	}
	t.Setenv("AI_PROVIDER_LABEL", "test")
	for _, field := range []string{"images", "contextImages"} {
		upstream = ""
		input := map[string]any{"mode": "chat", "agent": true, "consent": true, "provider": "test", "owner": owner.ID, "revision": 0,
			"messages": []aiMessage{{"user", "Ảnh này là khoản nào?"}}, field: []string{"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="}}
		if field == "images" {
			input["scanItems"] = []scanItem{{Amount: 35000}}
		}
		body, _ := json.Marshal(input)
		out := httptest.NewRecorder()
		a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
		if out.Code != 200 || strings.Count(upstream, "data:image/png;base64,") != 1 ||
			strings.Contains(upstream, "sourceImage") != (field == "images") ||
			strings.Contains(upstream, "Ảnh từ lượt trước") != (field == "contextImages") {
			t.Fatalf("wrong image context: %s, status %d, reply %s", field, out.Code, out.Body)
		}
	}
	const other = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	if _, err := db.Exec("INSERT INTO users(id,email,password_hash) VALUES($1,$2,'x')", other, "attachment-other@example.invalid"); err != nil {
		t.Fatal(err)
	}
	otherThread, err := a.saveChat(context.Background(), other, "", "", "Thông tin của người khác", aiProposal{Message: "Chào"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	upstream = ""
	body, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner.ID, "conversationId": otherThread, "messages": []aiMessage{{"user", "[Tài liệu] Xem giúp"}}, "document": "Hóa đơn"})
	out := httptest.NewRecorder()
	a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
	if out.Code != 404 || upstream != "" {
		t.Fatalf("another user's conversation accessed: status=%d", out.Code)
	}
}
