package main

import (
	"context"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestReceiptWords(t *testing.T) {
	for _, s := range []string{"đổi thành 50k?", "nếu xóa khoản vừa rồi", "xóa hết", "xóa khoản vừa rồi và thêm 3tr", "đổi thành 0đ", "đổi thành 999999999999tr", "đổi thành 50", "đừng sửa thành 50k"} {
		if op, _ := (receiptTurn{Text: s}).command(); op != "" {
			t.Fatal(s)
		}
	}
	for s, n := range map[string]float64{"Đổi thành 50k": 50000, "sửa khoản vừa rồi thành 2 triệu.": 2000000, "chỉnh lại thành 35000 đồng": 35000} {
		if op, a := (receiptTurn{Text: s}).command(); op != "correct_transaction" || a["amount"] != n {
			t.Fatal(s, a)
		}
	}
}

func TestCardProtocol(t *testing.T) {
	a := &server{}
	call := func(method, params string) string {
		w := httptest.NewRecorder()
		a.mcp(w, httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`)), session{})
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		return w.Body.String()
	}
	if !strings.Contains(call("initialize", "{}"), `"resources"`) {
		t.Fatal("missing capability")
	}
	if !strings.Contains(call("initialize", `{"protocolVersion":"2025-11-25"}`), "2025-11-25") {
		t.Fatal("protocol mismatch")
	}
	for _, m := range []string{"tools/list", "resources/list"} {
		if !strings.Contains(call(m, "{}"), cardURI) {
			t.Fatal(m)
		}
	}
	if !strings.Contains(call("resources/read", `{"uri":"`+cardURI+`"}`), "ui/notifications/tool-result") {
		t.Fatal("missing bridge")
	}
	if !strings.Contains(call("resources/read", `{"uri":"file:///bad"}`), "-32002") {
		t.Fatal("unrecognized uri")
	}
	if strings.Contains(call("tools/call", `{"name":"record_transaction","arguments":{}}`), "structuredContent") {
		t.Fatal("card on unauthorized call")
	}
	if got := call("tools/call", `{"name":"estimate_installment_interest","arguments":{"amount":50000000,"fixedPayment":2000000,"remainingPayments":30,"includedFees":0}}`); !strings.Contains(got, "Lãi còn lại: 10.000.000 ₫") {
		t.Fatal(got)
	}
	for _, tc := range []struct{ extra, want string }{
		{`"downPayment":2000000,"upfrontFee":100000,"periodicFee":50000,"feeIncluded":false`, "Tổng tiền mua trả góp: 62.600.000 ₫"},
		{`"downPayment":2000000,"upfrontFee":100000,"periodicFee":50000,"feeIncluded":false`, "Tổng chi phí vay: 10.600.000 ₫"},
		{`"downPayment":-1`, `"isError":true`},
		{`"periodicFee":50000`, "hay phải trả thêm"},
		{`"periodicFee":50000,"feeIncluded":true`, "11,30%/năm"},
		{`"periodicFee":50000,"feeIncluded":false`, "13,45%/năm"},
		{`"periodicFee":50000,"includedFees":1500000`, `"isError":true`},
		{`"feeIncluded":false`, `"isError":true`},
		{`"periodicFee":0`, `"isError":true`},
		{`"periodicFee":1.5`, `"isError":true`},
		{`"periodicFee":50000,"feeIncluded":"false"`, `"isError":true`},
		{`"periodicFee":1000000,"feeIncluded":true`, "chưa khớp"},
	} {
		got := call("tools/call", `{"name":"estimate_installment_interest","arguments":{"amount":50000000,"fixedPayment":2000000,"lastPayment":1000000,"remainingPayments":30,`+tc.extra+`}}`)
		if !strings.Contains(got, tc.want) {
			t.Fatal(tc.extra, got)
		}
	}
	d := finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "test", Type: "expense", Category: "Đồ uống", Date: "2026-12-01", Amount: 60000, Note: "private"}, {ID: "test2", Type: "income", Date: "2026-12-01", Amount: 70000}, {ID: "test3", Type: "expense", Date: "2026-11-01", Amount: 10000}}
	for _, name := range []string{"get_financial_summary", "list_upcoming_payments", "analyze_spending_behavior"} {
		output := mcpFinanceOutputAt(d, name, time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
		result := cardResult(name, output, &d).(map[string]any)
		c := result["structuredContent"].(map[string]any)["card"].(financeCard)
		if c.Version != 1 || c.Type == "balance" && c.Amount != nil || c.Type == "spending" && (c.Amount == nil || *c.Amount != 60000 || len(c.Rows) != 1) {
			t.Fatal(c)
		}
		data, _ := json.Marshal(result)
		if strings.Contains(string(data), "private") {
			t.Fatal("note exposed")
		}
	}
}

func testReceiptLifecycle(t *testing.T, a *server, owner, other string) {
	ctx := context.Background()
	act := aiAction{Name: "record_transaction", Args: map[string]any{"type": "expense", "category": "Trà sữa", "amount": float64(60000), "wallet": "VCB", "requestKey": "tea-0001"}}
	thread, err := a.saveChat(ctx, owner, "", "", "60k trà sữa", aiProposal{Action: &act}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.writeWithTurn(ctx, owner, act.Name, act.Args, nil, nil, &act)
	if err != nil {
		t.Fatal(err)
	}
	c := out.(map[string]any)["card"].(financeCard)
	if *c.Amount != -60000 || c.Revision != 1 {
		t.Fatal(c)
	}
	for _, value := range []any{out, func() any {
		r, e := a.writeMCP(ctx, owner, act.Name, act.Args, nil)
		if e != nil {
			t.Fatal(e)
		}
		return r
	}()} {
		r := cardResult("record_transaction", value, nil).(map[string]any)
		view := r["structuredContent"].(map[string]any)
		dto := view["card"].(map[string]any)
		if len(view) != 1 || dto["id"] != c.ID || dto["amount"] != float64(-60000) || dto["status"] != "Đã ghi" {
			t.Fatal(view)
		}
	}
	turn := receiptTurn{Owner: owner, Thread: thread, Record: c.ID, Revision: 1, Text: "đổi thành 50k"}
	call := func(input receiptTurn, who string, status int) financeCard {
		t.Helper()
		raw, _ := json.Marshal(input)
		w := httptest.NewRecorder()
		a.receiptCommand(w, httptest.NewRequest("POST", "/api/v1/ai/receipt-turn", strings.NewReader(string(raw))), session{user: user{ID: who}})
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String(), input.Text)
		}
		var result struct{ Card financeCard }
		if status == 200 && (json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Card.ID != c.ID) {
			t.Fatal(w.Body.String())
		}
		return result.Card
	}
	call(turn, other, 400)
	wrong := turn
	wrong.Thread, _ = id()
	call(wrong, owner, 409)
	wrong = turn
	wrong.Record, _ = id()
	call(wrong, owner, 409)
	for _, step := range []struct {
		text, status string
		size         int
	}{{"đổi thành 50.000 ₫", "Đã sửa", 1}, {"xóa khoản vừa rồi", "Đã xóa", 0}, {"hoàn tác", "Đã khôi phục", 1}} {
		turn.Text = step.text
		for i := 0; i < 2; i++ {
			got := call(turn, owner, 200)
			if got.Revision != turn.Revision+1 || got.Status != step.status || *got.Amount != -50000 {
				t.Fatal(got)
			}
		}
		var rev int64
		var raw []byte
		var count int
		if err = a.db.QueryRow("SELECT revision,data FROM financial_states WHERE user_id=$1", owner).Scan(&rev, &raw); err != nil {
			t.Fatal(err)
		}
		d, err := finance.Decode(raw)
		if err != nil || rev != turn.Revision+1 || len(d.Transactions) != step.size || step.size == 1 && (d.Transactions[0].ID != c.ID || d.Transactions[0].Amount != 50000 || d.Transactions[0].Wallet != "VCB") {
			t.Fatal(err, d)
		}
		if err = a.db.QueryRow("SELECT jsonb_array_length(messages) FROM ai_chats WHERE id=$1", thread).Scan(&count); err != nil || int64(count) != rev*2 {
			t.Fatal(count, err)
		}
		turn.Revision = rev
	}
	// A confirmed AI proposal has a random request key, unlike a receipt shortcut.
	deletion := aiAction{Name: "void_financial_record", Args: map[string]any{"requestKey": "delete-tea-01", "kind": "transaction", "recordId": c.ID, "confirmed": true, "reason": "ghi nhầm"}}
	if _, err := a.saveChat(ctx, owner, thread, "", "Xóa trà sữa", aiProposal{Action: &deletion}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.writeWithTurn(ctx, owner, deletion.Name, deletion.Args, &turn.Revision, nil, &deletion); err != nil {
		t.Fatal(err)
	}
	turn.Revision++
	turn.Text = "hoàn tác"
	for range 2 {
		restored := call(turn, owner, 200)
		if restored.Status != "Đã khôi phục" || restored.Revision != turn.Revision+1 || *restored.Amount != -50000 {
			t.Fatal(restored)
		}
	}
	turn.Text = "xóa khoản vừa rồi"
	turn.Revision = 1
	call(turn, owner, 409)
}
