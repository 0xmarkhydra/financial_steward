package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSpendCommand(t *testing.T) {
	for text, want := range map[string]spendCommand{
		"Nhắc khi chi quá 1,5 triệu mỗi tuần":        {"set", "week", "", 1500000},
		"Nhắc khi chi quá 150.000đ mỗi ngày":         {"set", "day", "", 150000},
		"Nhắc khi chi quá 0,0 triệu mỗi tháng":       {"help", "", "", 0},
		"Hôm nay tôi đã chi bao nhiêu tiền rồi?":     {"query", "day", "", 0},
		"Nhắc khi chi quá 150k mỗi ngày?":            {"help", "", "", 0},
		"Nhắc tôi khi chi ăn uống quá 150k mỗi ngày": {"set", "day", "ăn uống", 150000},
		"Chi quá 2 triệu mỗi tháng thì nhắc mình":    {"set", "month", "", 2000000},
		"Tắt nhắc ăn uống mỗi ngày":                  {"stop", "day", "ăn uống", 0},
		"Tuần này tôi đã chi bao nhiêu cho ăn uống?": {"query", "week", "ăn uống", 0},
		"Hôm nay chi bao nhiêu?":                     {"query", "day", "", 0},
		"Cà phê hết bao nhiêu tháng trước?":          {"query", "last_month", "cà phê", 0},
	} {
		if got, ok := parseSpend(text); !ok || got != want {
			t.Errorf("%s: %+v", text, got)
		}
	}
	for _, s := range []string{"Hôm nay trả nợ bao nhiêu?", "Mai nhắc tôi đóng tiền nhà", "Tháng này thu bao nhiêu?", "Hôm nay ăn trưa 150k"} {
		if cmd, ok := parseSpend(s); ok {
			t.Error(s, cmd)
		}
	}
	now := time.Date(2024, 2, 29, 17, 0, 0, 0, time.UTC)
	if a, b := spendRange(now, "last_month"); a != "2024-02-01" || b != "2024-02-29" {
		t.Fatal(a, b)
	}
	if a, b := spendRange(now, "week"); a != "2024-02-26" || b != "2024-03-01" {
		t.Fatal(a, b)
	}
}

func testSpendDatabase(t *testing.T, a *server, owner, token, read string, call func(string, string, map[string]any) (map[string]any, error)) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	send := func(tok, name string, args map[string]any) map[string]any {
		t.Helper()
		out, err := call(tok, name, args)
		if err != nil {
			t.Fatal(name, err)
		}
		return out
	}
	expense := func(key string, amount int) map[string]any {
		return send(token, "record_transaction", map[string]any{"requestKey": key, "type": "expense", "category": "Cà phê", "amount": amount})
	}
	ask := func(tok string, want float64) {
		t.Helper()
		got := send(tok, "query_spending", map[string]any{"period": "day", "category": "Ăn uống"})
		if got["expense"] != want {
			t.Fatal(got)
		}
	}
	coffee := expense("initial-coffee", 100000)["record"].(map[string]any)["id"]
	ask(token, 100000)
	ask(read, 0)
	rule := spendCommand{"set", "day", "ăn uống", 150000}
	chat := &server{db: a.db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid", aiClient: http.DefaultClient}
	body := `{"mode":"chat","consent":true,"owner":"` + owner + `","conversationId":"","messages":[{"role":"user","content":"Nhắc tôi khi chi ăn uống quá 150k mỗi ngày"}]}`
	req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	chat.aiReminderProposal(rec, req, session{user: user{ID: owner}})
	var reply struct {
		ConversationID string
		Report         financeCard
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &reply) != nil || len(reply.Report.Rows) != 2 || reply.Report.Rows[1].Amount != 50000 {
		t.Fatal(rec.Body.String())
	}
	var label string
	if err := a.db.QueryRow("SELECT messages->1->'report'->>'title' FROM ai_chats WHERE id=$1 AND user_id=$2", reply.ConversationID, owner).Scan(&label); err != nil || label != "Ăn uống" {
		t.Fatal(label, err)
	}
	if expense("at-limit", 50000)["spendingAlerts"] != nil {
		t.Fatal("early alert")
	}
	over := expense("over-limit", 10000)
	if over["spendingAlerts"] == nil {
		t.Fatal(over)
	}
	id := over["record"].(map[string]any)["id"]
	send(token, "correct_transaction", map[string]any{"requestKey": "change-category", "transactionId": id, "category": "Taxi", "confirmed": true, "reason": "sửa nhóm"})
	ask(token, 150000)
	if expense("cross-again", 20000)["spendingAlerts"] != nil {
		t.Fatal("duplicate alert")
	}
	ask(token, 170000)
	args := map[string]any{"requestKey": "coffee-refund", "transactionId": coffee, "amount": 40000}
	refund := send(token, "record_refund", args)
	send(token, "record_refund", args)
	ask(token, 130000)
	if text, _, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "day", key: "ăn uống"}, now); err != nil || !strings.Contains(text, "3 khoản chi · Đã hoàn 40.000") {
		t.Fatal(text, err)
	}
	ask(read, 0)
	if _, err := call(token, "record_refund", map[string]any{"requestKey": "over-refund", "transactionId": coffee, "amount": 60001}); err == nil {
		t.Fatal("over-refund accepted")
	}
	remove := map[string]any{"kind": "transaction", "requestKey": "remove-coffee", "reason": "test", "confirmed": true, "recordId": coffee}
	if _, err := call(token, "void_financial_record", remove); err == nil {
		t.Fatal("orphan refund accepted")
	}
	remove["recordId"] = refund["record"].(map[string]any)["id"]
	remove["requestKey"] = "void-coffee-refund"
	send(token, "void_financial_record", remove)
	ask(token, 170000)
	rule.op = "stop"
	if _, _, err := a.spendReply(ctx, owner, rule, now); err != nil {
		t.Fatal(err)
	}
	if _, card, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "day", key: "ăn uống"}, now); err != nil || len(card.Rows) != 0 {
		t.Fatal(card, err)
	}
}
