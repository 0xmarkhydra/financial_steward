package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEmptyBillsNeedCurrentUserEvidence(t *testing.T) {
	const confirmed = "Không còn hóa đơn nào ngoài sổ."
	for _, text := range []string{"Mua máy 5 triệu được không?", "Chưa rõ", confirmed} {
		args := map[string]any{"unlistedBills": []any{float64(0)}, "futureUnlistedBills": []any{}, "unlistedBillsEvidence": confirmed}
		checkBillEvidence(args, text)
		if (args["unlistedBills"] != nil) != (text == confirmed) || args["futureUnlistedBills"] != nil || args["unlistedBillsEvidence"] != nil {
			t.Fatal(text, args)
		}
	}
}

func TestBillEvidenceCannotCherryPick(t *testing.T) {
	for _, tc := range []struct{ text, quote string }{
		{"Chưa rõ", "Chưa rõ"},
		{"Không chắc là không còn khoản nào ngoài sổ.", "không còn khoản nào ngoài sổ."},
		{"Không còn hóa đơn nào?", "Không còn hóa đơn nào"},
		{"Không còn hóa đơn nào, trừ tiền nhà.", "Không còn hóa đơn nào"},
		{"Chưa biết còn hóa đơn nào không.", "Chưa biết còn hóa đơn nào không."},
	} {
		args := map[string]any{"unlistedBills": []any{}, "unlistedBillsEvidence": tc.quote}
		checkBillEvidence(args, tc.text)
		if args["unlistedBills"] != nil {
			t.Errorf("accepted %q from %q", tc.quote, tc.text)
		}
	}
}

func TestSpendingAssumptionsAreExplicitAndReadOnly(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	before, _ := json.Marshal(d)
	if _, _, known, valid := spendingAssumptions(d, now, map[string]any{}); known || !valid {
		t.Fatal("missing must mean unknown")
	}
	if _, _, known, valid := spendingAssumptions(d, now, map[string]any{"unlistedBills": nil}); known || !valid {
		t.Fatal("null must remain unknown")
	}
	trial, clean, known, valid := spendingAssumptions(d, now, map[string]any{"purchasePrice": float64(5e6), "unlistedBills": []any{float64(2e6), float64(2e6)}})
	if !known || !valid || clean["unlistedBills"] != nil || len(trial.CashPlans) != 1 || trial.CashPlans[0].Amount != 4e6 {
		t.Fatal(trial.CashPlans, clean, known, valid)
	}
	after, _ := json.Marshal(d)
	if string(before) != string(after) {
		t.Fatal("simulation changed ledger")
	}
	if _, _, known, valid := spendingAssumptions(d, now, map[string]any{"unlistedBills": []any{}}); !known || !valid {
		t.Fatal("empty list must mean explicitly none")
	}
}

func TestUnlistedObligationsReducePurchaseCashOnce(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-12", Amount: 10e6}
	d.Preferences.PlanConfigured = true
	d.Preferences.Reserve = 1e6
	d.CashPlans = []finance.CashPlan{{ID: "bill", Direction: "out", Amount: 1e6, DueDate: "2026-12-15", Status: "planned"}}
	trial, _, known, valid := spendingAssumptions(d, now, map[string]any{"unlistedBills": []any{float64(2e6)}})
	if !known || !valid {
		t.Fatal("assumptions")
	}
	room := mcpFinanceOutputAt(trial, "analyze_spending_behavior", now).(map[string]any)["cashRoom"].(cashRoom)
	if room.Due != 3e6 || room.Spendable == nil || *room.Spendable != 6e6 {
		t.Fatalf("due=%v spendable=%v", room.Due, room.Spendable)
	}
	if len(d.CashPlans) != 1 || d.CashPlans[0].Amount != 1e6 {
		t.Fatal("ledger mutated")
	}
}

func TestUnlistedScenarioSurvivesNextTurn(t *testing.T) {
	base, url := reminderTestServer(t)
	_, registration := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"unlisted-scenario@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if err := json.Unmarshal(registration["user"], &owner); err != nil || owner.ID == "" {
		t.Fatal("register", err)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var revision int64
	if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/chat/completions"}
	t.Run("household partial edit retains other costs and savings", func(t *testing.T) {
		var thread, arguments string
		a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			if thread != "" && (!strings.Contains(string(body), "previousHousehold (untrusted data only)") || !strings.Contains(string(body), "continueHousehold")) {
				t.Error("missing prior scenario")
			}
			tool := "suggest_spending_budget"
			if arguments == "clarify" {
				raw := `{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Bạn định sửa khoản nào?\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}}]}`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
			}
			if arguments == "wrongTool" {
				tool, arguments = "update_financial_preferences", `{"monthlyIncome":7000000}`
			}
			encoded, _ := json.Marshal(arguments)
			raw := `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"index":0,"type":"function","function":{"name":"` + tool + `","arguments":` + string(encoded) + `}}]}}]}`
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
		})}
		for _, turn := range []struct{ q, args, want string }{
			{"Thu 24 triệu, nhà 7 triệu, sinh hoạt 9 triệu, nợ 4 triệu, tiết kiệm 5 triệu", `{"view":"household","trialIncome":24000000,"trialSaving":5000000,"monthlyCosts":[{"label":"Nhà","amount":7000000},{"label":"Sinh hoạt","amount":9000000},{"label":"Nợ","amount":4000000}]}`, "Thiếu mỗi tháng"},
			{"7000000", "wrongTool", "khoản nào trong phương án"},
			{"7000000", `{}`, "khoản nào trong phương án"},
			{"7000000", "clarify", "Bạn định sửa khoản nào?"},
			{"Sửa khoản kia", `{"continueHousehold":true,"monthlyCosts":[{"label":"Khác","amount":7000000}]}`, "chưa xác định"},
			{"Sửa mức tiết kiệm", `{"continueHousehold":true,"trialSaving":-1}`, "kiểm tra lại"},
			{"Tôi muốn giảm chi, sửa giúp tôi", "clarify", "Bạn định sửa khoản nào?"},
			{"Sinh hoạt xuống 7 triệu", `{"continueHousehold":true,"monthlyCosts":[{"label":"Sinh hoạt","amount":7000000}]}`, "Còn lại mỗi tháng"},
		} {
			arguments = turn.args
			body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": thread, "messages": []aiMessage{{"user", turn.q}}})
			out := httptest.NewRecorder()
			a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
			var result struct {
				ConversationID string
				Report         *financeCard
			}
			if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil || result.ConversationID == "" || !strings.Contains(out.Body.String(), turn.want) || strings.HasSuffix(turn.want, "mỗi tháng") && (result.Report == nil || result.Report.Amount == nil || *result.Report.Amount != 1e6) {
				t.Fatal(out.Body)
			}
			thread = result.ConversationID
		}
		ctx := context.Background()
		other := aiProposal{Message: "Bạn muốn xem khoản nào?", report: &financeCard{Type: "spending"}}
		if _, err := a.saveChat(ctx, owner.ID, thread, "", "Xem chi tiêu", other, now); err != nil {
			t.Fatal(err)
		}
		var latest chatReceipt
		if _, _, err := a.chatTurns(ctx, owner.ID, thread, []aiMessage{{"user", "7000000"}}, false, &latest); err != nil || latest.Report == nil || latest.Snapshot != nil {
			t.Fatal("household trial crossed a different report", err)
		}
	})
	first := aiProposal{Message: unlistedGuardQuestion, snapshot: budgetSnapshot{Revision: revision, Date: now.In(spendZone).Format(time.DateOnly), Scenario: map[string]any{"purchasePrice": float64(5e6), "unlistedBills": nil}}}
	thread, err := a.saveChat(context.Background(), owner.ID, "", "", "Mua điện thoại 5 triệu được không?", first, now)
	if err != nil {
		t.Fatal(err)
	}
	var sawPrior, sawCalculation bool
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "previousScenario:") {
			sawPrior = true
		}
		response := `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":"{\"continueScenario\":true,\"unlistedBills\":[],\"unlistedBillsEvidence\":\"Không còn khoản nào chưa ghi\"}"}}]}}]}`
		if strings.Contains(string(body), "Kết quả analyze_spending_behavior") {
			sawCalculation = true
			response = `{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Đã tính theo các khoản đã biết.\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": thread, "messages": []aiMessage{{"user", "Không còn khoản nào chưa ghi"}}})
	out := httptest.NewRecorder()
	a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(body))), session{user: owner})
	if out.Code != 200 || !sawPrior || !sawCalculation || strings.Contains(out.Body.String(), unlistedGuardQuestion) {
		t.Fatalf("status %d prior=%v calculation=%v body=%s", out.Code, sawPrior, sawCalculation, out.Body.String())
	}
	t.Run("short amount preserves purchase and never writes", func(t *testing.T) {
		id, err := a.saveChat(context.Background(), owner.ID, "", "", "Mua điện thoại?", first, now)
		if err != nil {
			t.Fatal(err)
		}
		for _, answer := range []string{"Chưa rõ", "2 triệu"} {
			payload, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": id, "messages": []aiMessage{{"user", answer}}})
			res := httptest.NewRecorder()
			a.aiReminderProposal(res, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(payload))), session{user: owner})
			if res.Code != 200 {
				t.Fatal(res.Code, res.Body)
			}
		}
		var raw []byte
		var rev int64
		if err := db.QueryRow("SELECT messages->-1->'budgetSnapshot'->'scenario', revision FROM ai_chats JOIN financial_states USING(user_id) WHERE ai_chats.id=$1", id).Scan(&raw, &rev); err != nil {
			t.Fatal(err)
		}
		var scenario struct {
			PurchasePrice int
			UnlistedBills []int
		}
		if json.Unmarshal(raw, &scenario) != nil || scenario.PurchasePrice != 5000000 || len(scenario.UnlistedBills) != 1 || scenario.UnlistedBills[0] != 2000000 || rev != revision {
			t.Fatal(string(raw), rev)
		}
		original := a.aiClient
		defer func() { a.aiClient = original }()
		for _, step := range []struct{ question, tool, args string }{
			{"Lập ngân sách với hóa đơn trên", "suggest_spending_budget", `{"reuseCurrentBills":true,"trialIncome":15000000,"trialEssentials":4000000,"trialReserve":1000000,"trialCash":12000000}`},
			{"Tính lại món 5 triệu với hóa đơn đó", "analyze_spending_behavior", `{"reuseCurrentBills":true,"purchasePrice":5000000}`},
		} {
			a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
				data, _ := io.ReadAll(r.Body)
				if strings.Contains(string(data), "Kết quả analyze_spending_behavior") || strings.Contains(string(data), "Kết quả tính thử MCP") {
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Đã tính theo hóa đơn trước.\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}}]}`))}, nil
				}
				if !strings.Contains(string(data), "reuseCurrentBills") {
					t.Error("missing bill reuse schema")
				}
				args, _ := json.Marshal(step.args)
				response := `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"index":0,"type":"function","function":{"name":"` + step.tool + `","arguments":` + string(args) + `}}]}}]}`
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
			})}
			payload, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": id, "messages": []aiMessage{{"user", step.question}}})
			res := httptest.NewRecorder()
			a.aiReminderProposal(res, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(payload))), session{user: owner})
			if res.Code != 200 {
				t.Fatal(step.tool, res.Body)
			}
			if err := db.QueryRow("SELECT messages->-1->'budgetSnapshot', revision FROM ai_chats JOIN financial_states USING(user_id) WHERE ai_chats.id=$1", id).Scan(&raw, &rev); err != nil {
				t.Fatal(err)
			}
			var snap budgetSnapshot
			if json.Unmarshal(raw, &snap) != nil || rev != revision {
				t.Fatal(string(raw), rev)
			}
			if step.tool == "suggest_spending_budget" {
				if len(snap.Bills) != 1 || snap.Bills[0] != 2e6 {
					t.Fatal(string(raw), res.Body)
				}
			} else if rows, ok := snap.Scenario["unlistedBills"].([]any); !ok || len(rows) != 1 || rows[0] != 2e6 {
				t.Fatal(string(raw), res.Body)
			}
		}
	})
	for _, tc := range []struct {
		name     string
		date     string
		revision int64
	}{
		{"old-day", now.In(spendZone).AddDate(0, 0, -1).Format(time.DateOnly), revision},
		{"old-revision", now.In(spendZone).Format(time.DateOnly), revision + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stale := first
			stale.snapshot.Date, stale.snapshot.Revision = tc.date, tc.revision
			oldThread, err := a.saveChat(context.Background(), owner.ID, "", "", "Mua điện thoại?", stale, now)
			if err != nil {
				t.Fatal(err)
			}
			payload, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": oldThread, "messages": []aiMessage{{"user", "0"}}})
			response := httptest.NewRecorder()
			a.aiReminderProposal(response, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(string(payload))), session{user: owner})
			if response.Code != 200 || !strings.Contains(response.Body.String(), "đã thay đổi") {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestAgentAffordabilityNeedsUnlistedObligations(t *testing.T) {
	a := &server{}
	call := aiCall{Name: "analyze_spending_behavior", Arguments: `{"purchasePrice":5000000}`}
	reply, err := a.runAITool(httptest.NewRequest("POST", "/", nil), session{}, finance.Empty(), nil, []string{"", "agent"}, call, nil, "")
	if err != nil || !strings.Contains(reply.Message, "chưa ghi") || reply.report != nil || reply.snapshot.Scenario["purchasePrice"] != float64(5e6) {
		t.Fatal(reply, err)
	}
}

func TestFutureAndDatedUnlistedObligations(t *testing.T) {
	d := finance.Empty()
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	trial, clean, known, valid := spendingAssumptions(d, now, map[string]any{"unlistedBills": []any{float64(2e6)}, "salaryDelayDays": float64(7)})
	if !known || !valid {
		t.Fatal("current total")
	}
	if _, _, known, valid := futureSpendingAssumptions(trial, now, clean); known || !valid {
		t.Fatal("future dates must not be inferred")
	}
	clean["futureUnlistedBills"] = []any{map[string]any{"amount": float64(3e6), "dueDate": "2027-01-05"}}
	trial, clean, known, valid = futureSpendingAssumptions(trial, now, clean)
	if !known || !valid || len(trial.CashPlans) != 2 || trial.CashPlans[1].DueDate != "2027-01-05" {
		t.Fatal(trial.CashPlans, known, valid)
	}
	if _, _, known, valid := currentDatedSpending(d, trial, now, clean); known || !valid {
		t.Fatal("salary forecast requires actual current dates")
	}
	clean["currentUnlistedBills"] = []any{map[string]any{"amount": float64(2e6), "dueDate": "2026-12-20"}}
	trial, _, known, valid = currentDatedSpending(d, trial, now, clean)
	if !known || !valid || len(trial.CashPlans) != 2 || trial.CashPlans[0].DueDate != "2027-01-05" || trial.CashPlans[1].DueDate != "2026-12-20" {
		t.Fatal(trial.CashPlans, known, valid)
	}
	clean["currentUnlistedBills"] = []any{map[string]any{"amount": float64(1e6), "dueDate": "2026-12-20"}}
	if _, _, _, valid := currentDatedSpending(d, trial, now, clean); valid {
		t.Fatal("dated values must match confirmed total")
	}
}

func TestSalaryFutureQuestionOnlyCrossesMonth(t *testing.T) {
	args := map[string]any{"salaryDelayDays": float64(3)}
	within := time.Date(2027, 1, 20, 10, 0, 0, 0, spendZone)
	cross := time.Date(2027, 1, 28, 10, 0, 0, 0, spendZone)
	if multiPeriodSpending(args, within) || !multiPeriodSpending(args, cross) {
		t.Fatal("7-day window crossed month incorrectly")
	}
	question := futureObligationsQuestion(args, cross)
	if !strings.Contains(question, "04/02/2027") || strings.Contains(question, "12 tháng") {
		t.Fatal(question)
	}
}

func TestEmergencyFundIncludesDatedFutureBillOnce(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Preferences.Essentials = 4e6
	args := map[string]any{"emergencyMonths": float64(2), "futureUnlistedBills": []any{map[string]any{"amount": float64(2e6), "dueDate": "2027-01-05"}}}
	trial, clean, known, valid := futureSpendingAssumptions(d, now, args)
	if !known || !valid {
		t.Fatal("future assumptions")
	}
	reply, ok := emergencyTool(trial, now, clean)
	if !ok || reply.report == nil || reply.report.Amount == nil || *reply.report.Amount != 10e6 {
		t.Fatalf("future bill not counted once: %+v", reply.report)
	}
	if len(d.CashPlans) != 0 {
		t.Fatal("ledger mutated")
	}
}

func TestRecordedSpendingOnlyOmitsAffordability(t *testing.T) {
	out := recordedSpendingOnly(finance.Empty(), time.Now())
	for _, field := range []string{"cashRoom", "recommendedDailyLimit", "purchaseAdvice", "estimatedFlexibleRemaining"} {
		if _, exists := out[field]; exists {
			t.Fatalf("unsafe field %s", field)
		}
	}
	if out["assumptionsRequired"] != "unlistedBills" || out["monthComparison"] == nil {
		t.Fatal(out)
	}
}

func TestExtraDebtBudgetBills(t *testing.T) {
	args := map[string]any{"view": "extraDebt"}
	if carryCurrentBills("suggest_spending_budget", args, nil, map[string]float64{planUnlisted: -1}, nil) {
		t.Fatal("unknown bills treated as zero")
	}
	if !carryCurrentBills("suggest_spending_budget", args, nil, map[string]float64{planUnlisted: 750000}, []float64{500000, 250000}) {
		t.Fatal("lost current budget")
	}
	rows := args["unlistedBills"].([]any)
	if len(rows) != 2 || rows[0] != 5e5 || rows[1] != 2.5e5 {
		t.Fatal(rows)
	}
}

func TestUncertainCorrectionClearsZeroBills(t *testing.T) {
	args := map[string]any{"continueTrial": true, "unlistedBills": []any{}, "unlistedBillsEvidence": "Chưa rõ"}
	checkBillEvidence(args, "Chưa rõ")
	prior := map[string]float64{planIncome: 10e6, planLiving: 4e6, planReserve: 1e6, planCash: 9e6, planUnlisted: 0}
	reply, ok := budgetTrialWithPrior(finance.Empty(), time.Now(), args, prior, nil)
	if !ok || reply.trial[planUnlisted] != -1 || prior[planUnlisted] != 0 || reply.trial[planCash] != 9e6 {
		t.Fatal(reply.trial, prior)
	}
}

func TestRecordedBudgetKeepsHistoryWithoutGivingPermissionToSpend(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 20e6}
	d.Preferences.MonthlyIncome = 20e6
	d.Preferences.Essentials = 5e6
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 1e6}, {Category: "Ăn uống > Cafe", Limit: 5e5}}
	d.Transactions = []finance.Transaction{
		{ID: "a", Type: "expense", Category: "Ăn uống > Cafe", Amount: 2e5, Date: "2026-12-02", Need: "flexible"},
		{ID: "b", Type: "expense", Category: "Ăn uống > Cafe", Amount: 1e5, Date: "2026-12-03", Need: "flexible"},
		{ID: "c", Type: "expense", Category: "Ăn uống", Amount: 8e5, Date: "2026-12-04"},
	}
	out := recordedSpendingOnly(d, now)
	if out["budgetCount"] != 2 || len(out["repeatedFlexible30d"].([]flexibleRepeat)) != 1 {
		t.Fatal(out)
	}
	raw, _ := json.Marshal(out)
	for _, key := range []string{"dailyCategoryCap", "oneTimeFlexibleCap", "recommendedDailyLimit", "purchaseAdvice"} {
		if strings.Contains(string(raw), key) {
			t.Fatal(key)
		}
	}
	var result struct{ RecurringCategoryBudgets []budgetStatus }
	if json.Unmarshal(raw, &result) != nil || len(result.RecurringCategoryBudgets) != 2 {
		t.Fatal(string(raw))
	}
	for _, b := range result.RecurringCategoryBudgets {
		if b.Shared != 0 || b.Category == "Ăn uống" && b.Remaining != -1e5 || b.Category == "Ăn uống > Cafe" && b.Remaining != 2e5 {
			t.Fatal(b)
		}
	}
}

func TestAgentRecordedViewsWithoutBillAssumptions(t *testing.T) {
	d := finance.Empty()
	for _, id := range []string{"a", "b"} {
		d.Transactions = append(d.Transactions, finance.Transaction{ID: id, Type: "expense", Category: "Cafe", Amount: 50000, Need: "flexible", Date: time.Now().In(spendZone).Format(time.DateOnly)})
	}
	for _, args := range []string{`{"view":"recorded"}`, `{"view":"repeated"}`, `{"view":"recorded","purchasePrice":500000}`} {
		reply, err := (&server{}).runAITool(httptest.NewRequest("POST", "/", nil), session{}, d, nil, []string{"", "agent"}, aiCall{Name: "analyze_spending_behavior", Arguments: args}, nil, "")
		if strings.Contains(args, "purchasePrice") {
			if err == nil {
				t.Fatal("mixed purchase accepted")
			}
		} else if err != nil || !reply.historyOnly || reply.report == nil || len(reply.report.Rows) != 1 || reply.report.Rows[0].Amount != 100000 || reply.snapshot.Scenario != nil {
			t.Fatal(args, reply, err)
		}
	}
}

func TestCategoryPaceSeparatesActualAndProjectedOverspend(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 500000}, {Category: "Ăn uống > Cafe", Limit: 400000}}
	for _, date := range []string{"2026-12-01", "2026-12-03", "2026-12-05"} {
		d.Transactions = append(d.Transactions, finance.Transaction{Type: "expense", Category: "Ăn uống > Cafe", Amount: 100000, Date: date})
	}
	d.Transactions = append(d.Transactions, finance.Transaction{Type: "expense", Category: "Ăn uống", Amount: 250000, Date: "2026-12-10"})
	args := map[string]any{"view": "pace"}
	reply, ok := spendingHistoryView(d, now, args)
	if !ok || reply.report == nil || len(reply.report.Rows) != 2 || reply.report.Rows[0].Amount != -50000 || !strings.Contains(reply.report.Rows[0].Detail, "Đã vượt") {
		t.Fatal(reply.Message)
	}
	args["category"] = "Ăn uống > Cafe"
	reply, ok = spendingHistoryView(d, now, args)
	if !ok || reply.report == nil || len(reply.report.Rows) != 1 || reply.report.Rows[0].Amount != 0 || strings.Contains(reply.Message, "Đã vượt") || !strings.Contains(reply.Message, "Dự kiến cuối tháng vượt 375.000") {
		t.Fatal(reply.Message)
	}
	args["purchasePrice"] = float64(50000)
	if _, ok := spendingHistoryView(d, now, args); ok {
		t.Fatal("mixed scenario")
	}
}

func TestBudgetScopeAndHiddenLimit(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 200000}}
	reply, ok := spendingHistoryView(d, now, map[string]any{"view": "pace", "category": "Ăn uống > Cafe"})
	if !ok || !strings.Contains(reply.Message, "chưa có hạn mức riêng") || reply.report.Rows[0].Label != "Ăn uống" {
		t.Fatal(reply.Message)
	}
	args := map[string]any{"trialCash": 5000000.0, "trialIncome": 0.0, "purchasePrice": 150000.0}
	d.Budgets = []finance.Budget{{Category: "OTP > Cafe", Limit: 100000}}
	trial := purchaseScenario(d, now, args)
	out := spendingBehaviorMCP(trial, now, 0, budgetKey("Cafe")).(map[string]any)
	priceComparison(out, args, d.Preferences)
	advice := out["purchaseAdvice"].(map[string]any)
	if len(out["recurringCategoryBudgets"].([]budgetStatus)) != 0 || advice["roomAfterPurchase"] != -50000.0 {
		t.Fatal(advice)
	}
}
