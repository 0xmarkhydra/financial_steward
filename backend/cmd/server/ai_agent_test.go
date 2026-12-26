package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func streamCalls(calls ...aiCall) string {
	var rows []any
	for i, c := range calls {
		rows = append(rows, map[string]any{"index": i, "type": "function", "function": c})
	}
	raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": rows}, "finish_reason": "tool_calls"}}})
	return "data: " + string(raw) + "\n\n"
}

func streamText(text string) string {
	raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": text}, "finish_reason": "stop"}}})
	return "data: " + string(raw) + "\n\n"
}

type agentRequest struct {
	Messages []struct {
		Role, Content string
		ToolCallID    string `json:"tool_call_id"`
		ToolCalls     []struct {
			ID       string
			Function aiCall
		} `json:"tool_calls"`
	}
	ToolChoice string `json:"tool_choice"`
	Parallel   bool   `json:"parallel_tool_calls"`
	Tools      []any
}

// runAgent plays one model turn per entry of steps against a small real book.
func runAgent(t *testing.T, question string, seen map[string]string, steps ...func(agentRequest) string) (aiProposal, error, string) {
	t.Helper()
	now := time.Now()
	today := now.In(spendZone).Format(time.DateOnly)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Amount: 5e6, Date: today}
	d.Debts = []finance.Debt{{ID: "loan-1", Kind: "bank", Name: "Shinhan", Balance: 3e6, CreatedAt: today}}
	step := 0
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		var req agentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if step >= len(steps) {
			t.Fatal("model called too often")
		}
		body := steps[step](req)
		step++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	messages := []aiMessage{{"user", question}}
	loop := &agentLoop{done: map[string]bool{}, read: (&server{}).agentReader(context.Background(), "owner", d, 7, messages, seen, now, nil)}
	var visible strings.Builder
	p, err := aiConversation(context.WithValue(context.Background(), agentLoopKey{}, loop), client, "https://example.invalid/chat/completions", "k", "m", messages,
		func(s string) error { visible.WriteString(s); return nil }, "", nil, "", "agent")
	if step != len(steps) {
		t.Fatalf("used %d of %d model steps", step, len(steps))
	}
	return p, err, visible.String()
}

func TestAgentReadsSeveralToolsThenAnswers(t *testing.T) {
	seen := map[string]string{}
	p, err, visible := runAgent(t, "Mình còn bao nhiêu tiền, nợ ai, trả hết thì còn lại bao nhiêu?", seen,
		func(r agentRequest) string {
			if !r.Parallel || !strings.Contains(r.Messages[0].Content, "Chế độ trợ lý") {
				t.Error("agent mode is off")
			}
			return streamCalls(aiCall{Name: "query_balance", Arguments: "{}"}, aiCall{Name: "list_financial_records", Arguments: `{"kind":"debt"}`})
		},
		func(r agentRequest) string {
			n := len(r.Messages)
			ask, cash, debt := r.Messages[n-3], r.Messages[n-2], r.Messages[n-1]
			if ask.Role != "assistant" || len(ask.ToolCalls) != 2 || cash.Role != "tool" || cash.ToolCallID != ask.ToolCalls[0].ID || debt.ToolCallID != ask.ToolCalls[1].ID {
				t.Fatalf("tool transcript: %+v", r.Messages[1:])
			}
			if !strings.Contains(cash.Content, "5.000.000") || !strings.Contains(debt.Content, "Shinhan") || len(r.Tools) < 20 {
				t.Fatal(cash.Content, debt.Content, len(r.Tools))
			}
			return streamText("Còn 5 triệu, nợ Shinhan 3 triệu, trả hết còn 2 triệu.")
		})
	if err != nil || p.call != nil || !strings.Contains(p.Message, "còn 2 triệu") || visible != p.Message {
		t.Fatal(p, err, visible)
	}
	if seen["loan-1"] == "" {
		t.Fatal("a record read in the loop must be usable for a later proposal")
	}
}

func TestAgentCorrectsBadArguments(t *testing.T) {
	p, err, _ := runAgent(t, "Xem nợ giúp mình", map[string]string{},
		func(agentRequest) string {
			return streamCalls(aiCall{Name: "list_financial_records", Arguments: `{"kind":"nothing"}`})
		},
		func(r agentRequest) string {
			if got := r.Messages[len(r.Messages)-1].Content; !strings.Contains(got, "Tra cứu chưa chạy") {
				t.Fatal(got)
			}
			return streamCalls(aiCall{Name: "list_financial_records", Arguments: `{"kind":"debt"}`})
		},
		func(agentRequest) string { return streamText("Bạn nợ Shinhan 3 triệu.") })
	if err != nil || p.Message == "" {
		t.Fatal(p, err)
	}
}

func TestAgentWritesOnlyLeaveTheLoopAlone(t *testing.T) {
	write := aiCall{Name: "record_debt_payment", Arguments: `{"debtId":"loan-1","principal":1000000,"interest":0,"fee":0}`}
	p, err, _ := runAgent(t, "Trả Shinhan 1 triệu gốc", map[string]string{},
		func(agentRequest) string {
			return streamCalls(aiCall{Name: "list_financial_records", Arguments: `{"kind":"debt"}`}, write)
		},
		func(r agentRequest) string {
			if got := r.Messages[len(r.Messages)-1].Content; !strings.Contains(got, "sổ chưa thay đổi") {
				t.Fatal(got)
			}
			return streamCalls(write)
		})
	if err != nil || p.call == nil || *p.call != write || p.Action != nil {
		t.Fatal(p, err)
	}
}

func TestAgentStopsAndFallsBack(t *testing.T) {
	// The last allowed step must answer instead of calling more tools.
	var steps []func(agentRequest) string
	for i := range agentSteps {
		steps = append(steps, func(r agentRequest) string {
			if r.ToolChoice != "" {
				t.Error("tools closed too early")
			}
			return streamCalls(aiCall{Name: "list_financial_records", Arguments: fmt.Sprintf(`{"kind":"transaction","limit":%d}`, i+1)})
		})
	}
	steps = append(steps, func(r agentRequest) string {
		if r.ToolChoice != "none" {
			t.Error("loop did not close")
		}
		return streamText("Chưa có giao dịch.")
	})
	if p, err, _ := runAgent(t, "Tìm giúp mình", map[string]string{}, steps...); err != nil || p.Message == "" {
		t.Fatal(p, err)
	}
	// A broken reply after a balance lookup still yields the fixed balance report.
	p, err, _ := runAgent(t, "Mình còn bao nhiêu và có ổn không?", map[string]string{},
		func(agentRequest) string { return streamCalls(aiCall{Name: "query_balance", Arguments: "{}"}) },
		func(agentRequest) string { return "data: {\"error\":{\"message\":\"x\"}}\n\n" })
	if err != nil || p.call == nil || p.call.Name != "query_balance" {
		t.Fatal(p, err)
	}
	// So does a model that keeps repeating a lookup it already has.
	same := func(agentRequest) string { return streamCalls(aiCall{Name: "query_balance", Arguments: "{}"}) }
	if p, err, _ = runAgent(t, "Còn bao nhiêu?", map[string]string{}, same, same); err != nil || p.call == nil {
		t.Fatal(p, err)
	}
}

func TestAgentScenarioEditsKeepTheirChecks(t *testing.T) {
	read := (&server{}).agentReader(context.Background(), "owner", finance.Empty(), 1, []aiMessage{{"user", "x"}}, map[string]string{}, time.Now(), nil)
	for _, c := range []aiCall{
		{Name: "analyze_spending_behavior", Arguments: `{"continueScenario":true}`},
		{Name: "suggest_spending_budget", Arguments: `{"trialIncome":1}`},
		{Name: "spending_alert", Arguments: `{"operation":"set","period":"day","amount":1}`},
		{Name: "list_upcoming_payments", Arguments: `{"paymentStatus":"paid"}`},
		{Name: "set_current_balance", Arguments: `{"amount":1}`},
		{Name: "record_transaction", Arguments: `{}`},
		{Name: "propose_reminder", Arguments: `{}`},
	} {
		if _, ok := read(c); ok {
			t.Error("must leave the loop:", c.Name, c.Arguments)
		}
	}
}
