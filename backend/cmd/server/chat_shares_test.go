package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestChatShareLifecycle(t *testing.T) {
	base, dsn := reminderTestServer(t)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	call := func(method, path, bearer, body string, want int) map[string]json.RawMessage {
		t.Helper()
		status, result := reminderRequest(t, base, method, "/api/v1/"+path, bearer, body)
		if status != want {
			t.Fatalf("%s got %d want %d: %s", method, status, want, result["error"])
		}
		return result
	}
	register := func(name string) (string, string) {
		auth := call("POST", "auth/register", "", `{"email":"`+name+`@example.invalid","password":"test-only-password-123!"}`, 201)
		var u user
		var key string
		if json.Unmarshal(auth["user"], &u) != nil || json.Unmarshal(auth["token"], &key) != nil {
			t.Fatal("register")
		}
		return u.ID, key
	}
	uid, one := register("one")
	other, two := register("two")
	thread, _ := id()
	if _, err = db.Exec("INSERT INTO ai_chats(id,user_id,messages) VALUES($1,$2,'[{\"pendingKey\":\"secret\"}]')", thread, uid); err != nil {
		t.Fatal(err)
	}
	route := "ai/shares?owner=" + uid
	body := `{"conversationId":"` + thread + `","feedback":"<script>bad()</script>","expected":"0%","transcript":"Bạn · Không lãi","platform":"iOS"}`
	call("POST", route, "", body, 401)
	call("POST", route, two, body, 409)
	call("POST", "ai/shares?owner="+other, two, body, 409)
	call("POST", route, one, `{"feedback":"OTP: 123456"}`, 400)
	const reader = "isolated-test-only-feedback-read-key"
	call("GET", "feedback", "", "", 401)
	call("GET", "feedback", one, "", 401)
	call("GET", "feedback?cursor=bad", reader, "", 400)
	call("POST", route, one, `{"feedbackOnly":true,"sendFeedback":true,"feedback":"Góp ý","conversationId":"`+thread+`","transcript":"Không gửi định danh"}`, 400)
	private := call("POST", route, one, `{"feedbackOnly":true,"sendFeedback":true,"feedback":"Góp ý riêng","transcript":"Bối cảnh đã lọc"}`, 201)
	if string(private["sent"]) != "true" || private["token"] != nil {
		t.Fatal("feedback must not produce a shareable token")
	}
	const privateToken = "test-only-feedback-token"
	if _, err := db.Exec("UPDATE chat_shares SET token_hash=$1 WHERE report->>'feedbackOnly'='true'", oauthHash(privateToken)); err != nil {
		t.Fatal(err)
	}
	call("GET", "shared/"+privateToken, "", "", 404)
	if string(call("GET", route, one, "", 200)["shares"]) != "[]" {
		t.Fatal("standalone feedback must not appear in share management")
	}
	if items := string(call("GET", "feedback", reader, "", 200)["items"]); !strings.Contains(items, "Góp ý riêng") || !strings.Contains(items, "Bối cảnh đã lọc") {
		t.Fatal("standalone feedback missing from authenticated feed")
	}
	if _, err := db.Exec("DELETE FROM chat_shares WHERE report->>'feedbackOnly'='true'"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 21; i++ {
		userID, bearer := uid, one
		if i >= 19 {
			userID, bearer = other, two
		}
		call("POST", "ai/shares?owner="+userID, bearer, `{"feedback":"Sai","sendFeedback":true}`, 201)
	}
	call("POST", route, one, `{"transcript":"private"}`, 201)
	req, _ := http.NewRequest("GET", base+"/api/v1/feedback", nil)
	req.Header.Set("X-API-Key", reader)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var page map[string]json.RawMessage
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&page) != nil {
		t.Fatal("API key rejected")
	}
	var cursor string
	if json.Unmarshal(page["nextCursor"], &cursor) != nil || cursor == "" {
		t.Fatal("missing cursor")
	}
	second := call("GET", "feedback?cursor="+cursor, reader, "", 200)
	seen := map[string]bool{}
	for _, part := range []map[string]json.RawMessage{page, second} {
		var items []struct {
			ID     string
			Report shareReport
		}
		if json.Unmarshal(part["items"], &items) != nil {
			t.Fatal("invalid items")
		}
		for _, item := range items {
			if seen[item.ID] || item.Report.Feedback != "Sai" {
				t.Fatal("duplicate or private report")
			}
			seen[item.ID] = true
		}
	}
	if len(seen) != 21 || string(second["nextCursor"]) != `""` {
		t.Fatal("incomplete feed")
	}
	if _, err = db.Exec("DELETE FROM chat_shares"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"revoke", "expire", "cascade"} {
		link := call("POST", route, one, body, 201)
		path := "shared/" + strings.Trim(string(link["token"]), `"`)
		key := strings.Trim(string(link["id"]), `"`)
		view := call("GET", path, "", "", 200)
		encoded, _ := json.Marshal(view)
		for _, private := range []string{uid, thread, "secret", "token_hash"} {
			if strings.Contains(string(encoded), private) {
				t.Fatal("private data")
			}
		}
		if !strings.Contains(string(view["report"]), "Không lãi") {
			t.Fatal("missing transcript")
		}
		req, _ := http.NewRequest("GET", base+"/api/v1/"+path, nil)
		req.Header.Set("Accept", "text/html")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		html, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if strings.Contains(string(html), "<script>") || !strings.Contains(string(html), "&lt;script&gt;") || !strings.Contains(string(html), "Không lãi") || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatal(string(html))
		}
		if !strings.Contains(string(call("GET", route, one, "", 200)["shares"]), key) {
			t.Fatal("missing share")
		}
		call("DELETE", "ai/shares/"+key+"?owner="+other, two, "", 404)
		switch mode {
		case "revoke":
			call("DELETE", "ai/shares/"+key+"?owner="+uid, one, "", 200)
		case "expire":
			_, err = db.Exec("UPDATE chat_shares SET expires_at=now()")
		case "cascade":
			_, err = db.Exec("DELETE FROM ai_chats")
		}
		if err != nil {
			t.Fatal(err)
		}
		call("GET", path, "", "", 404)
	}
}
