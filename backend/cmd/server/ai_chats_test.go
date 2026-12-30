package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatSensitiveInput(t *testing.T) {
	a := server{aiClient: http.DefaultClient, aiEndpoint: "https://example.invalid", aiModel: "test", aiKey: "test"}
	for _, field := range []string{"messages", "document", "checkIn"} {
		for _, value := range []string{"Mã xác minh email: cu-abcdef0123456789abcdef0123456789", "abcdef0123456789abcdef0123456789", "Mã xác minh: 123456", "Mã đăng nhập của bạn là 123 456", "Mã bảo mật: 9876", "Mã OTP của bạn là 123456", "Mã PIN: 9876", "CVV 123", "mật khẩu: demo-value", "api_key=demo-value", "Số thẻ: 0000000000000000", "0000 1111 2222 3333"} {
			in := map[string]any{"consent": true, "owner": "test", "mode": "chat", "conversationId": "", "messages": []aiMessage{{"user", "Xem giúp"}}}
			if field == "messages" {
				in[field] = []aiMessage{{"user", value}}
			} else {
				in[field] = value
			}
			body, _ := json.Marshal(in)
			w := httptest.NewRecorder()
			a.aiReminderProposal(w, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: user{ID: "test"}})
			if w.Code != 200 || !strings.Contains(w.Body.String(), "chưa gửi") || strings.Contains(w.Body.String(), value) {
				t.Fatal(field, w.Code)
			}
		}
	}
	for _, q := range []string{"OTP là gì?", "Mã xác minh gửi đi đâu?", "Mã giao dịch: abcdef0123456789abcdef0123456789", "Quên mật khẩu", "số thẻ **** 1234", "thay pin 500k", "Hotpot 220k"} {
		if disclosedSecret.MatchString(q) {
			t.Fatal(q)
		}
	}
}

func TestContinuedChatKeepsEarlierRelevantDetails(t *testing.T) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	if _, err = db.Exec("INSERT INTO users(id,email,password_hash) VALUES($1,$2,'x')", owner, "memory@example.invalid"); err != nil {
		t.Fatal(err)
	}
	a := server{db: db}
	ctx := context.Background()
	old, err := a.saveChat(ctx, owner, "", "", strings.Repeat("x", 230)+" chi tiết quan trọng", aiProposal{Message: "Đã hiểu"}, time.Now().Add(-48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if _, err = a.saveChat(ctx, owner, old, "", "Thông tin khác", aiProposal{Message: "Đã hiểu"}, time.Now().Add(-48*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got, _, err := a.chatMemory(ctx, owner, "", old, []aiMessage{{Role: "user", Content: "Tiếp tục"}})
	if err != nil || !strings.Contains(got, "chi tiết quan trọng") {
		t.Fatalf("missing continued chat detail: %v %s", err, got)
	}
}

func TestChatOwnerAndDeletion(t *testing.T) {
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
	ctx := context.Background()
	act := aiAction{Signature: "secret", Args: map[string]any{"requestKey": "key1"}}
	thread, err := a.saveChat(ctx, owner, "", "", "Chào", aiProposal{Message: "**Chào bạn**", Action: &act}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.saveChat(ctx, other, thread, "", "x", aiProposal{}, time.Now()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if _, err = a.saveChat(ctx, owner, thread, "", "5-1", aiProposal{Message: "4"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	call := func(uid, method, key string, status int) string {
		r := httptest.NewRequest(method, "/api/v1/ai/chats/"+key+"?owner="+uid, nil)
		r.SetPathValue("id", key)
		w := httptest.NewRecorder()
		a.chats(w, r, session{user: user{ID: uid}})
		if w.Code != status {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call(other, "GET", thread, 404)
	const photo = "Ảnh giao dịch ngày 2026-12-15, 250000 ₫. Chưa rõ chiều tiền. Cú hỏi: Khoản này là gì? Người dùng trả lời: Chi ăn trưa"
	photoID, err := a.saveChat(ctx, other, "", "", photo, aiProposal{Message: "Đã ghi."}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"", "latest", photoID} {
		got := call(other, "GET", key, 200)
		if !strings.Contains(got, "Chi ăn trưa") || strings.Contains(got, "Cú hỏi:") {
			t.Fatal(got)
		}
	}
	turns, _, err := a.chatTurns(ctx, other, photoID, []aiMessage{{"user", "Giao dịch ngày nào?"}}, false, nil)
	if err != nil || len(turns) != 3 || turns[0].Content != photo {
		t.Fatal(turns, err)
	}
	call(other, "DELETE", photoID, 200)
	for _, secret := range []string{"Mã xác thực 123456", "Mã email: cu-abcdef0123456789abcdef0123456789"} {
		hidden, err := a.saveChat(ctx, other, "", "", secret, aiProposal{Message: "đã nhận"}, time.Now())
		if err != nil || !strings.Contains(call(other, "GET", "", 200), "[ẩn thông tin bảo mật]") {
			t.Fatal("sensitive title", err)
		}
		brief, _, err := a.chatMemory(ctx, other, "", "", []aiMessage{{"user", "Nhắc lại"}})
		if err != nil || brief != "" {
			t.Fatal("sensitive summary", err)
		}
		call(other, "DELETE", hidden, 200)
	}
	call(other, "DELETE", thread, 404)
	raw := call(owner, "GET", "latest", 200)
	if !strings.Contains(raw, "**Chào bạn**") || strings.Contains(raw, "secret") || strings.Count(raw, "role") != 4 {
		t.Fatal(raw)
	}
	for _, uid := range []string{other, owner, owner} {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := finishChatAction(ctx, tx, uid, act); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		got := call(owner, "GET", thread, 200)
		if strings.Contains(got, "Đã ghi sổ.") != (uid == owner) || strings.Count(got, "role") != 4 {
			t.Fatal(got)
		}
	}
	if _, err = db.Exec("UPDATE ai_chats SET updated_at="+chatMidnight+"-interval '1 second' WHERE id=$1", thread); err != nil {
		t.Fatal(err)
	}
	if got := call(owner, "GET", "latest", 200); strings.Contains(got, "messages") {
		t.Fatal("restored yesterday", got)
	}
	call(owner, "GET", thread, 200)
	memory := func(uid, thread string, client []aiMessage) (string, []aiMessage, error) {
		if thread != "" {
			turns, _, err := a.chatTurns(ctx, uid, thread, client, false, nil)
			if err != nil {
				return "", nil, err
			}
			client = turns
		}
		return a.chatMemory(ctx, uid, thread, "", client)
	}
	recall := func(uid, current string) string {
		got, _, err := memory(uid, current, []aiMessage{{Role: "user", Content: "Chào"}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if !strings.Contains(recall(owner, ""), "Chào") || recall(other, "") != "" || recall(owner, thread) != "" {
		t.Fatal("wrong memory scope")
	}
	call(owner, "DELETE", thread, 200)
	if recall(owner, "") != "" {
		t.Fatal("deleted conversation was recalled")
	}
	call(owner, "GET", thread, 404)
	now := time.Now()
	for i := 0; i < 11; i++ {
		label := "thông tin cũ"
		if i == 0 {
			label = "excluded-oldest"
		}
		if _, err := a.saveChat(ctx, owner, "", "", label, aiProposal{Message: "trả lời"}, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	current := ""
	for i := 0; i < 15; i++ {
		q := "lượt"
		if i == 0 {
			q = strings.Repeat("a", 500) + "Techcombank"
		}
		if i == 1 {
			q = "OTP 123456"
		}
		current, err = a.saveChat(ctx, owner, current, "", q, aiProposal{Message: "đã hiểu"}, now.Add(time.Minute))
		if err != nil {
			t.Fatal(err)
		}
	}
	got := recall(owner, current)
	if strings.Count(got, "highlights") != 10 || strings.Contains(got, "excluded-oldest") || strings.Contains(got, "123456") || !strings.Contains(got, "Techcombank") || strings.Count(got, "đã hiểu") != 9 {
		t.Fatal(got)
	}

	long := strings.Repeat("đ", 5100) + " còn 30 kỳ"
	for _, pair := range [][2]string{{"Tính Shinhan", long}, {"OTP 888999", "888999"}, {"Điều chỉnh", "Mỗi kỳ trả 2 triệu, có phí không?"}} {
		if _, err := a.saveChat(ctx, owner, current, "", pair[0], aiProposal{Message: pair[1]}, now); err != nil {
			t.Fatal(err)
		}
	}
	stale := []aiMessage{{"user", "Tính Shinhan"}, {"assistant", "bị cắt"}, {"user", "Không phí"}}
	prefix, tail, err := memory(owner, current, stale)
	if err != nil || !strings.Contains(prefix, long) || len(tail) != 5 ||
		tail[3].Content != "Mỗi kỳ trả 2 triệu, có phí không?" || tail[4] != stale[2] ||
		tail[0].Content != "[ẩn thông tin bảo mật]" || tail[1].Content != "[ẩn thông tin bảo mật]" ||
		strings.Contains(prefix, "Điều chỉnh") || !validAIConversation(tail) {
		t.Fatal(err, tail)
	}
	if _, err := a.saveChat(ctx, owner, current, "", "Đề xuất mới", aiProposal{Message: "Đã lưu nhầm", Action: &act}, now); err != nil {
		t.Fatal(err)
	}
	_, tail, err = memory(owner, current, stale)
	if err != nil || tail[len(tail)-2].Content != "Đề xuất chưa được xác nhận lưu." {
		t.Fatal(err, tail)
	}
	if prior := recall(owner, ""); strings.Contains(prior, "Đã lưu nhầm") || !strings.Contains(prior, unconfirmedChat) {
		t.Fatal("pending preview became a receipt in older history")
	}

	// Explicitly continuing a chat outside the ten most recent threads must
	// keep it available without copying or executing its old instructions.
	old, err := a.saveChat(ctx, owner, "", "", "Vay SaoMai", aiProposal{Message: "Còn mấy kỳ?"}, now.Add(-48*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(recall(owner, ""), "SaoMai") {
		t.Fatal("unselected old chat included")
	}
	a.aiKey, a.aiEndpoint, a.aiModel = "test", "https://example.invalid/responses", "test"
	calls := 0
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "SaoMai") != (calls <= 2) || strings.Contains(string(body), old) {
			t.Fatal("wrong selected history or internal ID in model request", calls)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Cần thêm thông tin.\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}]}]}`))}, nil
	})}
	ask := func(id string) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(`{"mode":"chat","consent":true,"owner":"`+owner+`","conversationId":"`+id+`","messages":[{"role":"user","content":"Còn 30 kỳ"}]}`))
		out := httptest.NewRecorder()
		a.aiReminderProposal(out, req, session{user: user{ID: owner}})
		var response struct{ ConversationID string }
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &response) != nil || response.ConversationID == "" {
			t.Fatal(out.Code, out.Body.String())
		}
		return response.ConversationID
	}
	next := ask(old)
	if next != old || ask(next) != next || !strings.Contains(call(owner, "GET", next, 200), "SaoMai") {
		t.Fatal("explicitly continuing a conversation must keep its ID and history")
	}
	call(owner, "DELETE", old, 200)
	call(owner, "GET", old, 404)
	if ask("") == old || calls != 3 {
		t.Fatal("deleted chat still referenced")
	}
}
