package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestTypedCurrency(t *testing.T) {
	usd := bookCurrencies["USD"]
	for in, want := range map[string]string{
		"ăn trưa $12.50":                     "ăn trưa 1.250 ₫",
		"ăn trưa 12.5":                       "ăn trưa 1.250 ₫",
		"ăn trưa 12,5 usd hôm nay":           "ăn trưa 1.250 ₫ hôm nay",
		"ăn trưa 12":                         "ăn trưa 1.200 ₫",
		"ăn trưa 12, cà phê 5":               "ăn trưa 1.200 ₫, cà phê 500 ₫",
		"đổi thành 15":                       "đổi thành 1.500 ₫",
		"lương 2000":                         "lương 200.000 ₫",
		"nhận lương 3,250.75":                "nhận lương 325.075 ₫",
		"thuê nhà 2k usd":                    "thuê nhà 200.000 ₫",
		"thuê nhà $2k":                       "thuê nhà 200.000 ₫",
		"tiết kiệm 50k":                      "tiết kiệm 5.000.000 ₫",
		"mua laptop $1,299.99 hôm qua":       "mua laptop 129.999 ₫ hôm qua",
		"mua 2 áo $30":                       "mua 2 áo 3.000 ₫",
		"trả 20 đô la":                       "trả 2.000 ₫",
		"mua 2 áo":                           "mua 2 áo",
		"kỳ 3":                               "kỳ 3",
		"tháng 12 năm 2026":                  "tháng 12 năm 2026",
		"Ghi giao dịch ngày 2026-12-27: phở": "Ghi giao dịch ngày 2026-12-27: phở",
		"ngày 25/12/2026 chi 9.99":           "ngày 25/12/2026 chi 999 ₫",
		"lúc 14:30":                          "lúc 14:30",
		"lãi 12.5%/năm":                      "lãi 12.5%/năm",
		"vay trong 3.5 năm":                  "vay trong 3.5 năm",
		"12 usdt":                            "12 usdt",
		"tài khoản 0123456789":               "tài khoản 0123456789",
		"2":                                  "2",
		"tôi còn bao nhiêu cho 3":            "tôi còn bao nhiêu cho 300 ₫",
		"còn đủ cho 3 không?":                "còn đủ cho 3 không?",
	} {
		if got := usd.typed(in, true); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	if got := usd.typedReply("12", "Bữa này hết bao nhiêu tiền?"); got != "1.200 ₫" {
		t.Error(got)
	}
	if got := usd.typedReply("2", "Bạn chọn khoản nào?"); got != "2" {
		t.Error(got)
	}
	for code, in := range map[string]string{"EUR": "cà phê 3,20 €", "CNY": "吃饭 3.2元", "RUB": "кофе 3,20 руб"} {
		if got := bookCurrencies[code].typed(in, true); !strings.HasSuffix(got, "320 ₫") {
			t.Error(code, got)
		}
	}
	if got := bookCurrencies["RUB"].typed("аренда 45 000 руб.", true); got != "аренда 4.500.000 ₫" {
		t.Error(got)
	}
}

func TestCurrencyTextRoundTrip(t *testing.T) {
	for code, want := range map[string]string{"USD": "$1,250.05", "EUR": "€1,250.05", "CNY": "¥1,250.05", "RUB": "1,250.05 ₽"} {
		c := bookCurrencies[code]
		if got := c.text("Đã chi **" + vnd(125005) + "** VND"); got != "Đã chi **"+want+"** "+code {
			t.Error(got)
		}
		for _, n := range []float64{1, 10, 100, 99, 1250, 120000, 123456789} {
			if got := c.typed(c.text(vnd(n)), false); got != vnd(n) {
				t.Error(code, n, got)
			}
		}
	}
	if got := bookCurrencies["USD"].forModel(`x {"amount":1250,"count":3,"cumulativeNetByMonth":[100,-250,0],"byDay":{"2026-12-01":999}}`, false); got != `x {"amount":12.5,"count":3,"cumulativeNetByMonth":[1,-2.5,0],"byDay":{"2026-12-01":9.99}}` {
		t.Error(got)
	}
	call := aiCall{Arguments: `{"amount":12.5,"dueDay":5,"items":[{"amount":0.1}],"confirmed":true,"limit":25,"vndPerUnit":"1.055"}`}
	bookCurrencies["USD"].call(&call)
	if call.Arguments != `{"amount":1250,"confirmed":true,"dueDay":5,"items":[{"amount":10}],"limit":25,"vndPerUnit":"105.5"}` {
		t.Error(call.Arguments)
	}
}

// Every numeric field a tool returns or accepts is either money or listed in
// plainNumber. The names below were checked by hand; look at a new one first.
func TestEveryNumericFieldIsClassified(t *testing.T) {
	fields := map[string]bool{}
	var walk func(any, string)
	walk = func(value any, key string) {
		switch v := value.(type) {
		case json.Number:
			if !regexp.MustCompile(`^\d{4}-`).MatchString(key) {
				fields[key] = moneyField(key, false)
			}
		case []any:
			for _, item := range v {
				walk(item, key)
			}
		case map[string]any:
			for k, item := range v {
				walk(item, k)
			}
		}
	}
	raw, err := json.Marshal(currencyBook())
	if err != nil {
		t.Fatal(err)
	}
	d, err := finance.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, spendZone)
	for _, name := range []string{"get_financial_summary", "list_upcoming_payments", "suggest_spending_budget", "analyze_spending_behavior", "query_savings_goals", "query_net_worth"} {
		out, _ := json.Marshal(mcpFinanceOutputAt(d, name, now))
		value, _ := decodeNumbers(out)
		walk(value, "")
	}
	summary := aiFinanceSummary(d, now)
	value, ok := decodeNumbers([]byte(summary[strings.Index(summary, "{"):]))
	if !ok {
		t.Fatal(summary)
	}
	walk(value, "")
	var money, plain []string
	for key, is := range fields {
		if is {
			money = append(money, key)
		} else {
			plain = append(plain, key)
		}
	}
	args := map[string]bool{}
	var schemas func(any, string)
	schemas = func(value any, key string) {
		switch v := value.(type) {
		case []any:
			for _, item := range v {
				schemas(item, key)
			}
		case map[string]any:
			if kind := v["type"]; kind == "integer" || kind == "number" {
				args[key] = moneyField(key, true)
			}
			for k, item := range v {
				if props, ok := item.(map[string]any); ok && k == "properties" {
					for name, prop := range props {
						schemas(prop, name)
					}
				} else {
					schemas(item, key)
				}
			}
		}
	}
	out, _ := json.Marshal(append(aiTools(true, "agent", "pendingBatch", "savingsTrial", "household", "scenario", "budgetTrial"), mcpTools()...))
	value, _ = decodeNumbers(out)
	schemas(value, "")
	var argMoney, argPlain []string
	for key, is := range args {
		if is {
			argMoney = append(argMoney, key)
		} else {
			argPlain = append(argPlain, key)
		}
	}
	check := func(label string, got []string, want string) {
		for _, key := range got {
			if !strings.Contains(" "+want+" ", " "+key+" ") {
				t.Errorf("%s: %q is new", label, key)
			}
		}
	}
	check("money", money, knownMoney)
	check("plain", plain, knownPlain)
	check("money argument", argMoney, knownMoneyArgs)
	check("plain argument", argPlain, knownPlainArgs)
}

const knownMoney = `afterKnownCommitments allocatedSavings amount billsAndGoalsByMonth calendarRemainingPayable cardBalance cardCostsPaidThisMonth cashBalanceRecorded cashGapAfterStatementsAndGoals categoryLimitTotal categoryLimitsAboveIncome dailyCategoryCap dailyLimitAfterDatedGoals dailyLimitWithinCashAndPlan debtBalance debtByMonth discretionaryMonthlyBudget essentialBudgetAssumption essentialInferredFromCategory essentialPurchasesKeptThisMonth essentialRemainingOutsideSchedule essentialSpentRecorded essentialsAssumed estimatedFlexibleDailyLimit estimatedFlexibleMonthlyLimit estimatedFlexibleRemaining estimatedIncluded expectedIncomeRemaining extraDebtRoom feesPaid financingCostPaid firstShortfall flexibleOrUnclassifiedSpent flexibleOverspend flexiblePurchasesKeptThisMonth gapForThreeMoreMonths historicalMonthlyAverage impulsiveOrEmotionDrivenSpent interestPaid loanPrincipal minimumDebtPayments minimumMonthlyTopUp minimumPaymentShortfall monthBorrowedCash monthBorrowedPrincipal monthCardSpendingNet monthDebtPaid monthDisbursementDifference monthEndBySchedule monthEndNetIncludingReserve monthExpenseRecorded monthIncomeLessSpending monthIncomeRecorded investmentCapital monthInvestmentIn monthInvestmentOut monthInvestmentResult monthLentCash monthLoanDisbursed monthLoanInterestReceived monthLoanRepaid monthNetRecorded monthPrincipalCollected monthPrincipalPaid monthRefundsReceived monthSharedAdvancedCash monthSharedReimbursed monthlyBaseExcludingEssentials monthlyCardBankMinimumRemaining monthlyCardPlannedCash monthlyDebtAllocation monthlyDebtMinimum monthlyIncomeAssumed monthlyIncomeAssumption monthlyLimit monthlyNetAfterSpendingAndGoals monthlyPlanShortfall monthlyShortfallIncludingGoals netWorthRecorded nextMonthDueWithinWeek nextMonthEstimatedIncluded oneTimeFlexibleCap overallCap overdueIncluded paidBillsThisMonth phuongByMonth phuongCashPaid phuongCashReceived phuongCommitmentThisMonth priorUnpaidCashPlans receivableBalance receivablePrincipal recommendedDailyLimit recordedDebtBalance recordedDebtPaymentsMonth recordedExpenseMonth recordedExpenseToday recordedIncomeMonth recordedIncomeToday recordedReceivableBalance remaining remainingWithinParents replayCostsByMonth replayReservesByMonth reserve reserveAssumed reserveAssumption rolloverFeesPaid saved savingsNeededThroughMonthEnd savingsPlanGap spendableNow spentThisMonth suggestedMonthlyLimit target topUpThroughShortMonth unpaidCashPlansThroughMonthEnd unpaidThroughMonthEnd`
const knownPlain = `budgetCount completeMonthsWithHistory coveredMonths daysLeft expenseTransactions fullMonthsAfterThisMonth labeledTransactions missingStatementCount moreBudgets netSpendingDays overdueGoals undatedGoals version`
const knownMoneyArgs = `accruedInterest amount balance cashReceived contribution downPayment emergencySaved essentials expectedIncrement expectedNet expectedWithheld extraSaving fee firstContribution fixedPayment from fundMonthlyIncome futureEssentials includedFees includedPeriodicFee incomeLastMonth incomeThreeMonthsAgo incomeTwoMonthsAgo interest interestExpected jobLossEssentials lastPayment minimum minimumDue monthlyIncome monthlySupport nextAmount openingCash otherFees payoutExpected periodicFee personalAmount postPayoutIncrement principal purchasePrice reserve rolloverFee salaryAmount savingTarget statementBalance target to totalPaid trialCash trialEssentials trialIncome trialReserve trialSaving unlistedBills upfrontFee withheldContribution`
const knownPlainArgs = `anchorRound apr contributionMonths dueDay emergencyMonths extraSavingPercent fromMonth intervalDays intervalMonths limit month monthlyDays noIncomeMonths occurrences page paidPeriods payoutRound percent planMonths previewExpires previewRevision remainingPayments reservePercent round rounds salaryDelayDays savingPercent shareCount shareIndex throughMonth totalPeriods`

func currencyBook() finance.Data {
	d := finance.Empty()
	d.Preferences = finance.Preferences{Currency: "USD", PlanConfigured: true, MonthlyIncome: 400000, Essentials: 150000, Reserve: 20000, Strategy: "avalanche"}
	d.CashOpening = &finance.CashOpening{Date: "2026-11-30", Amount: 500000}
	d.Transactions = []finance.Transaction{
		{ID: "salary", Date: "2026-12-01", Amount: 400000, Category: "Lương", Type: "income"},
		{ID: "lunch", Date: "2026-12-20", Amount: 1250, Category: "Ăn uống", Type: "expense"},
		{ID: "old", Date: "2026-11-20", Amount: 99999, Category: "Đi lại", Type: "expense"},
	}
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 30000}}
	d.SavingsGoals = []finance.SavingsGoal{{ID: "goal", Name: "Du lịch", Target: 200000, Saved: 5050, DueDate: "2027-06-01"}}
	d.CashPlans = []finance.CashPlan{{ID: "rent", Title: "Tiền nhà", Amount: 120050, Direction: "out", DueDate: "2026-12-28", Status: "planned"}}
	d.Debts = []finance.Debt{{ID: "loan", Name: "Vay xe", Kind: "bank", Original: 800000, Balance: 800000, Minimum: 25075, APR: 7.5, DueDay: 28, CreatedAt: "2026-01-01"}}
	return d
}

func currencyAPI(t *testing.T, transport testRoundTrip) (base, token, owner string, db *sql.DB) {
	t.Helper()
	upstream, dsn := reminderTestServer(t)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := &server{db: db, aiEndpoint: "https://api.openai.com/v1/chat/completions", aiModel: "test", aiKey: "test", aiClient: &http.Client{Transport: transport}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/ai/chat", a.withAuth(a.inCurrency(a.aiReminderProposal)))
	mux.HandleFunc("POST /api/v1/ai/confirm", a.withAuth(a.inCurrency(a.confirmAIAction)))
	mux.HandleFunc("GET /api/v1/ai/chats/{id}", a.withAuth(a.inCurrency(a.chats)))
	mux.HandleFunc("GET /api/v1/state", a.withAuth(a.getState))
	mux.HandleFunc("PUT /api/v1/state", a.withAuth(a.inCurrency(a.putState)))
	mux.HandleFunc("POST /mcp", a.mcpWithAuth(a.mcp))
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	status, account := reminderRequest(t, upstream, "POST", "/api/v1/auth/register", "", `{"email":"currency@example.invalid","password":"test-only-password-123!"}`)
	var u struct {
		ID string `json:"id"`
	}
	if status != 201 || json.Unmarshal(account["token"], &token) != nil || json.Unmarshal(account["user"], &u) != nil {
		t.Fatal(status, account)
	}
	return api.URL, token, u.ID, db
}

func saveBook(t *testing.T, base, token string, revision int, d finance.Data) (int, map[string]json.RawMessage) {
	t.Helper()
	raw, _ := json.Marshal(d)
	return reminderRequest(t, base, "PUT", "/api/v1/state", token, fmt.Sprintf(`{"revision":%d,"data":%s}`, revision, raw))
}

func TestCurrencyIsLockedOnceTheBookHasMoney(t *testing.T) {
	base, token, _, _ := currencyAPI(t, nil)
	d := finance.Empty()
	d.Preferences.Currency = "GBP"
	if status, _ := saveBook(t, base, token, 0, d); status != 400 {
		t.Fatal("unknown currency", status)
	}
	d.Preferences.Currency = "USD"
	if status, out := saveBook(t, base, token, 0, d); status != 200 {
		t.Fatal(status, out)
	}
	d.Preferences.Currency = "EUR"
	d.Transactions = []finance.Transaction{{ID: "a", Date: "2026-12-01", Amount: 1250, Category: "Ăn uống", Type: "expense"}}
	if status, out := saveBook(t, base, token, 1, d); status != 200 {
		t.Fatal("an empty book may still change", status, out)
	}
	for _, code := range []string{"USD", "VND"} {
		d.Preferences.Currency = code
		if status, _ := saveBook(t, base, token, 2, d); status != 409 {
			t.Fatal(code, status)
		}
	}
	d.Preferences.Currency = "" // An older app does not know the field.
	if status, out := saveBook(t, base, token, 2, d); status != 200 {
		t.Fatal(status, out)
	}
	_, out := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
	if !strings.Contains(string(out["data"]), `"currency":"EUR"`) {
		t.Fatal(string(out["data"]))
	}
}

func TestChatInDollars(t *testing.T) {
	var bodies []string
	answer := func(message map[string]any, reason string) (*http.Response, error) {
		raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": message, "message": message, "finish_reason": reason}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("data: " + string(raw) + "\n\ndata: [DONE]\n\n"))}, nil
	}
	call := func(name, args string) (*http.Response, error) {
		return answer(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "type": "function", "function": map[string]string{"name": name, "arguments": args}}}}, "tool_calls")
	}
	var steps []func() (*http.Response, error)
	base, token, owner, db := currencyAPI(t, func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		if len(steps) == 0 {
			t.Error("unexpected model call")
			return answer(map[string]any{"content": "hết"}, "stop")
		}
		step := steps[0]
		steps = steps[1:]
		return step()
	})
	d := currencyBook()
	d.Transactions[1].Date = time.Now().In(spendZone).Format(time.DateOnly)
	if status, out := saveBook(t, base, token, 0, d); status != 200 {
		t.Fatal(status, out)
	}
	thread := ""
	chat := func(text string) string {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"consent": true, "agent": true, "mode": "chat", "owner": owner, "conversationId": thread, "messages": []map[string]string{{"role": "user", "content": text}}})
		req, _ := http.NewRequest("POST", base+"/api/v1/ai/chat?turn=long", strings.NewReader(string(payload)))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/x-ndjson")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatal(res.StatusCode, string(out))
		}
		if strings.Contains(string(out), "₫") || strings.Contains(string(out), "VND") {
			t.Fatal("leaked đồng:", string(out))
		}
		return string(out)
	}

	// Tool results and the schema reach the model in dollars.
	steps = []func() (*http.Response, error){
		func() (*http.Response, error) { return call("get_financial_summary", "{}") },
		func() (*http.Response, error) { return answer(map[string]any{"content": "Bạn thu $4,000."}, "stop") },
	}
	out := chat("phân tích giúp tôi tình hình tiền bạc rồi cho lời khuyên cụ thể")
	if !strings.Contains(out, "$4,000") || len(bodies) != 2 {
		t.Fatal(out, len(bodies))
	}
	for _, body := range bodies {
		if regexp.MustCompile(`\bVND\b|₫`).MatchString(body) {
			t.Fatal("đồng sent to the model")
		}
	}
	if !strings.Contains(bodies[1], `\"monthIncomeRecorded\":4000`) && !strings.Contains(bodies[1], "$4,000") || strings.Contains(bodies[1], "400000") {
		t.Fatal(bodies[1][len(bodies[1])-3000:])
	}

	// A small amount is written as typed.
	steps = []func() (*http.Response, error){
		func() (*http.Response, error) {
			return call("record_transaction", `{"type":"expense","amount":14.25,"category":"Ăn uống > Ăn trưa"}`)
		},
	}
	out = chat("mua cho đội bữa trưa 14.25")
	if !strings.Contains(out, `"amount":1425`) {
		t.Fatal(out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var reply struct {
		Proposal struct {
			Action json.RawMessage `json:"action"`
		} `json:"proposal"`
	}
	if json.Unmarshal([]byte(lines[len(lines)-1]), &reply) != nil {
		t.Fatal(out)
	}
	if len(reply.Proposal.Action) > 0 {
		if status, saved := reminderRequest(t, base, "POST", "/api/v1/ai/confirm", token, `{"confirmed":true,"action":`+string(reply.Proposal.Action)+`}`); status != 200 {
			t.Fatal("signed text must survive the rewrite", status, saved)
		}
	}
	_, state := reminderRequest(t, base, "GET", "/api/v1/state", token, "")
	if !strings.Contains(string(state["data"]), `"amount":1425`) {
		t.Fatal(string(state["data"]))
	}

	_, history := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+owner, token, "")
	if strings.Contains(string(history["messages"]), "₫") || !strings.Contains(string(history["messages"]), "14.25") {
		t.Fatal(string(history["messages"]))
	}
	// Real đồng is never taken as cents.
	out = chat("ăn tối 200.000đ")
	if !strings.Contains(out, "USD") {
		t.Fatal(out)
	}
	_ = db
}

func TestMCPInDollars(t *testing.T) {
	base, token, owner, db := currencyAPI(t, nil)
	if status, out := saveBook(t, base, token, 0, currencyBook()); status != 200 {
		t.Fatal(status, out)
	}
	rpc := func(method, params string) string {
		status, out := reminderRequest(t, base, "POST", "/mcp", token, `{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`)
		if status != 200 || out["result"] == nil {
			t.Fatal(status, out)
		}
		return string(out["result"])
	}
	tools := rpc("tools/list", "{}")
	if strings.Contains(tools, "VND") || !strings.Contains(tools, `"multipleOf":0.01`) {
		t.Fatal("schema still asks for VND")
	}
	writer := "currency-write-token"
	if _, err := db.Exec("INSERT INTO mcp_oauth_clients(client_id,client_name,redirect_uris) VALUES('test-client','test','[]')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO mcp_oauth_tokens(id,user_id,client_id,access_hash,refresh_hash,scope,resource,access_expires_at) SELECT gen_random_uuid(),$1,'test-client',$2,NULL,$3,$4,now()+interval '15 minutes'", owner, oauthHash(writer), oauthReadScope+" "+oauthWriteScope, oauthResource()); err != nil {
		t.Fatal(err)
	}
	book := token
	token = writer
	records := rpc("tools/call", `{"name":"list_financial_records","arguments":{"kind":"transaction","limit":25}}`)
	if !strings.Contains(records, "12.5") || strings.Contains(records, "1250") {
		t.Fatal(records)
	}
	saved := rpc("tools/call", `{"name":"record_transaction","arguments":{"type":"expense","amount":9.99,"category":"Ăn uống","requestKey":"mcp-dollar-0001"}}`)
	if !strings.Contains(saved, "9.99") {
		t.Fatal(saved)
	}
	_, state := reminderRequest(t, base, "GET", "/api/v1/state", book, "")
	if !strings.Contains(string(state["data"]), `"amount":999,`) {
		t.Fatal(string(state["data"]))
	}
}

func TestStatementInDollars(t *testing.T) {
	doc := "Date,Debit,Credit,Description\n2026-12-20,$12.50,,Lunch\n2026-12-21,,\"1,250\",Salary\n"
	table, ok := parseStatement(doc, bookCurrencies["USD"])
	if !ok || len(table.rows) != 2 || table.rows[0].delta != -1250 || table.rows[1].delta != 125000 {
		t.Fatal(ok, table.rows, table.invalid)
	}
	if text := table.document(); !strings.Contains(text, "Số tiền USD") || !strings.Contains(text, "12.5,") {
		t.Fatal(text)
	}
}
