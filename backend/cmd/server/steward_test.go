package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

type modelFunc func(*http.Request) (*http.Response, error)

func (f modelFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func modelCall(name string, args any) string {
	raw, _ := json.Marshal(args)
	delta, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "delta": map[string]any{"tool_calls": []any{
		map[string]any{"index": 0, "function": map[string]string{"name": name, "arguments": string(raw)}}}}}}})
	return "data: " + string(delta) + "\n\ndata: [DONE]\n"
}

func stewardBook(day string) finance.Data {
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 9000000}
	d.CashPlans = []finance.CashPlan{
		{ID: "rent", Title: "Tiền nhà", Amount: 8000000, Direction: "out", DueDate: day, Status: "planned"},
		{ID: "power", Title: "Tiền điện", Amount: 500000, Direction: "out", DueDate: day, Status: "planned"},
	}
	d.Transactions = []finance.Transaction{{ID: "paid", Date: day, Type: "expense", Amount: 8000000, Category: "Nhà ở > Tiền nhà"}}
	return d
}

func TestStewardLimits(t *testing.T) {
	const day, today = "2026-12-29", "2026-12-31"
	d := stewardBook(day)
	closed, err := linkPaidPlans(&d, []stewardLink{{"rent", "paid"}}, today)
	if err != nil || len(closed) != 1 || d.CashPlans[0].LinkedTransactionID != "paid" || d.CashPlans[0].CompletedAt != day || d.CashPlans[1].Status != "planned" {
		t.Fatal(err, d.CashPlans)
	}
	// The user puts the plan back; the same record cannot close it again.
	d.CashPlans = append(d.CashPlans, stewardBook(day).CashPlans[0])
	d.CashPlans[2].ID = "again"
	if _, err := linkPaidPlans(&d, []stewardLink{{"again", "paid"}}, today); err == nil {
		t.Fatal("overruled the user")
	}
	for name, c := range map[string]struct {
		links  []stewardLink
		change func(*finance.Data)
	}{
		"nothing":      {nil, nil},
		"unknown plan": {[]stewardLink{{"x", "paid"}}, nil},
		"unknown pay":  {[]stewardLink{{"rent", "x"}}, nil},
		"empty pay":    {[]stewardLink{{"rent", ""}}, nil},
		"other amount": {[]stewardLink{{"power", "paid"}}, nil},
		"used twice":   {[]stewardLink{{"rent", "paid"}, {"power", "paid"}}, func(d *finance.Data) { d.CashPlans[1].Amount = 8000000 }},
		"incoming":     {[]stewardLink{{"rent", "paid"}}, func(d *finance.Data) { d.CashPlans[0].Direction = "in" }},
		"cancelled":    {[]stewardLink{{"rent", "paid"}}, func(d *finance.Data) { d.CashPlans[0].Status = "cancelled" }},
		"income":       {[]stewardLink{{"rent", "paid"}}, func(d *finance.Data) { d.Transactions[0].Type = "income" }},
		"future":       {[]stewardLink{{"rent", "paid"}}, func(d *finance.Data) { d.Transactions[0].Date = "2027-01-02" }},
		"other period": {[]stewardLink{{"rent", "paid"}}, func(d *finance.Data) { d.CashPlans[0].DueDate = "2027-03-29" }},
	} {
		d := stewardBook(day)
		if c.change != nil {
			c.change(&d)
		}
		before, _ := json.Marshal(d)
		_, err := linkPaidPlans(&d, c.links, today)
		if after, _ := json.Marshal(d); err == nil || string(after) != string(before) {
			t.Error(name, "was allowed or changed the book")
		}
	}
	for message, bad := range map[string]bool{
		"Trả 2.350.000 ₫, dư 14.813 ₫": false, "Tổng 4.685.187 ₫": false, "Còn thiếu 7.777.777 ₫": true, "Kỳ 01/2027": false, "": false,
	} {
		if got := inventedMoney(message, `{"a":2350000,"b":2335187}`); (got != "") != bad {
			t.Error(message, got)
		}
	}
	if validateExtra(stewardClose, map[string]any{"requestKey": "outside-agent"}) == nil {
		t.Fatal("outside agents must not call the steward's own write")
	}
	for _, raw := range stewardTooling() {
		name := raw.(map[string]any)["function"].(map[string]any)["name"].(string)
		if name != stewardFinish && (agentWrite(name) || !agentReads(name)) {
			t.Error("background model was given", name)
		}
	}
}

func TestStewardReview(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"steward@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	var token string
	if json.Unmarshal(reg["user"], &owner) != nil || json.Unmarshal(reg["token"], &token) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var replies, asked []string
	a := &server{db: db, aiKey: "k", aiModel: "m", aiEndpoint: "https://api.openai.com/v1/chat/completions"}
	a.aiClient = &http.Client{Transport: modelFunc(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, string(body))
		if len(replies) == 0 {
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
		}
		next := replies[0]
		replies = replies[1:]
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(next)), Header: http.Header{}}, nil
	})}
	ctx, now := context.Background(), time.Now().In(spendZone)
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, spendZone)
	day := now.AddDate(0, 0, -2).Format(time.DateOnly)
	raw, _ := json.Marshal(stewardBook(day))
	if _, err := db.Exec("UPDATE financial_states SET data=$1,revision=1,updated_at=$3 WHERE user_id=$2", raw, owner.ID, noon); err != nil {
		t.Fatal(err)
	}
	round := func(at time.Time, want, requests int) {
		t.Helper()
		asked = nil
		if n, err := a.tendBooks(ctx, at); err != nil || n != want || len(asked) != requests {
			t.Fatal(n, err, len(asked))
		}
	}
	idle := noon.Add(time.Hour)
	round(idle, 0, 0) // No permission, no request.
	if code, _ := reminderRequest(t, base, "PUT", "/api/v1/proactive", token, `{"ai":"someone else"}`); code != 428 {
		t.Fatal("accepted another provider", code)
	}
	if _, err := db.Exec("UPDATE users SET agent_ai=$1 WHERE id=$2", a.aiProvider(), owner.ID); err != nil {
		t.Fatal(err)
	}
	round(noon.Add(time.Minute), 0, 0)  // Being edited.
	round(noon.Add(-6*time.Hour), 0, 0) // Night.

	// The model reads, is corrected on a wrong link, then closes and asks.
	replies = []string{
		modelCall("list_financial_records", map[string]any{"kind": "cash_plan"}),
		modelCall(stewardFinish, stewardReview{Close: []stewardLink{{"power", "paid"}}}),
		modelCall(stewardFinish, stewardReview{Message: "Còn thiếu 7.777.777 ₫"}),
		modelCall(stewardFinish, stewardReview{Close: []stewardLink{{"rent", "paid"}}, Message: "Tiền điện 500.000 ₫ đã trả chưa?"}),
	}
	round(idle, 1, 4)
	if !strings.Contains(asked[1], "Tiền điện") || !strings.Contains(asked[2], "does not match") || !strings.Contains(asked[3], "7.777.777") {
		t.Fatal("model did not see its results")
	}
	var revision int64
	if err := db.QueryRow("SELECT data,revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&raw, &revision); err != nil {
		t.Fatal(err)
	}
	after, err := finance.Decode(raw)
	if err != nil || revision != 2 || after.CashPlans[0].Status != "completed" || after.CashPlans[1].Status != "planned" || len(after.Transactions) != 1 {
		t.Fatal(revision, err, after.CashPlans)
	}
	var journal int
	if err := db.QueryRow("SELECT count(*) FROM financial_journal WHERE user_id=$1 AND revision=2 AND event_type='cash_plan'", owner.ID).Scan(&journal); err != nil || journal != 1 {
		t.Fatal("journal", journal, err)
	}
	_, chat := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+owner.ID, token, "")
	if text := string(chat["messages"]); !strings.Contains(text, "tự đóng lịch") || !strings.Contains(text, "Tiền điện 500.000") || strings.Count(text, `"proactive"`) != 1 {
		t.Fatal(text)
	}
	round(idle, 0, 0) // Its own change is not reviewed again.

	// A failed model says nothing and is tried again later, up to the daily cap.
	if _, err := db.Exec("UPDATE financial_states SET revision=3,updated_at=$2 WHERE user_id=$1", owner.ID, noon); err != nil {
		t.Fatal(err)
	}
	if n, err := a.tendBooks(ctx, idle); err == nil || n != 0 {
		t.Fatal("model failure hidden", n)
	}
	replies = []string{modelCall(stewardFinish, stewardReview{})}
	round(idle, 0, 1)
	if !strings.Contains(asked[0], "tự đóng lịch") {
		t.Fatal("model does not remember what it said")
	}
	// Right after a save it may only report.
	replies = []string{
		modelCall(stewardFinish, stewardReview{Close: []stewardLink{{"power", "paid"}}}),
		modelCall(stewardFinish, stewardReview{Message: "Khoản này ghi hai lần?"}),
	}
	if ok, err := a.tendBook(ctx, owner.ID, noon, false); err != nil || !ok {
		t.Fatal(ok, err)
	}
	// Permission withdrawn: nothing is sent any more.
	if code, body := reminderRequest(t, base, "PUT", "/api/v1/proactive", token, `{"ai":""}`); code != 200 || string(body["enabled"]) != "true" {
		t.Fatal(code, body)
	}
	round(idle.AddDate(0, 0, 1), 0, 0)
	asked = nil
	if ok, err := a.tendBook(ctx, owner.ID, noon, false); err != nil || ok || len(asked) != 0 {
		t.Fatal("ran without permission", ok, err)
	}
}
