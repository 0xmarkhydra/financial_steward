package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatNotes(t *testing.T) {
	base, _ := reminderTestServer(t)
	account := func(email string) (string, string) {
		_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"`+email+`","password":"test-only-password-123!"}`)
		var token string
		var owner user
		if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
			t.Fatal("register")
		}
		return token, owner.ID
	}
	token, owner := account("notes@example.invalid")
	other, otherOwner := account("other@example.invalid")
	post := func(token, owner, thread, key, lines string) (int, string) {
		code, body := reminderRequest(t, base, "POST", "/api/v1/ai/chats", token, `{"owner":"`+owner+`","conversationId":"`+thread+`","key":"`+key+`","lines":`+lines+`}`)
		var id string
		_ = json.Unmarshal(body["conversationId"], &id)
		return code, id
	}
	const first, second = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	question := `[{"role":"assistant","content":"Bạn trả chưa?"}]`
	code, thread := post(token, owner, "", first, question)
	if code != 200 || thread == "" {
		t.Fatal(code, thread)
	}
	if code, again := post(token, owner, "", first, question); code != 200 || again != thread {
		t.Fatal("a retry must not start another chat", code, again)
	}
	if code, _ := post(token, owner, thread, second, `[{"role":"user","content":"Chưa trả"},{"role":"assistant","content":"Cú nhớ rồi"},{"role":"user","content":"mã otp 123456"}]`); code != 200 {
		t.Fatal(code)
	}
	if code, _ := post(other, otherOwner, thread, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", question); code != 404 {
		t.Fatal("another account wrote to this chat", code)
	}
	for _, bad := range []string{`[]`, `[{"role":"system","content":"x"}]`, `[{"role":"user","content":" "}]`, `[{"role":"assistant","content":"x","card":{}}]`} {
		if code, _ := post(token, owner, thread, "dddddddd-dddd-4ddd-8ddd-dddddddddddd", bad); code != 400 {
			t.Error(bad, code)
		}
	}
	_, chat := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+owner, token, "")
	var messages []struct {
		Role, Content     string
		Note, DeviceEvent bool
	}
	if json.Unmarshal(chat["messages"], &messages) != nil || len(messages) != 6 {
		t.Fatalf("%s", chat["messages"])
	}
	for i, m := range messages {
		if want := []string{"user", "assistant"}[i%2]; m.Role != want || !m.Note || strings.Contains(m.Content, "123456") {
			t.Errorf("%d %+v", i, m)
		}
	}
	if !messages[0].DeviceEvent || messages[1].Content != "Bạn trả chưa?" || messages[2].Content != "Chưa trả" {
		t.Fatalf("%+v", messages)
	}
}
