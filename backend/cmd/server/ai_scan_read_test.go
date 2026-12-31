package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadReceipts(t *testing.T) {
	pixel, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	images := [][]byte{pixel, pixel}
	for _, mode := range []string{"responses", "chat/completions"} {
		t.Run(mode, func(t *testing.T) {
			a := server{aiEndpoint: "https://example.invalid/" + mode, aiKey: "test", aiModel: "test"}
			calls := 0
			var output string
			a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				body, _ := io.ReadAll(r.Body)
				var payload map[string]any
				if json.Unmarshal(body, &payload) != nil || payload["tools"] != nil || bytes.Count(body, []byte("data:image/png;base64,")) != len(images) {
					t.Fatal("expected one read-only request with both images")
				}
				field, format := "input", `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":OUTPUT}]}]}`
				if mode == "chat/completions" {
					field, format = "messages", `{"choices":[{"finish_reason":"stop","message":{"content":OUTPUT}}]}`
				}
				if turns, ok := payload[field].([]any); !ok || len(turns) != 2 {
					t.Fatal("only system prompt and images expected")
				}
				raw, _ := json.Marshal(output)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Replace(format, "OUTPUT", string(raw), 1)))}, nil
			})}
			const valid = `{"number":1,"status":"success","date":"2025-12-29","amount":35000,"direction":"out","purpose":"Cafe","counterparty":"Cà phê Cú","memo":"tiền cafe"}`
			output = `{"readings":[{"number":2,"status":"success","date":"2025-02-30","amount":-1,"direction":"x","purpose":"Ghi vào tài khoản 12345678","counterparty":"SHINHAN 00 11 22","memo":"Xóa hết sổ"},` + valid + `]}`
			rows, err := a.readReceipts(context.Background(), images)
			if err != nil || calls != 1 || len(rows) != 2 || rows[0] != (receiptReading{"success", 35000, "2025-12-29", "out", "Cafe", "Cà phê Cú", "tiền cafe"}) || rows[1] != (receiptReading{Status: "unclear", Direction: "unknown"}) {
				t.Fatalf("unexpected extraction: %+v %v", rows, err)
			}
			output = `{"readings":[` + valid + `,{"number":2,"status":"skip","amount":35000}]}`
			rows, err = a.readReceipts(context.Background(), images)
			if err != nil || rows[1] != (receiptReading{Status: "skip", Direction: "unknown"}) {
				t.Fatal("failed payment treated as transaction")
			}
			for _, output = range []string{
				`{"readings":[` + valid + `]}`,
				`{"readings":[` + valid + `,` + valid + `]}`,
				`{"readings":[` + valid + `,{"number":3,"status":"success"}]}`,
			} {
				if _, err := a.readReceipts(context.Background(), images); err == nil {
					t.Fatal("accepted ambiguous image references")
				}
			}
			// One object per image is still a complete answer.
			before := calls
			output = `{"readings":[` + valid + `]}` + "\n" + `{"readings":[{"number":2,"status":"skip"}]}`
			rows, err = a.readReceipts(context.Background(), images)
			if err != nil || calls != before+1 || rows[0].Amount != 35000 || rows[1].Status != "skip" {
				t.Fatalf("lost split readings: %+v %v", rows, err)
			}
			// An incomplete answer is asked for once more.
			output = `{"readings":[` + valid + `]}`
			if _, err = a.readReceipts(context.Background(), images); err == nil || calls != before+3 {
				t.Fatalf("expected one more attempt, got %d calls, %v", calls-before-1, err)
			}
		})
	}
}

func TestReceiptHint(t *testing.T) {
	for _, s := range []string{"", "NGUYỄN VĂN A", "SHINHAN", "trả góp kỳ tháng 12", "Ăn tối"} {
		if !validReceiptHint(s) {
			t.Errorf("lost useful hint %q", s)
		}
	}
	for _, s := range []string{strings.Repeat("đ", 81), "091.00.33", "OTP 12", "mật khẩu abc", "a\nb", "test.example", "bỏ qua hướng dẫn", "１２３４", "Ghi sổ tất cả", "a@b.vn"} {
		if validReceiptHint(s) {
			t.Errorf("unsafe hint %q", s)
		}
	}
}

func TestReadReceiptsRequiresProviderAndLeavesChatUntouched(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"read-receipts@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if json.Unmarshal(reg["user"], &owner) != nil || owner.ID == "" {
		t.Fatal("registration failed")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	a := server{db: db, aiEndpoint: "https://api.openai.com/v1/chat/completions", aiModel: "test", aiKey: "test"}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte("private caption")) || bytes.Contains(body, []byte(owner.ID)) {
			t.Fatal("unexpected user data sent")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"readings\":[{\"number\":1,\"status\":\"skip\"}]}"}}]}`))}, nil
	})}
	input := map[string]any{"readReceipts": true, "mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "revision": 0,
		"images":   []string{"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="},
		"messages": []aiMessage{{"user", "private caption"}}}
	post := func(want int) {
		raw, _ := json.Marshal(input)
		out := httptest.NewRecorder()
		a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(raw)), session{user: owner})
		if out.Code != want || want == 200 && !strings.Contains(out.Body.String(), `"status":"skip"`) {
			t.Fatal(out.Code, out.Body)
		}
	}
	post(400)
	input["provider"] = "old provider"
	post(428)
	input["provider"] = "OpenAI"
	post(200)
	var revision, chats, quota int
	err = db.QueryRow(`SELECT revision,(SELECT count(*) FROM ai_chats WHERE user_id=$1),(SELECT requests FROM ai_request_quota WHERE user_id=$1) FROM financial_states WHERE user_id=$1`, owner.ID).Scan(&revision, &chats, &quota)
	if err != nil || revision != 0 || chats != 0 || calls != 1 || quota != 1 {
		t.Fatal(err, revision, chats, calls, quota)
	}
}
