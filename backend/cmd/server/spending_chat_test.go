package main

import (
	"context"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSpendCommand(t *testing.T) {
	if _, ok := parseSpend("Riêng ăn uống tháng trước tôi chi những gì?"); ok {
		t.Fatal("must not silently drop the category filter")
	}
	for text, want := range map[string]spendCommand{
		"Mình đã tiêu những gì hôm qua?":                                {op: "items", period: "yesterday"},
		"Tuần này đã chi tiêu những gì?":                                {op: "items", period: "week"},
		"Tháng trước có những khoản chi nào?":                           {op: "items", period: "last_month"},
		"Hôm nay có những khoản gì":                                     {op: "items", period: "day"},
		"Hôm nay tôi đã có những khoản chi":                             {op: "items", period: "day"},
		"Hôm nay có những khoản chi nào?":                               {op: "items", period: "day"},
		"Lại là hôm nay tôi đã chi những gì":                            {op: "items", period: "day"},
		"Sao mà phức tạp thế nhở thế hôm nay tôi thi được những gì rồi": {op: "items", period: "day"},
		"Ngân sách ăn uống tháng này còn bao nhiêu?":                    {op: "budgets", period: "month", key: "ăn uống"},
		"Tháng này ngân sách cafe còn lại bao nhiêu?":                   {op: "budgets", period: "month", key: "cà phê"},
		"Xem ngân sách tháng này":                                       {op: "budgets", period: "month"},
		"Nhắc khi chi quá 1,5 triệu mỗi tuần":                           {op: "set", period: "week", amount: 1500000},
		"Nhắc khi chi quá 150.000đ mỗi ngày":                            {op: "set", period: "day", amount: 150000},
		"Nhắc khi chi quá 0,0 triệu mỗi tháng":                          {op: "help"},
		"Hôm nay tôi đã chi bao nhiêu tiền rồi?":                        {op: "query", period: "day"},
		"Nhắc khi chi quá 150k mỗi ngày?":                               {op: "help"},
		"Nhắc tôi khi chi ăn uống quá 150k mỗi ngày":                    {op: "set", period: "day", key: "ăn uống", amount: 150000},
		"Chi quá 2 triệu mỗi tháng thì nhắc mình":                       {op: "set", period: "month", amount: 2000000},
		"Tắt nhắc ăn uống mỗi ngày":                                     {op: "stop", period: "day", key: "ăn uống"},
		"Tuần này tôi đã chi bao nhiêu cho ăn uống?":                    {op: "query", period: "week", key: "ăn uống"},
		"Hôm nay chi bao nhiêu?":                                        {op: "query", period: "day"},
		"Tháng này ca cao ở quán bao nhiêu?":                            {op: "query", period: "month", key: "ăn uống > ăn ngoài > đồ uống > cacao"},
		"Nhắc khi chi ăn ngoài > đồ uống quá 50k mỗi tuần":              {op: "set", period: "week", key: "ăn uống > ăn ngoài > đồ uống", amount: 50000},
		"Tắt nhắc ăn uống > ăn ngoài > đồ uống mỗi tuần":                {op: "stop", period: "week", key: "ăn uống > ăn ngoài > đồ uống"},
		"Tháng này ăn ngoài bao nhiêu?":                                 {op: "query", period: "month", key: "ăn ngoài"},
		"Hôm qua chi bao nhiêu cho đồ uống?":                            {op: "query", period: "yesterday", key: "đồ uống"},
		"Cà phê hết bao nhiêu tháng trước?":                             {op: "query", period: "last_month", key: "cà phê"},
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
	if a, b := spendRange(time.Date(2026, 1, 4, 17, 0, 0, 0, time.UTC), "last_week"); a != "2025-12-29" || b != "2026-01-04" {
		t.Fatal(a, b)
	}
	if a, b := spendRange(now, "week"); a != "2024-02-26" || b != "2024-03-01" {
		t.Fatal(a, b)
	}
}

func TestSpendFollowup(t *testing.T) {
	items := []aiMessage{{"user", "Hôm nay chi gì?"}, {"assistant", "Ăn uống: 50k"}, {"user", "Còn hôm qua?"}, {"assistant", "Cà phê: 30k"}, {"user", "Tuần trước thì sao?"}}
	if got, ok := spendThread(items); !ok || got != (spendCommand{op: "items", period: "last_week"}) {
		t.Fatal(got, ok)
	}
	items[4].Content = "Còn ăn uống?"
	if got, ok := spendThread(items); !ok || got != (spendCommand{op: "items", period: "yesterday", key: "ăn uống"}) {
		t.Fatal(got, ok)
	}
	drinks := []aiMessage{{"user", "Tháng này ca cao ở quán bao nhiêu?"}, {"assistant", "40k"}, {"user", "Còn ở nhà?"}, {"assistant", "0đ"}, {"user", "Hôm qua thì sao?"}}
	if got, ok := spendThread(drinks); !ok || got != (spendCommand{op: "query", period: "yesterday", key: "ăn uống > ăn nhà > đồ uống > cacao"}) {
		t.Fatal(got, ok)
	}
	drinks[0].Content = "Tháng này xăng xe bao nhiêu?"
	if _, ok := spendThread(drinks); ok {
		t.Fatal("location without drink context")
	}
	for _, s := range []string{"Ăn ngoài >> Cacao", "Cacao > Đồ uống", "Cafe > Cà phê", " > "} {
		if _, ok := spendFilterKey(s); ok {
			t.Fatal("invalid branch", s)
		}
	}

	turns := []aiMessage{{"user", "Tháng này ăn ngoài bao nhiêu?"}, {"assistant", "80k"}, {"user", "Còn ăn nhà?"}, {"assistant", "100k"}, {"user", "Tháng trước thì sao?"}}
	if got, ok := spendThread(turns); !ok || got != (spendCommand{op: "query", period: "last_month", key: "ăn nhà"}) {
		t.Fatal(got, ok)
	}
	turns[0].Content = "Ngân sách ăn uống tháng này còn bao nhiêu?"
	if got, ok := spendThread(turns[:3]); !ok || got != (spendCommand{op: "budgets", period: "month", key: "ăn nhà"}) {
		t.Fatal(got, ok)
	}
	if _, ok := spendThread(turns); ok {
		t.Fatal("current budget is not last month's budget")
	}
	turns[0].Content = "Nhắc mình khi chi quá 100k mỗi ngày"
	if _, ok := spendThread(turns); ok {
		t.Fatal("must not repeat reminder changes")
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
	items := spendCommand{op: "items", period: "day"}
	if msg, _, err := a.spendReply(ctx, owner, items, now); err != nil || !strings.Contains(msg, "chưa có khoản chi") {
		t.Fatal(msg, err)
	}
	coffee := expense("initial-coffee", 100000)["record"].(map[string]any)["id"]
	ask(token, 100000)
	ask(read, 0)
	for _, limit := range []int64{0, 50000, 100000, 250000} {
		msg, card, err := a.spendReply(ctx, owner, spendCommand{op: "trial", period: "day", amount: limit}, now)
		if err != nil || card == nil || card.Amount == nil || *card.Amount != float64(max(0, limit-100000)) {
			t.Fatal(msg, err)
		}
	}
	var rules int
	if err := a.db.QueryRow("SELECT count(*) FROM spend_rules WHERE user_id=$1", owner).Scan(&rules); err != nil || rules != 0 {
		t.Fatal(rules, err)
	}
	rule := spendCommand{op: "set", period: "day", key: "ăn uống", amount: 150000}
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
	thread := reply.ConversationID
	follow := func(turns []aiMessage) financeCard {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner, "conversationId": thread, "messages": turns})
		r := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(payload)))
		w := httptest.NewRecorder()
		chat.aiReminderProposal(w, r, session{user: user{ID: owner}})
		reply.Report = financeCard{}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.ConversationID != thread || reply.Report.Amount == nil {
			t.Fatal(w.Code, w.Body.String())
		}
		return reply.Report
	}
	follow([]aiMessage{{"user", "Tháng này cà phê bao nhiêu?"}})
	for _, q := range []string{"Hôm nay thì sao?", "Còn tuần này?", "Hôm qua thì sao?", "Tháng này thì sao?", "Còn tháng trước?", "Còn tuần trước?"} {
		card := follow([]aiMessage{{"user", q}})
		if card.Title != "Cà phê" {
			t.Fatal(q, card)
		}
	}
	card := follow([]aiMessage{{"user", "Hôm nay ăn nhà bao nhiêu?"}, {"assistant", "0"}, {"user", "Còn hôm nay?"}})
	if card.Title != "Cà phê" || *card.Amount != 100000 {
		t.Fatal(card)
	}
	if _, err := a.saveChat(ctx, owner, thread, "", "Tài sản ròng?", aiProposal{Message: askWorthCash}, time.Now()); err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "owner": owner, "conversationId": thread, "messages": []aiMessage{{"user", "Ghi tiền ăn"}, {"assistant", "Bạn chi bao nhiêu?"}, {"user", "50k"}}})
	r := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(payload)))
	w := httptest.NewRecorder()
	chat.aiReminderProposal(w, r, session{user: user{ID: owner}})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "chưa đổi số dư") {
		t.Fatal(w.Code, w.Body.String())
	}
	if expense("at-limit", 50000)["spendingAlerts"] != nil {
		t.Fatal("early alert")
	}
	over := expense("over-limit", 10000)
	if over["spendingAlerts"] == nil {
		t.Fatal(over)
	}
	// Re-enabling the same rule when already over shows today's warning immediately.
	if _, err := a.db.Exec("UPDATE spend_rules SET last_alert=last_alert-1 WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.spendReply(ctx, owner, rule, now); err != nil {
		t.Fatal(err)
	}
	id := over["record"].(map[string]any)["id"]
	send(token, "correct_transaction", previewChange(t, call, token, "correct_transaction", map[string]any{"requestKey": "change-category", "transactionId": id, "category": "Taxi", "confirmed": true, "reason": "sửa nhóm"}))
	ask(token, 150000)
	if expense("cross-again", 20000)["spendingAlerts"] != nil {
		t.Fatal("duplicate alert")
	}
	ask(token, 170000)
	args := map[string]any{"requestKey": "coffee-refund", "transactionId": coffee, "amount": 40000}
	refund := send(token, "record_refund", args)
	send(token, "record_refund", args)
	ask(token, 130000)
	t.Run("read committed totals while a write is pending", func(t *testing.T) {
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, "UPDATE financial_states SET revision=revision+1 WHERE user_id=$1", owner); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM spend_items WHERE user_id=$1", owner); err != nil {
			t.Fatal(err)
		}
		short, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, card, err := a.spendReply(short, owner, spendCommand{op: "query", period: "day", key: "ăn uống"}, now)
		if err != nil || card == nil || card.Amount == nil || *card.Amount != 130000 {
			t.Fatal(card, err)
		}
	})
	if text, _, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "day", key: "ăn uống"}, now); err != nil || !strings.Contains(text, "3 khoản chi · Đã hoàn 40.000") {
		t.Fatal(text, err)
	}
	ask(read, 0)
	if _, err := call(token, "record_refund", map[string]any{"requestKey": "over-refund", "transactionId": coffee, "amount": 60001}); err == nil {
		t.Fatal("over-refund accepted")
	}
	remove := map[string]any{"kind": "transaction", "requestKey": "remove-coffee", "reason": "test", "confirmed": false, "recordId": coffee}
	if _, err := call(token, "void_financial_record", remove); err == nil {
		t.Fatal("orphan refund accepted")
	}
	remove["recordId"] = refund["record"].(map[string]any)["id"]
	remove["requestKey"] = "void-coffee-refund"
	send(token, "void_financial_record", previewChange(t, call, token, "void_financial_record", remove))
	ask(token, 170000)
	rule.op = "stop"
	if _, _, err := a.spendReply(ctx, owner, rule, now); err != nil {
		t.Fatal(err)
	}
	if _, card, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "day", key: "ăn uống"}, now); err != nil || len(card.Rows) != 1 || card.Rows[0].Label != "Đồ uống" || card.Rows[0].Amount != 170000 {
		t.Fatal(card, err)
	}
	// An existing account with a legacy index must pick up nested paths on first read.
	buy := func(key, category string, amount int) any {
		return send(token, "record_transaction", map[string]any{"type": "expense", "requestKey": key, "category": category, "amount": amount})["record"].(map[string]any)["id"]
	}
	meal := buy("outside-meal", "Ăn uống > Ăn ngoài > Phở", 80000)
	buy("outside-drink", "Ăn ngoài > Ca cao", 40000)
	buy("photo-housing", "Nhà ở", 123000)
	buy("monthly-rent", "Nhà cửa > Thuê nhà", 77000)
	buy("photo-fun", "Giải trí", 26000)
	buy("monthly-trip", "Du lịch", 31000)
	buy("market-food", "Đi chợ", 90000)
	buy("unknown-drink", "Cacao", 20000)
	send(token, "record_refund", map[string]any{"transactionId": meal, "requestKey": "meal-return", "amount": 10000})
	details := send(token, "query_spending", map[string]any{"view": "items", "period": "month", "category": "Ăn ngoài > Phở"})
	rows := details["card"].(map[string]any)["rows"].([]any)
	if details["expense"] != 70000.0 || len(rows) != 2 || rows[0].(map[string]any)["amount"] != 80000.0 || rows[1].(map[string]any)["amount"] != -10000.0 {
		t.Fatal(details)
	}
	first := send(token, "query_spending", map[string]any{"view": "items", "period": "month"})
	second := send(token, "query_spending", map[string]any{"view": "items", "period": "month", "page": 2})
	if first["expense"] != second["expense"] || first["card"].(map[string]any)["spendNext"] != 2.0 || !strings.Contains(second["summary"].(string), "Trang 2/2") {
		t.Fatal(first, second)
	}
	pageTurn := func(q string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": true, "consent": true, "owner": owner, "conversationId": thread, "messages": []aiMessage{{"user", q}}})
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body)))
		w := httptest.NewRecorder()
		chat.aiReminderProposal(w, req, session{user: user{ID: owner}})
		return w.Body.String()
	}
	if got := pageTurn("Hôm nay chi gì?"); !strings.Contains(got, "Trang 1/2") {
		t.Fatal(got)
	}
	if got := pageTurn("Xem tiếp chi tiêu"); !strings.Contains(got, "Trang 2/2") {
		t.Fatal(got)
	}
	if got := pageTurn("Hôm nay chi gì?"); !strings.Contains(got, "Trang 1/2") {
		t.Fatal(got)
	}
	if _, err := a.db.Exec("UPDATE spend_index SET path_version=2 WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("UPDATE spend_items SET path=NULL WHERE user_id=$1", owner); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]float64{"Nhà cửa": 200000, "Nhà ở": 200000, "Nhà ở > Thuê nhà": 77000, "Hưởng thụ": 57000, "Hưởng thụ > Vui chơi giải trí": 26000, "Ăn uống": 390000, "Ăn ngoài": 110000, "Ăn tại nhà": 90000, "Ca cao": 60000, "Đồ uống": 230000, "Cafe": 170000, "Phở": 70000, "Ăn ngoài > Đồ uống": 40000, "Ăn nhà > Đồ uống": 0, "Ăn ngoài>Cacao": 40000, "Ăn uống > Ăn ngoài": 110000} {
		got := send(token, "query_spending", map[string]any{"period": "month", "category": key})
		if got["expense"] != want {
			t.Fatalf("%s: %v", key, got)
		}
	}
	for i, category := range []string{"Cafe", "Cà phê", "Ăn uống", "Ăn ngoài > Đồ uống"} {
		send(token, "set_budget", map[string]any{"requestKey": "set-monthly-" + category, "category": category, "amount": 100000 + i*50000})
	}
	got := send(token, "query_spending", map[string]any{"period": "month", "view": "budgets"})
	if answer := pageTurn("Xem tiếp"); !strings.Contains(answer, "đã thay đổi") || strings.Contains(answer, "Trang 2/2") {
		t.Fatal(answer)
	}
	if !strings.Contains(got["summary"].(string), "Vượt 20.000") {
		t.Fatal(got)
	}
	_, budget, err := a.spendReply(ctx, owner, spendCommand{op: "budgets"}, now)
	if err != nil || budget == nil || len(budget.Rows) != 3 || budget.Rows[0].Amount != -190000 || budget.Rows[1].Label != "Cafe" || budget.Rows[1].Amount != -20000 || budget.Rows[2].Amount != 0 || !strings.Contains(budget.Rows[2].Detail, "Riêng nhóm còn 210.000") {
		t.Fatal(budget, err)
	}
	msg, shared, err := a.spendReply(ctx, owner, spendCommand{op: "budgets", key: "trà sữa"}, now)
	if err != nil || shared == nil || len(shared.Rows) != 1 || !strings.Contains(msg, "dùng chung, còn tối đa 0 ₫") || shared.Rows[0].Amount != -190000 {
		t.Fatal(shared, msg, err)
	}
	if got := send(read, "query_spending", map[string]any{"period": "month", "view": "budgets"}); got["card"] != nil {
		t.Fatal(got)
	}
	branch, ok := parseSpend("Tháng này đồ uống ở quán bao nhiêu?")
	if !ok {
		t.Fatal("missing branch")
	}
	if _, card, err := a.spendReply(ctx, owner, branch, now); err != nil || len(card.Rows) != 1 || card.Rows[0].Label != "Cacao" || card.Rows[0].Amount != 40000 {
		t.Fatal(card, err)
	}
	ask(read, 0)
	query := spendCommand{op: "query", period: "month", key: "ăn ngoài"}
	if _, card, err := a.spendReply(ctx, owner, query, now); err != nil || card.Type != "spending" || !strings.Contains(card.Status, "Chưa tính 4 khoản") || len(card.Rows) != 2 || card.Rows[0].Label != "Phở" || card.Rows[0].Amount != 70000 || card.Rows[1].Amount != 40000 {
		t.Fatal(card, err)
	}
	if _, _, err := a.spendReply(ctx, owner, spendCommand{op: "set", period: "month", key: "ăn ngoài", amount: 115000}, now); err != nil {
		t.Fatal(err)
	}
	if alerts := expense("not-outside", 9000)["spendingAlerts"]; alerts != nil {
		t.Fatal(alerts)
	}
	alert := send(token, "record_transaction", map[string]any{"type": "expense", "category": "Ăn ngoài > Bún", "amount": 6000, "requestKey": "over-outside"})
	if alert["spendingAlerts"] == nil {
		t.Fatal(alert)
	}
	before, _, _ := a.spendReply(ctx, owner, items, now)
	cardID := send(token, "record_debt", map[string]any{"requestKey": "open-cost-card", "name": "Card", "kind": "card", "amount": 1000000, "dueDay": 25})["record"].(map[string]any)["id"]
	send(token, "record_debt_payment", map[string]any{"requestKey": "paid-cost-card", "debtId": cardID, "cardMethod": "rollover", "fee": 670000})
	for _, version := range []int{4, 3} {
		if _, err := a.db.Exec("UPDATE spend_index SET path_version=$2 WHERE user_id=$1", owner, version); err != nil {
			t.Fatal(err)
		}
		msg, card, err := a.spendReply(ctx, owner, items, now)
		if err != nil || len(card.Rows) == 0 || card.Rows[0].Amount != 670000 || !strings.Contains(msg, "phí đáo thẻ") || strings.Count(msg, "670.000") != 1 {
			t.Fatal(before, msg, card, err)
		}
	}

}

func TestLargestBudgetCheckIn(t *testing.T) {
	prompt := "Ăn uống đã vượt ngân sách tháng 40.000 ₫. Bạn muốn xem các khoản lớn nhất không?"
	key := largestBudgetReply(prompt, "có")
	if key != "ăn uống" || largestBudgetReply(prompt, "không") != "" || largestBudgetReply("Đã trả chưa?", "có") != "" {
		t.Fatal(key)
	}
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 100000}}
	d.Transactions = []finance.Transaction{
		{ID: "a", Type: "expense", Date: "2026-12-01", Amount: 200000, Category: "Ăn sáng"},
		{ID: "b", Type: "income", Date: "2026-12-02", Amount: 150000, Category: "Ăn sáng", RefundOf: "a"},
		{ID: "c", Type: "expense", Date: "2026-12-02", Amount: 90000, Category: "Ăn sáng"},
		{ID: "d", Type: "expense", Date: "2026-12-03", Amount: 300000, Category: "Đi lại"},
	}
	r := largestBudgetExpenses(d, key, time.Date(2026, 12, 4, 0, 0, 0, 0, spendZone)).report
	if r == nil || len(r.Rows) != 2 || r.Rows[0].Amount != 90000 || r.Rows[1].Amount != 50000 {
		t.Fatal(r)
	}
}

func TestMorningTargetContext(t *testing.T) {
	now := time.Date(2028, 2, 29, 16, 59, 0, 0, time.UTC)
	prior := &financeCard{Type: "spendable", Title: morningTitle, Date: "2028-02-29", Rows: []cardRow{{"Mức bạn chọn", 200000, ""}}}
	for _, q := range []string{"Ghi chi 100k", "100k", "đổi thành 100k tiền ăn", "đổi thành -100k", "lưu số dư 100k"} {
		if _, ok := morningTarget("", q, prior, now); ok {
			t.Fatal(q)
		}
	}
	if n, ok := morningTarget("", "Nếu là 100k thì sao?", prior, now); !ok || n != 100000 {
		t.Fatal(n, ok)
	}
	if _, ok := morningTarget("", "Đổi thành 100k", prior, now.Add(time.Minute)); ok {
		t.Fatal("yesterday's trial")
	}
	if _, ok := morningTarget("Khoản này là gì?", "Đổi thành 100k", prior, now); ok {
		t.Fatal("other check-in")
	}
}

func TestTodaySeparatesPendingDebt(t *testing.T) {
	now := time.Date(2026, 12, 21, 16, 37, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "fe", Name: "FE Credit", Kind: "bank", Original: 10e6, Balance: 10e6, Minimum: 1900000, DueDay: 21, CreatedAt: "2026-01-01"}}
	paid := float64(670000)
	card := financeCard{Amount: &paid, Detail: "Phí đáo thẻ"}
	msg := includeDueToday(d, now, &card, "Đã chi 670.000", 0)
	if len(card.DueToday) != 1 || card.DueToday[0].Amount != 1900000 || !strings.Contains(msg, "FE Credit · 1.900.000") || !strings.Contains(card.Detail, "chưa tính vào chi") || paid != 670000 {
		t.Fatal(msg)
	}
	question := card.Detail[strings.LastIndex(card.Detail, "\n")+1:]
	if !strings.HasSuffix(msg, dueCheckIn) || !strings.HasSuffix(question, dueCheckIn) {
		t.Fatal(msg, card.Detail)
	}
	for status, want := range map[string]string{"unpaid": "chưa ghi thanh toán", "paid": "bao nhiêu", "partial": "một phần"} {
		if got := dueReply(d, now, question, status, 0, ""); !strings.Contains(got, want) || !strings.Contains(got, "FE Credit") {
			t.Fatal(status, got)
		}
	}
	d.Payments = []finance.Payment{{DebtID: "fe", Date: "2026-12-21", Principal: 1900000}}
	if includeDueToday(d, now, &financeCard{}, "ok", 0) != "ok" {
		t.Fatal("paid debt still pending")
	}
}

func TestMorningTargetUsesSmallerLimit(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 10e6
	d.Preferences.Essentials = 1e6
	d.CashOpening = &finance.CashOpening{Date: "2026-12-30", Amount: 16e5}
	d.Transactions = []finance.Transaction{{Type: "expense", Date: "2026-12-30", Amount: 2e5, Category: "Cafe"}}
	for remaining, want := range map[float64]float64{3e5: 2e5, 1e5: 1e5} {
		card := financeCard{Title: morningTitle, Amount: &remaining, Rows: []cardRow{{"Mức bạn chọn", remaining + 2e5, ""}, {"Chi ròng hôm nay", 2e5, ""}}}
		compareMorningTarget(d, now, &card)
		if card.Title != morningSafeTitle || *card.Amount != want || !strings.Contains(card.Detail, "chưa trừ hóa đơn ngoài sổ") {
			t.Fatal(card)
		}
	}
}
