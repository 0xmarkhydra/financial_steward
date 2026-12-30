package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAIProposalReturnsValidatedReminder(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-only-key" {
			t.Error("invalid OpenAI request")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Xác nhận lời nhắc\",\"title\":\"Trả tiền điện\",\"dueAt\":\"2099-01-02T09:00:00+07:00\",\"timeZone\":\"Asia/Ho_Chi_Minh\"}"}]}]}`)
	}))
	defer upstream.Close()
	got, err := requestAIProposal(context.Background(), upstream.Client(), upstream.URL, "test-only-key", "test-model", "Nhắc trả tiền điện lúc 9 giờ ngày 2/1/2099")
	if err != nil || got.Title != "Trả tiền điện" || got.DueAt != "2099-01-02T09:00:00+07:00" {
		t.Fatalf("proposal = %+v, err = %v", got, err)
	}
}

func TestAIQuotaLimitsConcurrentRequestsPerAccount(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	status, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"ai-quota@example.invalid","password":"test-only-password-123!"}`)
	var account struct {
		ID string `json:"id"`
	}
	if status != 201 || json.Unmarshal(registered["user"], &account) != nil || account.ID == "" {
		t.Fatal("registration failed")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var wg sync.WaitGroup
	if _, err = db.Exec("INSERT INTO ai_request_quota VALUES ($1,$2,now()+interval '2 days')", account.ID, dailyAIRequests-20); err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var migrated bool
	if err := db.QueryRow("SELECT reset_at = "+nextQuotaDay+" FROM ai_request_quota WHERE user_id=$1", account.ID).Scan(&migrated); err != nil || !migrated {
		t.Fatal("legacy quota did not move to midnight", err)
	}
	results := make(chan bool, 30)
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, _, err := reserveAIRequest(context.Background(), db, account.ID)
			if err != nil {
				t.Error(err)
			}
			results <- ok
		}()
	}
	wg.Wait()
	close(results)
	allowed := 0
	for ok := range results {
		if ok {
			allowed++
		}
	}
	if allowed != 20 {
		t.Fatalf("allowed %d requests, want 20", allowed)
	}
	ctx := context.Background()
	var midnight time.Time
	if err := db.QueryRow("SELECT " + nextQuotaDay).Scan(&midnight); err != nil || midnight.In(spendZone).Format("15:04:05") != "00:00:00" {
		t.Fatal(midnight, err)
	}
	if ok, retry, err := reserveAIRequest(ctx, db, account.ID); ok || err != nil || !retry.Equal(midnight) {
		t.Fatal("wrong retry time when account quota is full", ok, retry, err)
	}
	if _, err := db.Exec("UPDATE ai_request_quota SET reset_at=now()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	if ok, retry, err := reserveAIRequest(ctx, db, account.ID); !ok || err != nil || !retry.Equal(midnight) {
		t.Fatal("new day", ok, retry, err)
	}
	if ok, _, err := reserveAIRequest(ctx, db, account.ID); err != nil || !ok {
		t.Fatal("regular chat blocked", ok, err)
	}
	var used int
	if err := db.QueryRow("SELECT requests FROM ai_request_quota WHERE user_id=$1", account.ID).Scan(&used); err != nil || used != 2 {
		t.Fatal(used, err)
	}
}

func TestAIQuotaIndependentAcrossAccounts(t *testing.T) {
	_, dbURL := reminderTestServer(t)
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	owners := make([]string, 51)
	for i := range owners {
		owners[i], err = id()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(`INSERT INTO users (id,email,password_hash) VALUES ($1,$2,'test')`, owners[i], fmt.Sprintf("quota-%d@example.invalid", i)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 1000; i++ {
		ok, _, err := reserveAIRequest(context.Background(), db, owners[i/20])
		if err != nil || !ok {
			t.Fatalf("request %d: allowed=%v error=%v", i, ok, err)
		}
	}
	if ok, _, err := reserveAIRequest(context.Background(), db, owners[50]); err != nil || !ok {
		t.Fatalf("request beyond total: allowed=%v error=%v", ok, err)
	}
}

func TestAIReminderEndpointUsesAccountQuotaBeforeUpstream(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	status, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"ai-route@example.invalid","password":"test-only-password-123!"}`)
	var token string
	if status != 201 || json.Unmarshal(registered["token"], &token) != nil || token == "" {
		t.Fatal("registration failed")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= 3 { // First request fails twice, second recovers on retry.
			w.WriteHeader(502)
			return
		}
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Khi nào?\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}]}]}`)
	}))
	defer upstream.Close()
	a := &server{db: db, aiKey: "test-only-key", aiModel: "test-model", aiEndpoint: upstream.URL, aiClient: upstream.Client()}
	req := httptest.NewRequest("POST", "/api/v1/ai/reminder-proposal", bytes.NewBufferString(`{"noModel":true,"consent":true,"messages":[{"role":"user","content":"Nhắc trả tiền điện"}]}`))
	req.Header.Set("Authorization", "Bearer "+token)
	out := httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	if out.Code != 422 || calls != 0 {
		t.Fatal(out.Code, calls)
	}
	a.production = true
	req = httptest.NewRequest("POST", "/api/v1/ai/reminder-proposal", bytes.NewBufferString(`{"consent":true,"messages":[{"role":"user","content":"Nhắc trả tiền điện"}]}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Cu-Evaluation", "1")
	out = httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	var reservations int
	if err := db.QueryRow("SELECT count(*) FROM ai_request_quota").Scan(&reservations); err != nil || reservations != 0 || out.Code != 403 || calls != 0 {
		t.Fatal(err, reservations, out.Code, calls)
	}
	a.production = false
	for i := -1; i <= dailyAIRequests; i++ {
		req := httptest.NewRequest("POST", "/api/v1/ai/reminder-proposal", bytes.NewBufferString(`{"consent":true,"messages":[{"role":"user","content":"Nhắc trả tiền điện"}]}`))
		req.Header.Set("Authorization", "Bearer "+token)
		if i == 0 {
			req.Header.Set("X-Cu-Evaluation", "1")
		}
		out := httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, req)
		want := http.StatusOK
		if i == 0 && !strings.Contains(out.Body.String(), `"modelUsed":true`) {
			t.Fatal(out.Body)
		}
		if i == 1 && strings.Contains(out.Body.String(), "modelUsed") {
			t.Fatal("evaluation metadata outside evaluation")
		}
		if i == -1 {
			want = 502
		}
		if i == dailyAIRequests {
			if out.Header().Get("Retry-After") == "" {
				t.Fatal("missing reset time")
			}
			want = http.StatusTooManyRequests
		}
		if out.Code != want {
			t.Fatalf("request %d status = %d, want %d", i, out.Code, want)
		}
	}
	var owner user
	if err := json.Unmarshal(registered["user"], &owner); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"Số dư hiện tại theo sổ là bao nhiêu?", "Mình còn chi được bao nhiêu?", "Tháng này mình cần trả bao nhiêu?", "Hôm nay chi bao nhiêu?", "Xem ngân sách tháng này", "Số dư hiện tại bao nhiêu và nên mua gì?"} {
		payload := map[string]any{"mode": "chat", "agent": true, "owner": owner.ID, "consent": true, "messages": []aiMessage{{"user", q}}}
		if q == "Mình còn chi được bao nhiêu?" {
			payload["checkIn"] = "Tiết kiệm · Học phí. Bạn đã dành thêm chưa?"
		}
		if q == "Hôm nay chi bao nhiêu?" {
			payload["pendingPhoto"] = pendingPhoto{Amount: 87500, Date: time.Now().In(spendZone).Format(time.DateOnly), Outgoing: true}
			payload["revision"] = 0
		}
		raw, _ := json.Marshal(payload)
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(raw))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Cu-Evaluation", "1")
		out := httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, req)
		if out.Code != 429 {
			t.Fatal(q, out.Code, out.Body)
		}
	}
	if calls != dailyAIRequests+3 {
		t.Fatalf("upstream calls = %d, wrong daily cap", calls)
	}
}

func TestAIConfigEnablesOnlyExplicitlyConfiguredServer(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("OPENAI_API_MODE", "")
	t.Setenv("AI_REMINDERS_ENABLED", "1")
	t.Setenv("OPENAI_API_KEY", "test-only-key")
	t.Setenv("OPENAI_MODEL", "test-model")
	a := &server{}
	a.configureAI()
	if a.aiClient == nil {
		t.Fatal("server did not enable AI")
	}
	a.aiClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.openai.com/v1/responses" || r.Header.Get("Authorization") != "Bearer test-only-key" {
			return nil, fmt.Errorf("unexpected destination or credentials")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Khi nào?\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}]}]}`))}, nil
	})
	got, err := requestAIConversation(context.Background(), a.aiClient, a.aiEndpoint, a.aiKey, a.aiModel, []aiMessage{{Role: "user", Content: "Nhắc tôi"}})
	if err != nil || got.Message != "Khi nào?" {
		t.Fatalf("configured request: %+v, %v", got, err)
	}
}

func TestAIReminderAllowsTimeForUpstreamResponse(t *testing.T) {
	base, dbURL := reminderTestServer(t)
	status, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"ai-time@example.invalid","password":"test-only-password-123!"}`)
	var token string
	if status != 201 || json.Unmarshal(registered["token"], &token) != nil || token == "" {
		t.Fatal("registration failed")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		deadline, ok := r.Context().Deadline()
		if !ok || time.Until(deadline) < 12*time.Second {
			return nil, fmt.Errorf("insufficient upstream time")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Khi nào?\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}]}]}`))}, nil
	})}
	a := &server{db: db, aiKey: "test-key", aiModel: "test-model", aiEndpoint: "https://example.invalid", aiClient: client}
	req := httptest.NewRequest("POST", "/api/v1/ai/reminder-proposal", strings.NewReader(`{"consent":true,"messages":[{"role":"user","content":"Nhắc tôi"}]}`))
	req.Header.Set("Authorization", "Bearer "+token)
	out := httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	if out.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", out.Code, out.Body.String())
	}
}

type testRoundTrip func(*http.Request) (*http.Response, error)

func (f testRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAIConversationRetainsMissingReminderContext(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input []aiMessage `json:"input"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid request")
			return
		}
		if len(body.Input) != 4 || body.Input[1].Content != "Nhắc trả tiền điện" || body.Input[2].Content != "Khi nào?" || body.Input[3].Content != "9 giờ ngày 2/1/2099" {
			http.Error(w, "missing context", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Xác nhận\",\"title\":\"Trả tiền điện\",\"dueAt\":\"2099-01-02T09:00:00+07:00\",\"timeZone\":\"Asia/Ho_Chi_Minh\"}"}]}]}`)
	}))
	defer upstream.Close()
	conversation := []aiMessage{{Role: "user", Content: "Nhắc trả tiền điện"}, {Role: "assistant", Content: "Khi nào?"}, {Role: "user", Content: "9 giờ ngày 2/1/2099"}}
	got, err := requestAIConversation(context.Background(), upstream.Client(), upstream.URL, "test-only-key", "test-model", conversation)
	if err != nil || got.Title != "Trả tiền điện" {
		t.Fatalf("proposal = %+v, err = %v", got, err)
	}
}

func TestAIProposalRejectsMissingStructuredFields(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Bạn muốn nhắc lúc nào?\"}"}]}]}`)
	}))
	defer upstream.Close()
	_, err := requestAIProposal(context.Background(), upstream.Client(), upstream.URL, "test-only-key", "test-model", "Nhắc tôi")
	if err == nil {
		t.Fatal("accepted a response missing required fields")
	}
}

func TestAIReminderRouteRequiresAuthenticationAndConsent(t *testing.T) {
	base, _ := reminderTestServer(t)
	const path = "/api/v1/ai/reminder-proposal"
	const body = `{"messages":[{"role":"user","content":"Nhắc tôi"}]}`
	if status, _ := reminderRequest(t, base, "POST", path, "", body); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", status)
	}
	status, registered := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"ai-test@example.invalid","password":"test-only-password-123!"}`)
	var token string
	if status != http.StatusCreated || json.Unmarshal(registered["token"], &token) != nil || token == "" {
		t.Fatal("registration failed")
	}
	if status, _ = reminderRequest(t, base, "POST", path, token, body); status != http.StatusBadRequest {
		t.Fatalf("missing consent status = %d", status)
	}
}
func TestAIProviderChangeStopsBeforeSending(t *testing.T) {
	t.Setenv("AI_PROVIDER_LABEL", "")
	a := &server{aiEndpoint: "https://9router.codelocal.cloud/v1/chat/completions", aiModel: "cx/gpt-test"}
	disclosure := httptest.NewRecorder()
	a.showAIProvider(disclosure, httptest.NewRequest("GET", "/api/v1/ai/provider", nil), session{})
	if disclosure.Code != 200 || !strings.Contains(disclosure.Body.String(), "OpenAI") || strings.Contains(disclosure.Body.String(), "gpt-test") {
		t.Fatal(disclosure.Body.String())
	}
	body, _ := json.Marshal(map[string]any{"consent": true, "provider": a.aiProvider()})
	a.aiEndpoint = "https://api.openai.com/v1/responses"
	w := httptest.NewRecorder()
	a.aiReminderProposal(w, httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body)), session{})
	if w.Code != 428 {
		t.Fatal(w.Code)
	}
	a.aiEndpoint = "https://private.invalid/v1/responses"
	if a.aiProvider() != "" {
		t.Fatal("unknown route disclosed")
	}
}

func TestAIConfigCustomChatCompletions(t *testing.T) {
	t.Setenv("AI_REMINDERS_ENABLED", "1")
	t.Setenv("OPENAI_API_KEY", "test-only-key")
	t.Setenv("OPENAI_MODEL", "custom-model")
	t.Setenv("OPENAI_BASE_URL", "https://models.example.invalid/v1/")
	t.Setenv("OPENAI_API_MODE", "chat_completions")
	a := &server{}
	a.configureAI()
	if a.aiClient == nil || a.aiEndpoint != "https://models.example.invalid/v1/chat/completions" {
		t.Fatal("custom endpoint not configured")
	}
	a.aiClient.Transport = testRoundTrip(func(r *http.Request) (*http.Response, error) {
		var payload struct {
			Model    string      `json:"model"`
			Messages []aiMessage `json:"messages"`
			Stream   bool        `json:"stream"`
		}
		if r.URL.String() != a.aiEndpoint || r.Header.Get("Authorization") != "Bearer test-only-key" || json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Model != "custom-model" || len(payload.Messages) != 2 || payload.Messages[0].Role != "system" || payload.Stream {
			t.Fatal("unexpected Chat Completions request")
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Khi nào?\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}}]}`))}, nil
	})
	got, err := requestAIConversation(context.Background(), a.aiClient, a.aiEndpoint, a.aiKey, a.aiModel, []aiMessage{{Role: "user", Content: "Nhắc tôi"}})
	if err != nil || got.Message != "Khi nào?" {
		t.Fatalf("custom model request: %+v, %v", got, err)
	}
}

func TestAIConfigRejectsUnsafeEndpoint(t *testing.T) {
	t.Setenv("AI_REMINDERS_ENABLED", "1")
	t.Setenv("OPENAI_API_KEY", "test-only-key")
	t.Setenv("OPENAI_MODEL", "custom-model")
	t.Setenv("OPENAI_API_MODE", "chat_completions")
	for _, base := range []string{"http://example.invalid/v1", "https://user:pass@example.invalid/v1", "https://example.invalid/v1?token=x", "https://example.invalid/v1#fragment", "not-a-url"} {
		t.Setenv("OPENAI_BASE_URL", base)
		a := &server{}
		a.configureAI()
		if a.aiClient != nil || a.aiKey != "" {
			t.Fatal("unsafe endpoint enabled")
		}
	}
	t.Setenv("OPENAI_BASE_URL", "https://example.invalid/v1")
	t.Setenv("OPENAI_API_MODE", "unknown")
	a := &server{}
	a.configureAI()
	if a.aiClient != nil {
		t.Fatal("unknown mode enabled")
	}
}

func TestNamedRepaymentChat(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"loan@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/responses"}
	calls := 0
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Tools []struct {
				Name       string
				Parameters json.RawMessage
			}
		}
		if json.NewDecoder(r.Body).Decode(&payload) != nil || calls > 1 || len(payload.Tools) != 1 || payload.Tools[0].Name != "record_loan_repayment" || bytes.Contains(payload.Tools[0].Parameters, []byte("loanId")) {
			t.Fatal("repeated or unscoped lookup", calls, len(payload.Tools))
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","name":"record_loan_repayment","arguments":"{\"amount\":1000000,\"interest\":50000}"}]}`))}, nil
	})}
	d := finance.Empty()
	for _, id := range []string{"a", "b"} {
		d.Receivables = append(d.Receivables, finance.Receivable{ID: id, Borrower: "Tú", Date: "2026-01-01", Amount: 3000000})
		raw, _ := json.Marshal(d)
		if _, err = db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(`{"mode":"chat","agent":true,"consent":true,"owner":"`+owner.ID+`","messages":[{"role":"user","content":"Hôm nay Tú trả tôi 1 triệu gốc và 50k lãi"}]}`))
		req.Header.Set("Authorization", "Bearer "+token)
		out := httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, req)
		var got struct{ Proposal aiProposal }
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &got) != nil {
			t.Fatal(out.Code, out.Body)
		}
		act := got.Proposal.Action
		if id == "a" && (act == nil || act.Args["loanId"] != "a" || act.Args["interest"] != 5e4 || len(act.Preview) == 0 || act.Revision == nil) {
			t.Fatal(out.Body)
		}
		if id == "b" && (act != nil || !strings.Contains(got.Proposal.Message, "khoản nào")) {
			t.Fatal(out.Body)
		}
	}
}
func TestIncomingLoanChoice(t *testing.T) {
	d := finance.Empty()
	d.Receivables = []finance.Receivable{
		{ID: "a", Borrower: "Tú", Date: "2026-01-01", Amount: 3e6, Receipts: []finance.LoanReceipt{{ID: "prior", Date: "2026-01-03", Amount: 1e6, Interest: 5e4}}},
		{ID: "b", Borrower: "Tú", Date: "2026-02-05", Amount: 4e6},
		{ID: "later", Borrower: "Tú", Date: "2099-01-01", Amount: 6e6},
	}
	const today = "2026-12-19"
	messages := []aiMessage{{"user", "Tú vừa trả cho tôi 1 triệu gốc và 50k lãi"}}
	l, prompt := repaymentSelection(d, messages, today)
	if l != nil || !strings.Contains(prompt, "2. Cho vay") || !strings.Contains(prompt, "Còn 2.000.000 ₫") || !strings.Contains(prompt, "Lãi đã thu 50.000 ₫") || strings.Contains(prompt, "2099") {
		t.Fatal(prompt)
	}
	messages = append(messages, aiMessage{"assistant", prompt}, aiMessage{"user", "khoản 3"})
	if l, q := repaymentSelection(d, messages, today); l != nil || q != prompt {
		t.Fatal(l, q)
	}
	for text, want := range map[string]string{"khoản 2 triệu": "a", "chọn khoản 4tr": "b", "khoản 3.000.000": "a"} {
		messages[2].Content = text
		if l, q := repaymentSelection(d, messages, today); l == nil || l.ID != want || q != "" {
			t.Fatal(text, l, q)
		}
	}
	d.Receivables[1].Receipts = []finance.LoanReceipt{{ID: "prior2", Date: "2026-02-06", Amount: 1e6}}
	ambiguous := loanChoices(d.Receivables[:2], today)
	messages[1].Content, messages[2].Content = ambiguous, "khoản 3 triệu"
	if l, q := repaymentSelection(d, messages, today); l != nil || q != ambiguous {
		t.Fatal(l, q)
	}
	d.Receivables[1].Receipts = nil
	messages[1].Content, messages[2].Content = prompt, "khoản 2"
	if l, q := repaymentSelection(d, messages, today); l == nil || l.ID != "b" || q != "" {
		t.Fatal(l, q)
	}
	rev := int64(1)
	call := aiCall{Name: "record_loan_repayment", target: "b", revision: &rev, Arguments: `{"amount":1000000,"interest":50000}`}
	a := server{aiKey: "test"}
	d.Receivables = d.Receivables[:2]
	result, err := a.runAITool(nil, session{}, d, messages, nil, call, nil, "")
	if err != nil || result.Action == nil || result.Action.Args["loanId"] != "b" || !strings.Contains(strings.Join(result.Action.Preview, " "), "3.000.000 ₫") || len(d.Receivables[1].Receipts) != 0 {
		t.Fatal(result, err)
	}
	call.target = ""
	call.Arguments = `{"loanId":"a","amount":1000000,"interest":50000}`
	if reply, err := a.runAITool(nil, session{}, d, messages, nil, call, nil, ""); err != nil || reply.Action != nil || reply.Message != prompt {
		t.Fatal(reply, err)
	}
	messages[2].Content = "2"
	d.Receivables[1].Amount = 5e6
	if l, q := repaymentSelection(d, messages, today); l != nil || !strings.Contains(q, "thay đổi") {
		t.Fatal(l, q)
	}
}

func TestPurchaseAdviceRetainsChat(t *testing.T) {
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: time.Now().In(spendZone).Format(time.DateOnly), Amount: 2e6}
	d.Preferences.MonthlyIncome = 12e6
	d.Preferences.Essentials = 1e6
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 500000}}
	a := &server{aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/chat/completions"}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte("roomAfterPurchase")) {
			t.Fatal("missing purchase check")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Nên hoãn.\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}}]}`))}, nil
	})}
	call := aiCall{Name: "analyze_spending_behavior", Arguments: `{"purchasePrice":650000,"category":"Ăn uống","unlistedBills":[]}`}
	p, err := a.runAITool(httptest.NewRequest("POST", "/", nil), session{}, d, []aiMessage{{"user", "Ăn ngoài 650k có được không? Không còn khoản phải trả nào chưa ghi."}}, []string{"", "agent"}, call, nil, "")
	if err != nil || p.Message != "Nên hoãn." || p.Action != nil || p.report == nil || p.report.Type != "purchase" || len(p.report.Rows) < 2 || p.report.Rows[1].Amount != 150000 {
		t.Fatal(err, p, p.report)
	}
	call.Arguments = `{"purchasePrice":650000,"category":"Ăn uống","trialCash":1300000,"trialIncome":0,"trialEssentials":1000000,"unlistedBills":[]}`
	p, err = a.runAITool(httptest.NewRequest("POST", "/", nil), session{}, d, []aiMessage{{"user", "Nếu tháng này không có thu nhập, trong ví còn 1tr3 và không còn khoản chưa ghi?"}}, []string{"", "agent"}, call, nil, "")
	if err != nil || p.report == nil || len(p.report.Rows) < 2 || p.report.Rows[1].Amount != 350000 ||
		d.CashOpening.Amount != 2e6 || d.Preferences.MonthlyIncome != 12e6 || p.Action != nil {
		t.Fatal(err, p.report)
	}
}

func TestChatMCPConfirm(t *testing.T) {
	base, url := reminderTestServer(t)
	status, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"mcp-chat@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if status != 201 || json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/responses"}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(token)) || bytes.Contains(body, []byte(owner.ID)) || bytes.Contains(body, []byte("void_financial_record")) {
			t.Fatal("unexpected access")
		}
		if bytes.Contains(body, []byte("Taxi mẫu")) {
			if bytes.Contains(body, []byte("PRIVATE")) || !bytes.Contains(body, []byte("1,2026-01-01,Chi,86000,Taxi mẫu")) {
				t.Fatal("unfiltered statement in provider request")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","name":"clarify_import","arguments":"{\"question\":\"Chọn ví nào?\"}"}]}`))}, nil
		}
		if bytes.Contains(body, []byte("5-1")) {
			if bytes.Contains(body, []byte("recordedExpenseToday")) || bytes.Contains(body, []byte("85000")) {
				t.Fatal("general chat leaked financial context")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"4\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}]}]}`))}, nil
		}
		reply := `{"status":"completed","output":[{"type":"function_call","name":"record_transaction","arguments":"{\"type\":\"expense\",\"category\":\"Lunch\",\"amount\":85000}"}]}`
		if strings.HasSuffix(r.URL.Path, "completions") {
			reply = `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"suggest_spending_budget","arguments":"{}"}}]}}]}`
			if !bytes.Contains(body, []byte(`"tools"`)) {
				if !bytes.Contains(body, []byte("discretionaryMonthlyBudget")) || bytes.Contains(body, []byte("Lunch")) {
					t.Fatal("wrong tool context")
				}
				reply = `{"choices":[{"finish_reason":"stop","message":{"content":"{\"message\":\"Budget\",\"title\":\"\",\"timeZone\":\"\",\"dueAt\":\"\"}"}}]}`
			}
		} else if !bytes.Contains(body, []byte("record_transaction")) {
			t.Fatal("missing tools")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	post := func(path, body string, want int) []byte {
		req := httptest.NewRequest("POST", "/api/v1/ai/"+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/x-ndjson")
		out := httptest.NewRecorder()
		handler := a.aiReminderProposal
		if path == "confirm" {
			handler = a.confirmAIAction
		}
		a.withAuth(handler)(out, req)
		if out.Code != want {
			t.Fatalf("%s: %d %s", path, out.Code, out.Body)
		}
		return out.Body.Bytes()
	}
	statement := `{"mode":"chat","agent":true,"consent":true,"owner":"` + owner.ID + `","messages":[{"role":"user","content":"[Tài liệu] Ghi sổ"}],"document":"Ngày,Ghi nợ,Nội dung,STK,Số dư\n01/01/2026,86.000,Taxi mẫu,PRIVATE_ACCOUNT,PRIVATE_BALANCE"}`
	if !bytes.Contains(post("chat", statement, 200), []byte("Chọn ví nào?")) {
		t.Fatal("missing statement review")
	}
	input := `{"mode":"mcp","consent":true,"owner":"` + owner.ID + `","messages":[{"role":"user","content":"Ăn trưa 85k"}]}`
	var got struct{ Proposal aiProposal }
	if json.Unmarshal(post("reminder-proposal", input, 200), &got) != nil || got.Proposal.Action == nil {
		t.Fatal("missing action")
	}
	payload, _ := json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", strings.Replace(string(payload), "85000", "99000", 1), 400)
	post("confirm", strings.Replace(string(payload), "true", "false", 1), 400)
	count := func(want int) {
		var n int
		if err := db.QueryRow("SELECT jsonb_array_length(data->'transactions') FROM financial_states WHERE user_id=$1", owner.ID).Scan(&n); err != nil || n != want {
			t.Fatalf("transactions %v %d", err, n)
		}
	}
	thread, err := a.saveChat(context.Background(), owner.ID, "", "", "Ăn trưa 85k", got.Proposal, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Reject the history update only. A failed confirmation must not move money.
	if _, err = db.Exec("ALTER TABLE ai_chats ADD CONSTRAINT fail_history CHECK (false) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	post("confirm", string(payload), 409)
	count(0)
	if _, err = db.Exec("ALTER TABLE ai_chats DROP CONSTRAINT fail_history"); err != nil {
		t.Fatal(err)
	}
	post("confirm", string(payload), 200)
	post("confirm", string(payload), 200)
	count(1)
	var receiptSaved bool
	if err = db.QueryRow(`SELECT jsonb_array_length(messages)=2 AND messages->1->'card'->>'amount'='-85000'
		AND NOT (messages->1 ? 'pendingKey') FROM ai_chats WHERE id=$1`, thread).Scan(&receiptSaved); err != nil || !receiptSaved {
		t.Fatalf("missing receipt after retry: %v", err)
	}
	ordinary := strings.NewReplacer("mcp", "chat", "Ăn trưa 85k", "5-1").Replace(input)
	if !bytes.Contains(post("reminder-proposal", ordinary, 200), []byte(`"message":"4"`)) {
		t.Fatal("missing answer")
	}
	a.aiEndpoint = "https://example.invalid/chat/completions"
	if !bytes.Contains(post("reminder-proposal", strings.Replace(input, "Ăn trưa 85k", "Ngân sách?", 1), 200), []byte("Budget")) {
		t.Fatal("missing budget")
	}
	// An extended client must look up the target, then present a signed proposal.
	a.aiEndpoint = "https://example.invalid/responses"
	var txid string
	if err := db.QueryRow("SELECT data->'transactions'->0->>'id' FROM financial_states WHERE user_id=$1", owner.ID).Scan(&txid); err != nil {
		t.Fatal(err)
	}
	var revision int64
	if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","name":"correct_transaction","arguments":"{\"amount\":65000,\"reason\":\"wrong amount\"}"}]}`))}, nil
	})}
	edit := fmt.Sprintf(`{"mode":"chat","consent":true,"owner":"%s","entryTool":"correct_transaction","targetId":"%s","revision":%d,"messages":[{"role":"user","content":"Sửa thành 65k"}]}`, owner.ID, txid, revision)
	got.Proposal = aiProposal{}
	if json.Unmarshal(post("chat", edit, 200), &got) != nil || got.Proposal.Action == nil || got.Proposal.Action.Args["transactionId"] != txid || got.Proposal.Action.Revision == nil {
		t.Fatal("missing selected target")
	}
	if text := strings.Join(got.Proposal.Action.Preview, " "); !strings.Contains(text, "85.000 ₫") || !strings.Contains(text, "65.000 ₫") {
		t.Fatal(text)
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", strings.Replace(string(payload), txid, "other", 1), 400)
	if !bytes.Contains(post("confirm", string(payload), 200), []byte(`"transactionIds":["`+txid+`"]`)) {
		t.Fatal("missing card")
	}
	count(1)
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		name, args := "void_financial_record", map[string]any{"kind": "transaction", "recordId": "unverified", "reason": "nhập sai"}
		if bytes.Contains(body, []byte(txid)) {
			name = "void_financial_record"
			args = map[string]any{"kind": "transaction", "recordId": txid, "reason": "nhập sai"}
		}
		arguments, _ := json.Marshal(args)
		reply, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "function_call", "name": name, "arguments": string(arguments)}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(reply))}, nil
	})}
	got.Proposal = aiProposal{}
	query := strings.NewReplacer(`"mode":"mcp"`, `"mode":"chat","agent":true`, "Ăn trưa 85k", "Xóa khoản Lunch đã nhập sai").Replace(input)
	deleteTurn := strings.Replace(query, `"agent":true`, `"agent":true,"conversationId":"`+thread+`"`, 1)
	if json.Unmarshal(post("chat", deleteTurn, 200), &got) != nil || got.Proposal.Action == nil || len(got.Proposal.Action.Preview) != 1 || !strings.Contains(got.Proposal.Action.Preview[0], "Xóa Lunch · ") {
		t.Fatal("missing delete preview")
	}
	count(1)
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", strings.Replace(string(payload), "Lunch", "Other", 1), 400)
	count(1)
	post("confirm", string(payload), 200)
	count(0)
	deletedKey := got.Proposal.Action.Args["requestKey"].(string)
	if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(deletedKey)) || !bytes.Contains(body, []byte(txid)) || !bytes.Contains(body, []byte(`"name":"restore_transaction"`)) {
			t.Fatal("incorrect undo context")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","name":"restore_transaction","arguments":"{}"}]}`))}, nil
	})}
	undo, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "conversationId": thread, "lastReceiptId": txid, "revision": revision, "messages": []aiMessage{{"user", "Thôi cho mình lấy lại khoản vừa bỏ nhé"}}})
	got.Proposal = aiProposal{}
	if json.Unmarshal(post("chat", string(undo), 200), &got) != nil || got.Proposal.Action == nil || got.Proposal.Action.Name != "restore_transaction" {
		t.Fatal("missing restore preview", got)
	}
	count(0)
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", strings.Replace(string(payload), txid, "other", 1), 400)
	count(0)
	post("confirm", string(payload), 200)
	post("confirm", string(payload), 200)
	count(1)

	t.Run("select duplicate by ordinal without deleting", func(t *testing.T) {
		seed := finance.Empty()
		for _, wallet := range []string{"Ví xanh", "Ví đỏ"} {
			seed.Transactions = append(seed.Transactions, finance.Transaction{ID: fmt.Sprintf("meal%d", len(seed.Transactions)), Type: "expense", Date: "2026-12-01", Category: "Ăn sáng", Amount: 85000, Wallet: wallet})
		}
		raw, _ := json.Marshal(seed)
		var version int64
		if err := db.QueryRow("UPDATE financial_states SET data=$1, revision=revision+1 WHERE user_id=$2 RETURNING revision", raw, owner.ID).Scan(&version); err != nil {
			t.Fatal(err)
		}
		card := transactionChoice(seed, "void_financial_record", map[string]any{"kind": "transaction", "recordId": "meal0"}, "", version)
		if card == nil || !strings.Contains(card.Detail, "2. Ví đỏ") {
			t.Fatal(card)
		}
		threadID, err := a.saveChat(context.Background(), owner.ID, "", "", "Xóa khoản ăn sáng", aiProposal{Message: card.Detail, report: card}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		choose := func(text string, rev int64) aiProposal {
			body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "noModel": card.Status == "Xóa giao dịch", "owner": owner.ID, "revision": rev, "conversationId": threadID, "messages": []aiMessage{{"user", text}}})
			var out struct{ Proposal aiProposal }
			if err := json.Unmarshal(post("chat", string(body), 200), &out); err != nil {
				t.Fatal(err)
			}
			return out.Proposal
		}
		for _, text := range []string{"3", "0", "chọn số 0", "năm", "khoản 2?"} {
			if invalid := choose(text, version); invalid.Action != nil || !strings.Contains(invalid.Message, "Ví đỏ") {
				t.Fatal(text, invalid)
			}
		}
		if act := choose("khoản thứ hai", version).Action; act == nil || act.Name != "void_financial_record" || act.Args["recordId"] != "meal1" || !strings.Contains(strings.Join(act.Preview, " "), "Ví đỏ") {
			t.Fatal(act)
		}
		oldClient := a.aiClient
		defer func() { a.aiClient = oldClient }()
		for _, op := range []string{"correct_transaction", "record_refund"} {
			card = transactionChoice(seed, op, map[string]any{"transactionId": "meal0"}, "", version)
			threadID, err = a.saveChat(context.Background(), owner.ID, "", "", card.Status+" 65k", aiProposal{Message: card.Detail, report: card}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
				args := `{"amount":65000,"reason":"nhập sai"}`
				if op == "record_refund" {
					args = `{"amount":65000}`
				}
				out := fmt.Sprintf(`{"status":"completed","output":[{"type":"function_call","name":"%s","arguments":%q}]}`, op, args)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(out))}, nil
			})}
			reply := choose("2", version)
			if act := reply.Action; act == nil || act.Name != op || act.Args["transactionId"] != "meal1" || act.Args["amount"] != float64(65000) {
				t.Fatal(op, reply)
			}
		}
		count(2)
	})
	book := finance.Empty()
	for _, bank := range []string{"Techcombank", "VPBank"} {
		book.Debts = append(book.Debts, finance.Debt{ID: "card-" + bank, Name: bank, Kind: "card", Original: 1e8, Balance: 1e8, DueDay: 25, CreatedAt: "2026-12-01", CardStatements: []finance.CardStatement{{Period: "2026-11", DueDate: "2026-11-25", StatementBalance: 9e7, MinimumDue: 1e7, Method: "minimum"}}})
	}
	rawBook, _ := json.Marshal(book)
	if _, err := db.Exec("UPDATE financial_states SET data=$1,revision=revision+1 WHERE user_id=$2", rawBook, owner.ID); err != nil {
		t.Fatal(err)
	}
	turns := 0
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		turns++
		body, _ := io.ReadAll(r.Body)
		name, args := "list_financial_records", map[string]any{"kind": "debt"}
		if turns == 1 {
			name, args = "get_financial_summary", map[string]any{}
		} else if turns == 2 {
			args = map[string]any{"kind": "debts"}
		} else if turns == 3 {
			if !bytes.Contains(body, []byte("invalid kind")) {
				t.Fatal("missing lookup repair context")
			}
			if !bytes.Contains(body, []byte("calendarRemainingPayable")) || !bytes.Contains(body, []byte(`"name":"resolve_card_statement"`)) || bytes.Contains(body, []byte(`"name":"get_financial_summary"`)) {
				t.Fatal("summary must retain writes and not repeat")
			}
		} else {
			if !bytes.Contains(body, []byte("card-VPBank")) || !bytes.Contains(body, []byte("2026-11-25")) || bytes.Contains(body, []byte(`"enum":["debt","receivable"`)) {
				t.Fatal("missing statements or repeated lookup offered")
			}
			name = "resolve_card_statement"
			args = map[string]any{"bank": "VPBank", "dueDate": "2026-12-25", "statementBalance": 1e8, "minimumDue": 2e7, "method": "minimum"}
		}
		arguments, _ := json.Marshal(args)
		reply, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "function_call", "name": name, "arguments": string(arguments)}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(reply))}, nil
	})}
	got.Proposal = aiProposal{}
	cardQuery := fmt.Sprintf(`{"mode":"chat","agent":true,"consent":true,"owner":"%s","messages":[{"role":"user","content":"Ghi sao kê VPBank, không phải Techcombank"},{"role":"assistant","content":"VPBank dư nợ 100 triệu, đóng tối thiểu 20 triệu ngày 25/12?"},{"role":"user","content":"Đúng rồi"}]}`, owner.ID)
	if json.Unmarshal(post("chat", cardQuery, 200), &got) != nil || turns != 4 || got.Proposal.Action == nil || got.Proposal.Action.Args["debtId"] != "card-VPBank" || got.Proposal.Action.Name != "set_card_statement" {
		t.Fatal(turns, got)
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", string(payload), 200)
	if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner.ID).Scan(&rawBook); err != nil {
		t.Fatal(err)
	}
	saved, err := finance.Decode(rawBook)
	if err != nil || len(saved.Debts) != 2 || len(saved.Debts[0].CardStatements) != 1 || len(saved.Debts[1].CardStatements) != 2 || saved.Debts[1].CardStatements[1].MinimumDue != 2e7 || len(saved.Payments) != 0 {
		t.Fatal("incorrect statement or unexpected payment", err)
	}
	a.aiEndpoint = "https://example.invalid/chat/completions"
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(`"tool_choice":"required"`)) || !bytes.Contains(body, []byte("resolve_card_statement")) {
			t.Fatal("missing statement resolution in standard chat")
		}
		args := `{"bank":"VP Bank","statementBalance":100000000,"minimumDue":20000000,"dueDate":"2026-12-25","method":"minimum"}`
		call := map[string]any{"type": "function", "index": 0, "function": map[string]any{"name": "resolve_card_statement", "arguments": args}}
		reply, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "tool_calls", "delta": map[string]any{"tool_calls": []any{call}}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: " + string(reply) + "\n\n"))}, nil
	})}
	retry := strings.NewReplacer("Đúng rồi", "Cứ làm theo thông tin vừa chốt nhé", "VPBank dư nợ", "Chưa thể lưu sao kê VPBank dư nợ").Replace(cardQuery)
	got.Proposal = aiProposal{}
	if json.Unmarshal(post("chat", retry, 200), &got) != nil || got.Proposal.Action != nil || !strings.Contains(got.Proposal.Message, "không ghi trùng") {
		t.Fatal(got)
	}
	other := book.Debts[1]
	other.ID, other.Name = "other", "VPBank Gold"
	for matches, cards := range [][]finance.Debt{book.Debts[:1], book.Debts, {book.Debts[1], other}} {
		saved.Debts = cards
		rawBook, _ = json.Marshal(saved)
		if _, err := db.Exec("UPDATE financial_states SET data=$1,revision=revision+1 WHERE user_id=$2", rawBook, owner.ID); err != nil {
			t.Fatal(err)
		}
		got.Proposal = aiProposal{}
		if json.Unmarshal(post("chat", retry, 200), &got) != nil {
			t.Fatal("bad retry")
		}
		if matches == 1 && (got.Proposal.Action == nil || got.Proposal.Action.Args["debtId"] != "card-VPBank") {
			t.Fatal(got)
		}
		if matches == 0 {
			act := got.Proposal.Action
			if act == nil || act.Name != "record_debt" || len(act.Preview) == 0 {
				t.Fatal("missing new card preview")
			}
			payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": act})
			if !bytes.Contains(post("confirm", string(payload), 200), []byte("Đã lưu sao kê")) {
				t.Fatal("missing receipt")
			}
			if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner.ID).Scan(&rawBook); err != nil {
				t.Fatal(err)
			}
			after, err := finance.Decode(rawBook)
			if err != nil || len(after.Debts) != 2 || len(after.Debts[1].CardStatements) != 1 || after.Debts[1].Balance != 1e8 || len(after.Payments) != 0 {
				t.Fatal("initial statement not saved atomically", err)
			}
		}
		if matches == 2 && (got.Proposal.Action != nil || !strings.Contains(got.Proposal.Message, "?")) {
			t.Fatal(got)
		}
	}

	a.aiEndpoint = "https://example.invalid/responses"
	tool := "estimate_installment_interest"
	monthlyFee := false
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		args := map[string]any{"amount": 5e7, "fixedPayment": 2e6, "remainingPayments": 30, "includedFees": 0}
		if monthlyFee {
			delete(args, "includedFees")
			args["periodicFee"], args["feeIncluded"], args["lastPayment"] = 50000, true, 1000000
		}
		if tool == "record_debt" {
			args["name"], args["kind"], args["repaymentType"], args["dueDay"] = "Shinhan", "bank", "installment", 25
		}
		raw, _ := json.Marshal(args)
		reply, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "function_call", "name": tool, "arguments": string(raw)}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(reply))}, nil
	})}
	quote := strings.Replace(query, "Xóa khoản Lunch đã nhập sai", "Gốc 50 triệu, trả cố định 2 triệu trong 30 kỳ không phí, lãi bao nhiêu?", 1)
	got.Proposal = aiProposal{}
	if json.Unmarshal(post("chat", quote, 200), &got) != nil || got.Proposal.Action != nil || !strings.Contains(got.Proposal.Message, "10.000.000 ₫") {
		t.Fatal(got)
	}
	monthlyFee = true
	got.Proposal = aiProposal{}
	withFee := strings.Replace(quote, "không phí", "kỳ cuối 1 triệu, đã gồm 50k phí mỗi kỳ", 1)
	if json.Unmarshal(post("chat", withFee, 200), &got) != nil || got.Proposal.Action != nil || !strings.Contains(got.Proposal.Message, "11,30%/năm") {
		t.Fatal(got)
	}
	monthlyFee = false
	tool = "record_debt"
	got.Proposal = aiProposal{}
	if json.Unmarshal(post("chat", strings.Replace(quote, "lãi bao nhiêu?", "thêm khoản vay Shinhan hạn ngày 25", 1), 200), &got) != nil || got.Proposal.Action == nil || !strings.Contains(strings.Join(got.Proposal.Action.Preview, " "), "10.000.000 ₫") {
		t.Fatal(got)
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	receipt := string(post("confirm", string(payload), 200))
	if !strings.Contains(receipt, "Lãi còn lại: 10.000.000 ₫") || strings.Contains(receipt, "Chưa rõ tiền lãi") || !strings.Contains(receipt, "Cố định: 2.000.000 ₫") {
		t.Fatal(receipt)
	}

	// Even a model that insists on writing a VND loan cannot convert USD itself.
	got.Proposal = aiProposal{}
	fx := strings.Replace(query, "Xóa khoản Lunch đã nhập sai", "Vay Shinhan 50 USD", 1)
	if json.Unmarshal(post("chat", fx, 200), &got) != nil || got.Proposal.Action != nil || !strings.Contains(got.Proposal.Message, "VND") {
		t.Fatal(got)
	}
	calls := 0
	a.aiClient = &http.Client{Transport: testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		var body struct{ Input []aiMessage }
		if json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Fatal("invalid model request")
		}
		last := body.Input[len(body.Input)-1].Content
		tool, args := "list_upcoming_payments", "{}"
		switch last {
		case "tiền sửa xe cho mẹ", "Khoản mới, tiền sửa xe cho mẹ", "Khoản mới, sửa xe 90k":
			if n := len(body.Input); n < 2 || body.Input[n-2].Role != "assistant" || !strings.Contains(body.Input[n-2].Content, "ảnh giao dịch") {
				t.Fatal("missing local prompt before reply")
			}
			tool, args = "photo_record_transaction", `{"type":"expense","category":"Đi lại > Sửa chữa và bảo dưỡng"}`
		case "Chuyển 90k sang ví tiền mặt":
			tool, args = "photo_record_transfer", `{"from":"Ngân hàng","to":"Tiền mặt"}`
		case "Tổng 90k chia đôi với Lan":
			tool, args = "photo_record_shared_expense", `{"category":"Ăn uống","equal":true,"shares":[{"name":"Lan"}]}`
		case "vé đó hết 25k", "vé đó hết 50k":
			tool, args = "complete_expenses", `{"amount":25000}`
		case "chuẩn luôn":
			tool, args = "complete_expenses", `{"acceptSuggested":true}`
		case "tiền vẫn nằm trong túi chưa chuyển được bác ơi", "rồi", "chưa":
			args = `{"paymentStatus":"unpaid"}`
		case "2tr", "Khoản mới, vé xe":
			tool, args = "record_transaction", `{"amount":2000000,"type":"expense","category":"Khác"}`
		case "500k", "1tr05", "tổng số dư 1tr", "Gộp hết các ví với ngân hàng lại giờ mình có 500k":
			tool, args = "set_current_balance", `{"amount":500000}`
			if last == "1tr05" {
				args = `{"amount":1050000}`
			}
		case "còn mấy đồng trong túi vậy Cú":
			tool = "query_balance"
		case "Cú đổi hộ chỗ đô đó với giá 26 nghìn một đô":
			tool, args = "value_asset", `{"code":"USD","quantity":"25","vndPerUnit":"26000"}`
		case "Ngày nào ăn uống lố 150k thì hú mình nha", "Nhắc tôi khi chi ăn uống quá 150k mỗi ngày", "Nhắc tôi khi chi ăn uống quá 300k mỗi ngày":
			tool, args = "spending_alert", `{"operation":"set","period":"day","category":"Ăn uống","amount":150000}`
		case "hôm nay chi bao nhiêu":
			tool, args = "query_spending", `{"period":"day"}`
		}
		raw, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "function_call", "name": tool, "arguments": args}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}
	var rev int64
	if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	pending := func(text string, photo, batch any, version int64) string {
		msg, _ := json.Marshal(map[string]any{"owner": owner.ID, "mode": "chat", "agent": true, "revision": version, "consent": true, "pendingPhoto": photo, "pendingBatch": batch, "messages": []aiMessage{{"user", text}}})
		return string(post("chat", string(msg), 200))
	}
	day := time.Now().In(spendZone).Format(time.DateOnly)
	photo := pendingPhoto{Amount: 87500, Date: day, Outgoing: true}
	for text, want := range map[string]string{"Chuyển 90k sang ví tiền mặt": "tiền gốc", "Tổng 90k chia đôi với Lan": "phần của từng người"} {
		raw := pending(text, photo, nil, rev)
		if strings.Contains(raw, `"action":`) || strings.Contains(raw, "resolvedPending") || !strings.Contains(raw, want) {
			t.Fatal(raw)
		}
	}
	if raw := pending("tiền sửa xe cho mẹ", photo, nil, rev); !strings.Contains(raw, `"resolvedPending":"photo"`) || !strings.Contains(raw, `"amount":87500`) || !strings.Contains(raw, day) {
		t.Fatal(raw)
	}
	batch := pendingBatch{Known: []draftExpense{{Category: "Ăn uống > Ăn trưa", Amount: 35000, Date: day}}, Missing: draftExpense{Category: "Hưởng thụ > Phim ảnh ca nhạc", Date: day}}
	if raw := pending("vé đó hết 25k", nil, batch, rev); !strings.Contains(raw, `"resolvedPending":"batch"`) || !strings.Contains(raw, `"amount":25000`) || !strings.Contains(raw, `"amount":35000`) {
		t.Fatal(raw)
	}
	for _, raw := range []string{pending("Khoản mới, sửa xe 90k", photo, nil, rev), pending("Khoản mới, vé xe", photo, nil, rev), pending("vé đó hết 50k", nil, batch, rev), pending("chuẩn luôn", nil, batch, rev), pending("tiền sửa xe cho mẹ", photo, nil, rev-1), pending("hôm nay chi bao nhiêu", photo, nil, rev)} {
		if strings.Contains(raw, `"action":`) || strings.Contains(raw, "resolvedPending") {
			t.Fatal(raw)
		}
	}
	batch.Missing.Amount = 20000
	if raw := pending("chuẩn luôn", nil, batch, rev); !strings.Contains(raw, `"amount":20000`) {
		t.Fatal(raw)
	}
	// The app displayed a local reminder after an older balance question.
	// A short payment reply must never replace the account balance.
	for _, answer := range []string{"2tr", "rồi", "chưa", "tiền vẫn nằm trong túi chưa chuyển được bác ơi"} {
		msg, _ := json.Marshal(map[string]any{"owner": owner.ID, "mode": "chat", "consent": true, "agent": true, "revision": rev,
			"checkIn":  "Theo lịch, Khoản đã xóa đến hạn hôm nay · 2.000.000 ₫. Bạn đã thanh toán khoản này chưa?",
			"messages": []aiMessage{{"user", "Lưu số dư"}, {"assistant", askCash}, {"user", answer}}})
		raw := post("chat", string(msg), 200)
		if !bytes.Contains(raw, []byte("kiểm tra lại lịch")) || bytes.Contains(raw, []byte(`"balanceSaved":true`)) {
			t.Fatal(string(raw))
		}
	}
	for i, prompt := range []string{proactiveCash, localCash} {
		msg, _ := json.Marshal(map[string]any{"owner": owner.ID, "mode": "chat", "consent": true, "agent": true, "revision": rev + int64(i), "checkIn": prompt, "messages": []aiMessage{{"user", []string{"500k", "1tr05"}[i]}}})
		if !bytes.Contains(post("chat", string(msg), 200), []byte(`"balanceSaved":true`)) {
			t.Fatal("missing balance")
		}
		post("chat", string(msg), 409)
		var raw []byte
		if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		book, err := finance.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		current := finance.CurrentCash(book, time.Now().In(spendZone).Format(time.DateOnly))
		if current == nil || *current != []float64{500000, 1050000}[i] {
			t.Fatal(current)
		}
	}
	for text, want := range map[string]string{"tổng số dư 1tr": "Chưa thay đổi sổ", "còn mấy đồng trong túi vậy Cú": "1.050.000", "hôm nay chi bao nhiêu": "Tổng chi",
		"Cú đổi hộ chỗ đô đó với giá 26 nghìn một đô": "650.000",
		"Ngày nào ăn uống lố 150k thì hú mình nha":    "Đã bật nhắc",
		"Nhắc tôi khi chi ăn uống quá 300k mỗi ngày":  "Chưa thay đổi nhắc"} {
		msg, _ := json.Marshal(map[string]any{"owner": owner.ID, "mode": "chat", "agent": true, "revision": rev + 2, "consent": true, "messages": []aiMessage{{"user", text}}})
		before := calls
		raw := post("chat", string(msg), 200)
		expectedCalls := before + 1
		if calls != expectedCalls || !bytes.Contains(raw, []byte(want)) || bytes.Contains(raw, []byte(`"balanceSaved":true`)) {
			t.Fatal(text, string(raw))
		}
	}
	msg, _ := json.Marshal(map[string]any{"owner": owner.ID, "mode": "chat", "agent": true, "revision": rev + 2, "consent": true, "messages": []aiMessage{{"user", "Gộp hết các ví với ngân hàng lại giờ mình có 500k"}}})
	got.Proposal = aiProposal{}
	if raw := post("chat", string(msg), 200); json.Unmarshal(raw, &got) != nil || got.Proposal.Action == nil || got.Proposal.Action.Name != "set_cash_opening" || !strings.Contains(got.Proposal.Action.Preview[0], "500.000") {
		t.Fatal(string(raw))
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", string(payload), 200)
	post("confirm", string(payload), 200)
	var after int64
	if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&after); err != nil || after != rev+3 {
		t.Fatal(after, err)
	}
	// The same photo amount can represent a second purchase. Retrying either
	// signed action must not create another transaction.
	for i, text := range []string{"tiền sửa xe cho mẹ", "Khoản mới, tiền sửa xe cho mẹ"} {
		if i > 0 {
			raw := pending("tiền sửa xe cho mẹ", photo, nil, after)
			if strings.Contains(raw, `"action":`) || !strings.Contains(raw, "Chưa thể khẳng định trùng") {
				t.Fatal(raw)
			}
		}
		raw := pending(text, photo, nil, after)
		got.Proposal = aiProposal{}
		if json.Unmarshal([]byte(raw), &got) != nil || got.Proposal.Action == nil || !strings.Contains(raw, "resolvedPending") {
			t.Fatal(raw)
		}
		payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
		post("confirm", string(payload), 200)
		post("confirm", string(payload), 200)
		after++
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM financial_states,jsonb_array_elements(data->'transactions') tx WHERE user_id=$1 AND revision=$2 AND tx->>'amount'='87500' AND tx->>'date'=$3 AND tx->>'category'='Đi lại > Sửa chữa, bảo dưỡng'`, owner.ID, after, day).Scan(&count); err != nil || count != i+1 {
			t.Fatal(count, err)
		}
	}
	var debtID string
	if err := db.QueryRow("SELECT revision,data->'debts'->0->>'id' FROM financial_states WHERE user_id=$1", owner.ID).Scan(&rev, &debtID); err != nil {
		t.Fatal(err)
	}
	payment := func(target string, revision int64) string {
		msg, _ := json.Marshal(map[string]any{"owner": owner.ID, "mode": "chat", "consent": true, "entryTool": "record_debt_payment", "selectedSchedule": map[string]any{"date": "2026-12-19", "amount": 4000000}, "targetId": target, "revision": revision, "messages": []aiMessage{{"user", "Trả nợ: đã trả 2 triệu"}}})
		return string(post("chat", string(msg), 200))
	}
	for _, resp := range []string{payment("removed", rev), payment(debtID, rev-1)} {
		if strings.Contains(resp, "continueEntry") || !strings.Contains(resp, "tải lại mục Nợ") {
			t.Fatal(resp)
		}
	}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte("2026-12-19")) || !bytes.Contains(body, []byte("4000000")) {
			t.Error("selected schedule missing from model request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","name":"record_debt_payment","arguments":"{\"totalPaid\":2000000,\"interest\":3000000}"}]}`))}, nil
	})}
	if resp := payment(debtID, rev); !strings.Contains(resp, `"continueEntry":true`) || !strings.Contains(resp, "không khớp") || strings.Contains(resp, `"action":`) {
		t.Fatal(resp)
	}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		for _, marker := range []string{"data:image/png", "mua bò húc", "record_transactions", "clarify_import"} {
			if !bytes.Contains(body, []byte(marker)) {
				t.Fatal("missing", marker)
			}
		}
		reply := `{"status":"completed","output":[{"type":"function_call","name":"record_transactions","arguments":"{\"items\":[{\"type\":\"expense\",\"category\":\"Ăn tối\",\"amount\":164000,\"date\":\"2026-12-20\"},{\"type\":\"expense\",\"category\":\"Ăn uống\",\"amount\":15000,\"date\":\"2026-12-20\"}]}"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	photoBody := `{"mode":"chat","agent":true,"consent":true,"owner":"` + owner.ID + `","messages":[{"role":"user","content":"[Ảnh] ăn tối và mua bò húc 15k"},{"role":"assistant","content":"Tổng 179.000đ"},{"role":"user","content":"[Ảnh] thì lưu lại ngày 20 đi"}],"document":"[Ảnh đính kèm]","images":["iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="]}`
	got.Proposal = aiProposal{}
	resp := post("chat", photoBody, 200)
	if json.Unmarshal(resp, &got) != nil || got.Proposal.Action == nil {
		t.Fatalf("missing photo action: %s", resp)
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", string(payload), 200)
	post("confirm", string(payload), 200)
	var total, entries int
	if err := db.QueryRow(`SELECT sum((tx->>'amount')::int), count(*) FROM financial_states, jsonb_array_elements(data->'transactions') tx WHERE user_id=$1 AND tx->>'date'='2026-12-20' AND tx->>'amount' IN ('164000','15000')`, owner.ID).Scan(&total, &entries); err != nil || total != 179000 || entries != 2 {
		t.Fatal(total, entries, err)
	}
	if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	originalClient := a.aiClient
	mockPhoto := func(name, args string) {
		a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			reply := fmt.Sprintf(`{"status":"completed","output":[{"type":"function_call","name":"%s","arguments":%q}]}`, name, args)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
		})}
	}
	var upload map[string]any
	json.Unmarshal([]byte(photoBody), &upload)
	upload["messages"] = []aiMessage{{Role: "user", Content: "[Ảnh] Ghi sổ giao dịch trong ảnh."}}
	upload["conversationId"] = ""
	dataPhoto, _ := json.Marshal(upload)
	mockPhoto("clarify_import", `{"question":"Bạn chi cho việc gì?","expenseDate":"2099-12-20","expenseAmount":123000}`)
	if reply := post("chat", string(dataPhoto), 200); bytes.Contains(reply, []byte("photo_draft")) {
		t.Fatal(string(reply))
	}
	mockPhoto("clarify_import", `{"question":"Bạn chi cho việc gì?","expenseDate":"2026-12-20","expenseAmount":123000}`)
	var draft struct {
		Report         financeCard
		ConversationID string
		Proposal       aiProposal
	}
	replyPhoto := post("chat", string(dataPhoto), 200)
	if json.Unmarshal(replyPhoto, &draft) != nil || draft.Report.Type != "photo_draft" || draft.Report.Amount == nil || *draft.Report.Amount != 123000 || draft.ConversationID == "" || draft.Proposal.Action != nil {
		t.Fatal(string(replyPhoto))
	}
	mockPhoto("photo_record_transaction", `{"type":"expense","category":"Ăn uống > Ăn tối"}`)
	replyPhoto = post("chat", fmt.Sprintf(`{"mode":"chat","agent":true,"consent":true,"owner":"%s","revision":%d,"conversationId":"%s","messages":[{"role":"user","content":"tiền ăn tối"}],"pendingPhoto":{"amount":123000,"date":"2026-12-20","outgoing":true}}`, owner.ID, rev, draft.ConversationID), 200)
	var follow struct {
		ResolvedPending string
		Proposal        aiProposal
	}
	if json.Unmarshal(replyPhoto, &follow) != nil || follow.ResolvedPending != "photo" || follow.Proposal.Action == nil || follow.Proposal.Action.Args["date"] != "2026-12-20" || fmt.Sprint(follow.Proposal.Action.Args["amount"]) != "123000" {
		t.Fatal(string(replyPhoto))
	}
	a.aiClient = originalClient
	day = time.Now().In(spendZone).Format("02/01")
	command := func(revision int64) string {
		return fmt.Sprintf(`{"mode":"chat","agent":true,"consent":true,"noModel":true,"owner":"%s","revision":%d,"messages":[{"role":"user","content":"Ghi chi %s: Ăn tối 163k; Đồ uống 16k"}]}`, owner.ID, revision, day)
	}
	got.Proposal = aiProposal{}
	resp = post("chat", command(rev), 200)
	if json.Unmarshal(resp, &got) != nil || got.Proposal.Action == nil || got.Proposal.Action.Name != "record_transactions" {
		t.Fatalf("missing dated batch: %s", resp)
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", string(payload), 200)
	post("confirm", string(payload), 200)
	if retry := post("chat", command(rev+1), 200); !bytes.Contains(retry, []byte("tránh trùng")) {
		t.Fatal(string(retry))
	}

	groupBody := strings.ReplaceAll(photoBody, "ăn tối và mua bò húc 15k", "đúng rồi ghi vào")
	groupBody = strings.ReplaceAll(groupBody, "thì lưu lại ngày 20 đi", "tổng tất cả là ăn uống")
	groupBody = strings.ReplaceAll(groupBody, "Tổng 179.000đ", "19/12/2026: 175.000 VND gồm 85.000, 50.000, 10.000 và 30.000 VND.")
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte("Máy chủ cộng thành một khoản")) {
			t.Fatal("group request missing")
		}
		items := []map[string]any{}
		for _, n := range []int{85000, 50000, 10000, 30000} {
			items = append(items, map[string]any{"type": "expense", "category": "Ăn uống", "date": "2026-12-19", "amount": n})
		}
		args, _ := json.Marshal(map[string]any{"items": items})
		reply := fmt.Sprintf(`{"status":"completed","output":[{"type":"function_call","name":"record_transactions","arguments":%q}]}`, args)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	got.Proposal = aiProposal{}
	resp = post("chat", groupBody, 200)
	if json.Unmarshal(resp, &got) != nil || got.Proposal.Action == nil || got.Proposal.Action.Name != "record_transaction" || got.Proposal.Action.Args["amount"] != float64(175000) || got.Proposal.Action.Args["category"] != "Ăn uống" {
		t.Fatalf("%s", resp)
	}
	payload, _ = json.Marshal(map[string]any{"confirmed": true, "action": got.Proposal.Action})
	post("confirm", string(payload), 200)
	post("confirm", string(payload), 200)
	if err := db.QueryRow(`SELECT count(*) FROM financial_states, jsonb_array_elements(data->'transactions') tx WHERE user_id=$1 AND tx->>'date'='2026-12-19' AND tx->>'amount'='175000'`, owner.ID).Scan(&entries); err != nil || entries != 1 {
		t.Fatal(entries, err)
	}
	if retry := post("chat", groupBody, 200); bytes.Contains(retry, []byte(`"action":`)) || !bytes.Contains(retry, []byte("hóa đơn")) {
		t.Fatalf("%s", retry)
	}

}

func TestEntryScopes(t *testing.T) {
	for name, field := range entryTargets {
		for _, chat := range []bool{true, false} {
			tools := aiTools(chat, name)
			want := 1
			if name == "record_phuong_entry" {
				want = 2
			}
			if len(tools) != want {
				t.Fatal(name, len(tools))
			}
			for _, raw := range tools {
				f := raw.(map[string]any)
				if chat {
					f = f["function"].(map[string]any)
				}
				schema := f["parameters"].(map[string]any)
				props := schema["properties"].(map[string]any)
				if !matchesEntry(name, f["name"].(string)) || props[field] != nil || props["requestKey"] != nil {
					t.Fatal(name)
				}
				for _, key := range schema["required"].([]string) {
					if props[key] == nil {
						t.Fatal(key)
					}
				}
			}
		}
	}
	for _, name := range []string{"void_financial_record", "remove_duplicate_debt", "update_debt"} {
		if allowedEntry(name) {
			t.Fatal(name)
		}
	}
}

func TestDocumentIsDataOnly(t *testing.T) {
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["tools"] != nil {
			t.Fatal("document exposed tools")
		}
		messages := body["messages"].([]any)
		if len(messages) != 5 || messages[3].(map[string]any)["content"] != "90k" || !strings.Contains(messages[1].(map[string]any)["content"].(string), "chi 90k") {
			t.Fatal("missing document")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"record_transaction","arguments":"{}"}}]}}]}`))}, nil
	})}
	_, err := requestAIConversation(context.Background(), client, "https://example.invalid/chat/completions", "test", "test", []aiMessage{{Role: "user", Content: "[Tài liệu] Tóm tắt"}, {Role: "assistant", Content: "90k"}, {Role: "user", Content: "[Tài liệu] Khoản đó là gì?"}}, "", "document", "chi 90k")
	if err == nil {
		t.Fatal("accepted unexpected write")
	}
}

func TestChatImages(t *testing.T) {
	for _, caption := range []string{"ko ghi, mua nước 15k", "mai mua nước 15k", "ví dụ mua nước 15k", "mua trả góp 15k"} {
		if photoExpenseCaption("[Ảnh] " + caption) {
			t.Fatal("unsafe import:", caption)
		}
	}
	if !photoExpenseCaption("[Ảnh] ăn tối và mua bò húc 15k") || photoExpenseCaption("[Ảnh] phân tích mua đồ 15k") || photoExpenseCaption("[Ảnh] mua nước 15k?") || photoExpenseCaption("[Ảnh] không ghi mua nước 15k") {
		t.Fatal("photo expense routing")
	}
	const pixel = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	data, _ := base64.StdEncoding.DecodeString(pixel)
	if !validChatImages([][]byte{data}) || validChatImages([][]byte{data[:35]}) || validChatImages(slices.Repeat([][]byte{data}, maxChatImages+1)) {
		t.Fatal("invalid PNG validation")
	}
	for _, chat := range []bool{true, false} {
		path, key := "/responses", "input"
		if chat {
			path, key = "/chat/completions", "messages"
		}
		called := false
		client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			called = true
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["tools"] != nil {
				t.Fatal("unexpected tools")
			}
			turns := body[key].([]any)
			parts := turns[len(turns)-1].(map[string]any)["content"].([]any)
			url := parts[1].(map[string]any)["image_url"]
			if chat {
				url = url.(map[string]any)["url"]
			}
			if url != "data:image/png;base64,"+pixel || parts[0].(map[string]any)["text"] != "Describe" {
				t.Fatal("missing image or question")
			}
			return nil, io.EOF
		})}
		aiConversation(context.Background(), client, "https://example.invalid"+path, "test", "test", []aiMessage{{Role: "user", Content: "Describe"}}, nil, "", [][]byte{data}, "", "document", "Ảnh")
		if !called {
			t.Fatal("no request")
		}
	}
}

func TestAgentExpenseLabels(t *testing.T) {
	a := server{aiKey: "test"}
	var rev int64
	for _, call := range []aiCall{
		{Name: "record_transaction", revision: &rev, Arguments: `{"type":"expense","amount":40000,"category":"Ăn sáng","need":"essential"}`},
		{Name: "record_transactions", revision: &rev, Arguments: `{"items":[{"type":"expense","amount":40000,"category":"Ăn sáng","need":"essential"},{"type":"expense","amount":25000,"category":"Cà phê","need":"flexible","trigger":"promotion"}]}`},
	} {
		reply, err := a.runAITool(nil, session{}, finance.Empty(), nil, []string{"", "agent"}, call, nil, "")
		if err != nil || reply.Action == nil {
			t.Fatal(reply, err)
		}
		row := reply.Action.Args
		if call.Name == "record_transactions" {
			row = row["items"].([]any)[0].(map[string]any)
		}
		if row["need"] != "essential" || row["trigger"] != nil {
			t.Fatal(row)
		}
		if _, err := a.runAITool(nil, session{}, finance.Empty(), nil, []string{"", "import"}, call, nil, ""); err == nil {
			t.Fatal("accepted labels from file")
		}
	}
}

func TestAgentConfirmedBatchAndLookup(t *testing.T) {
	d := finance.Empty()
	var args map[string]any
	json.Unmarshal([]byte(`{"requestKey":"batch-1234","items":[{"amount":40000,"category":"Phở","type":"expense","date":"2026-12-18"},{"amount":25000,"category":"Cà phê","type":"expense","date":"2026-12-19"}]}`), &args)
	if _, err := applyMCPWrite(&d, "record_transactions", args, "batch", "2026-12-18"); err == nil || len(d.Transactions) != 0 {
		t.Fatal("partial write")
	}
	if _, err := applyMCPWrite(&d, "record_transactions", args, "batch", "2026-12-19"); err != nil || len(d.Transactions) != 2 {
		t.Fatal(err)
	}
	d.Transactions[0].Note = "private note"
	records, _ := readMCPRecords(d, "list_financial_records", map[string]any{"kind": "transaction"})
	seen := map[string]string{}
	if strings.Contains(agentRecords(records, seen), "private note") {
		t.Fatal("leaked note")
	}
	if _, ok := agentTargets(map[string]any{"recordId": "unknown"}, seen); ok {
		t.Fatal("accepted guessed target")
	}
	if preview, ok := agentTargets(map[string]any{"recordId": d.Transactions[0].ID}, seen); !ok || !strings.Contains(preview[0], "Phở") {
		t.Fatal(preview)
	}
	for _, item := range aiTools(false, "agent") {
		tool := item.(map[string]any)
		props := tool["parameters"].(map[string]any)["properties"].(map[string]any)
		if props["confirmed"] != nil || props["requestKey"] != nil {
			t.Fatal(tool["name"])
		}
	}
}

func TestImportRequiresExplicitRequest(t *testing.T) {
	d := finance.Empty()
	call := aiCall{Name: "record_transaction", Arguments: `{"date":"2026-12-12","type":"expense","amount":50000,"category":"Ăn uống"}`}
	if importCheck(call, d, "") != "" {
		t.Fatal("new transaction")
	}
	d.Transactions = []finance.Transaction{{Date: "2026-12-12", Type: "expense", Amount: 50000}}
	if importCheck(call, d, "") == "" {
		t.Fatal("duplicate import")
	}

	if !importRequest("[Tài liệu] Cú ơi ghi các khoản chi trong file này") || importRequest("[Ảnh] Ghi sổ được không?") || importRequest("[Tài liệu] Ghi sổ nếu đúng") || importRequest("[Ảnh] Tóm tắt nội dung") || importRequest("[Tài liệu] Không ghi sổ") || !importRequest("[Tài liệu] Ghi sổ") {
		t.Fatal("wrong import intent")
	}
	tools := aiTools(false, "import")
	if len(tools) != 2 {
		t.Fatal("expected only individual and batch proposals")
	}
	for _, raw := range tools {
		name := raw.(map[string]any)["name"]
		if name != "record_transaction" && name != "record_transactions" {
			t.Fatal(name)
		}
	}
}

func TestMonthlyCardReminderContext(t *testing.T) {
	turns := []aiMessage{{"user", "Sắp có thẻ tín dụng đến hạn ngày 25 nhớ nhắc tôi đóng tối thiểu 10.000.000 vào thẻ Techcombank"}, {"assistant", "Bạn muốn được nhắc lúc mấy giờ ngày 25/12?"}, {"user", "Có cứ hay làm hàng tháng nhớ nhắc tôi"}, {"assistant", "Cú nhắc lúc 8 giờ sáng nhé?"}, {"user", "Được"}}
	for _, n := range []int{1, 3, 5} {
		active, repeat := reminderThread(turns[:n])
		if !active || repeat != (n > 1) {
			t.Fatal(n, active, repeat)
		}
	}
	turns[4].Content = "Chi cà phê 25k"
	if active, _ := reminderThread(turns); active {
		t.Fatal("unrelated expense became a reminder")
	}
}

func TestQuickExpenseRechecksWrongAmount(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		var body struct {
			Tools []any `json:"tools"`
		}
		if json.NewDecoder(req.Body).Decode(&body) != nil {
			t.Fatal("invalid payload")
		}
		if calls == 1 {
			if len(body.Tools) != 2 {
				t.Fatal("expected narrow tool set")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"record_transaction","arguments":"{\"type\":\"expense\",\"amount\":450000,\"category\":\"Đồ uống\"}"}}]},"finish_reason":"tool_calls"}]}` + "\n"))}, nil
		}
		if len(body.Tools) < 3 {
			t.Fatal("missing full tool set")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":{"content":"Hỏi lại"},"finish_reason":"stop"}]}` + "\n"))}, nil
	})}
	p, err := aiConversation(context.Background(), client, "https://example.invalid/chat/completions", "test", "cx/gpt-test", []aiMessage{{"user", "Chi 45k trà sữa"}}, func(string) error { return nil }, "", nil, "", "agent")
	if err != nil || p.call != nil || calls != 2 || p.Message != "Hỏi lại" {
		t.Fatal(p, err, calls)
	}
}

func TestQuickExpenseFallbackDoesNotStreamDiscardedReply(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		content := "Câu trả lời bị bỏ"
		if calls == 2 {
			content = "Câu trả lời chính xác"
		}
		data, _ := json.Marshal(content)
		body := fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n", data)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	var visible strings.Builder
	ctx := context.WithValue(context.Background(), suggestKey{}, true)
	got, err := aiConversation(ctx, client, "https://example.invalid/chat/completions", "test", "cx/gpt-test", []aiMessage{{"user", "Chi 45k trà sữa"}}, func(s string) error { visible.WriteString(s); return nil }, "", nil, "", "agent")
	if err != nil || calls != 2 || got.Message != "Câu trả lời chính xác" || visible.String() != got.Message {
		t.Fatal(got, err, calls, visible.String())
	}
}

func TestAIStreamConnectionReuse(t *testing.T) {
	peers := make(chan string, 3)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peers <- r.RemoteAddr
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, "data: "+`{"choices":[{"delta":{"content":"OK"},"finish_reason":"stop"}]}`+"\n\n")
		w.(http.Flusher).Flush()
		if r.URL.Query().Has("stall") {
			<-r.Context().Done()
			return
		}
		time.Sleep(3 * time.Millisecond)
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	ask := func(path string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		got, err := aiConversation(ctx, upstream.Client(), upstream.URL+path, "test", "test", []aiMessage{{"user", "Xin chào"}}, func(string) error { return nil }, "", nil)
		if err != nil || got.Message != "OK" || ctx.Err() != nil {
			t.Fatal(got, err, ctx.Err())
		}
	}
	ask("/chat/completions")
	ask("/chat/completions")
	if <-peers != <-peers {
		t.Error("stream tail forced a new connection")
	}
	ask("/chat/completions?stall")
}
func TestSalaryToolReportSurvivesReopen(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"salary@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/responses"}

	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte("Kết quả tính thử MCP")) {
			if bytes.Contains(body, []byte(`"tools"`)) || !bytes.Contains(body, []byte("3.000.000")) {
				t.Error("missing salary shortfall or tools still enabled")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"message\":\"Trao đổi với chủ nhà trước hạn.\",\"title\":\"\",\"dueAt\":\"\",\"timeZone\":\"\"}"}]}]}`))}, nil
		}
		if err != nil || !bytes.Contains(body, []byte("salaryDelayDays")) {
			t.Fatal("missing tool schema", err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"status":"completed","output":[{"type":"function_call","name":"analyze_spending_behavior","arguments":"{\"salaryDelayDays\":3,\"unlistedBills\":[],\"futureUnlistedBills\":[],\"unlistedBillsEvidence\":\"Không còn khoản phải trả nào ngoài sổ và sinh hoạt trong tháng này và 7 ngày tới.\",\"futureUnlistedBillsEvidence\":\"Không còn khoản phải trả nào ngoài sổ và sinh hoạt trong tháng này và 7 ngày tới.\"}"}]}`))}, nil
	})}
	now := time.Now().In(spendZone)
	today := now.Format(time.DateOnly)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: today, Amount: 2e6}
	d.CashPlans = []finance.CashPlan{
		{ID: "salary", Title: "Lương", Direction: "in", Status: "planned", DueDate: today, Amount: 10e6},
		{ID: "rent", Title: "Nhà", Direction: "out", Status: "planned", DueDate: now.AddDate(0, 0, 1).Format(time.DateOnly), Amount: 5e6},
	}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(`{"mode":"chat","agent":true,"conversationId":"","consent":true,"owner":"`+owner.ID+`","messages":[{"role":"user","content":"Công ty báo sẽ chuyển lương muộn ba hôm, liệu mình có đủ trả tiền nhà? Không còn khoản phải trả nào ngoài sổ và sinh hoạt trong tháng này và 7 ngày tới."}]}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Cu-Evaluation", "1")
	out := httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	var result struct {
		ModelUsed      bool
		Report         *financeCard
		ConversationID string
	}
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil || !result.ModelUsed || result.Report == nil || !result.Report.ShowAdvice || !strings.Contains(out.Body.String(), "Trao đổi với chủ nhà") || result.ConversationID == "" || !strings.Contains(out.Body.String(), "3.000.000") {
		t.Fatal(out.Code, out.Body)
	}
	status, saved := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+owner.ID, token, "")
	var turns []chatReceipt
	if status != 200 || json.Unmarshal(saved["messages"], &turns) != nil || len(turns) != 2 || !reflect.DeepEqual(turns[1].Report, result.Report) {
		t.Fatal(status, string(saved["messages"]))
	}
}

func TestChatMessageLength(t *testing.T) {
	m := []aiMessage{{"user", "xin chào"}, {"assistant", "chào bạn"}, {"user", strings.Repeat("🦉", 5000)}}
	if !validAIConversation(m) {
		t.Fatal("5000 characters rejected")
	}
	m[2].Content += "đ"
	if validAIConversation(m) {
		t.Fatal("5001 characters accepted")
	}
}

func TestFeeAndPhotoFeedback(t *testing.T) {
	turns := []aiMessage{{"user", "Đáo thẻ ngân hàng Shinhan hết 670.000"}, {"assistant", "Phí đáo thẻ Shinhan 670.000 ₫. Bạn đã thanh toán phí này chưa?"}, {"user", "Rồi"}}
	if !cardFeeContext(turns[:1]) || !cardFeeContext(turns) {
		t.Fatal("lost fee context")
	}
	turns[2].Content = "Trả nợ thẻ 2 triệu"
	if cardFeeContext(turns) {
		t.Fatal("unrelated payment")
	}
	if !importRequest("[Ảnh] Kệ đi tao ghi ghi đi") || importRequest("[Ảnh] đừng ghi đi") || importRequest("[Ảnh] ghi đi?") {
		t.Fatal("photo intent")
	}
	if !photoExpenseCaption("[Ảnh] Ngày 20 tháng 12 chi ăn uống 243.000") || photoExpenseCaption("[Ảnh] Ngày 20 tháng 12 chi ăn uống") {
		t.Fatal("dated expense")
	}
}

func TestDueChatFollowup(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"due@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/responses"}

	now := time.Now().In(spendZone)
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{{ID: "fe", Title: "FE Credit", Direction: "out", Status: "planned", DueDate: now.Format(time.DateOnly), Amount: 1900000}}
	d.CashPlans = append(d.CashPlans, finance.CashPlan{ID: "rent", Title: "Tiền nhà", Direction: "out", Status: "planned", DueDate: now.Format(time.DateOnly), Amount: 3000000})
	for i := 3; i <= 7; i++ {
		d.CashPlans = append(d.CashPlans, finance.CashPlan{ID: fmt.Sprint(i), Title: fmt.Sprintf("Khoản %d", i), Direction: "out", Status: "planned", DueDate: now.Format(time.DateOnly), Amount: float64(i * 100000)})
	}
	d.Transactions = []finance.Transaction{{ID: "tea", Type: "expense", Category: "Ăn uống", Date: now.Format(time.DateOnly), Amount: 40000}}
	raw, _ := json.Marshal(d)
	if _, err = db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ ask, answer, status, want string }{
		{"Hôm nay có những khoản gì", "Ưu tiên trả khoản nào trong 7 ngày tới?", "", "Cần trả trong 7 ngày tới"},
		{"Hôm nay tôi đã có những khoản chi", "Chưa", "unpaid", "chưa ghi thanh toán"},
		{"Hôm nay chi bao nhiêu?", "Trả rồi", "paid", "bao nhiêu"},
		{"Hôm nay tôi đã chi những gì", "Trả một phần", "partial", "một phần"},
	} {
		a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			if !bytes.Contains(body, []byte("paymentStatus")) {
				t.Fatal("missing payment context", tc)
			}
			reply := fmt.Sprintf(`{"status":"completed","output":[{"type":"function_call","name":"list_upcoming_payments","arguments":"{\"paymentStatus\":\"%s\"}"}]}`, tc.status)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
		})}
		thread := ""
		turns := []string{tc.ask, tc.answer}
		if tc.status == "partial" {
			turns = []string{tc.ask, "Xem tiếp", tc.answer}
		}
		for _, text := range turns {
			input := map[string]any{"mode": "chat", "agent": true, "conversationId": thread, "consent": true, "owner": owner.ID, "messages": []aiMessage{{"user", text}}}
			input["noModel"] = text == tc.ask
			wantName := "FE Credit"
			if text == tc.answer && tc.status == "partial" {
				wantName = "Khoản 7"
				input["dueChoice"] = cardRow{Label: wantName, Amount: 700000}
			}
			body, _ := json.Marshal(input)
			req := httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			out := httptest.NewRecorder()
			a.withAuth(a.aiReminderProposal)(out, req)
			var result struct {
				Proposal       aiProposal
				Report         *financeCard
				ConversationID string
			}
			if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil || result.ConversationID == "" || result.Proposal.Action != nil {
				t.Fatal(text, out.Body)
			}
			if thread == "" {
				if result.Report == nil || result.Report.DueNext != 5 || !strings.HasSuffix(result.Report.Detail, dueCheckIn) {
					t.Fatal(text, out.Body)
				}
				if tc.status == "paid" && result.Report.Type != "spending" {
					t.Fatal("expected expense breakdown", out.Body)
				}
				thread = result.ConversationID
			} else if text == "Xem tiếp" {
				if result.Report == nil || result.Report.DueNext != 0 || len(result.Report.DueToday) != 2 || result.Report.DueToday[0].Label != "Khoản 6" {
					t.Fatal(text, out.Body)
				}
			} else if !strings.Contains(result.Proposal.Message, tc.want) || !strings.Contains(result.Proposal.Message, wantName) {
				t.Fatal(text, out.Body)
			}
		}
	}
	// Follow the budget alert through saved history without a model or a ledger write.
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 100000}}
	d.Transactions = []finance.Transaction{{ID: "meal", Type: "expense", Category: "Ăn sáng", Amount: 140000, Date: now.Format(time.DateOnly)}}
	raw, _ = json.Marshal(d)
	if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
		t.Fatal(err)
	}
	thread := ""
	for _, text := range []string{"Cho mình xem", "Cân đối giúp mình"} {
		input := map[string]any{"mode": "chat", "agent": true, "noModel": true, "conversationId": thread, "consent": true, "owner": owner.ID, "messages": []aiMessage{{"user", text}}}
		if thread == "" {
			input["checkIn"] = "Ăn uống đã vượt ngân sách tháng 40.000 ₫. Bạn muốn xem các khoản lớn nhất không?"
		}
		body, _ := json.Marshal(input)
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		out := httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, req)
		var result struct {
			Report         *financeCard
			ConversationID string
			ModelUsed      bool
		}
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil || result.Report == nil || result.ConversationID == "" || result.ModelUsed {
			t.Fatal(text, out.Body)
		}
		if thread == "" {
			if result.Report.Rows[0].Detail != now.Format("02/01") {
				t.Fatal(out.Body)
			}
			thread = result.ConversationID
		} else if result.Report.Title != "Cân đối Ăn uống" || !strings.Contains(out.Body.String(), "Đã vượt") {
			t.Fatal(out.Body)
		}
	}
}

func TestMonthlyPlanConfirmation(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"plan@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiKey: "test", aiModel: "model", aiEndpoint: "https://example.invalid/responses"}

	a.aiClient = &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected model call during budget confirmation")
		return nil, nil
	})}
	var rev int64
	d := finance.Empty()
	d.Preferences.MonthlyIncome = 15000000
	d.Preferences.Essentials = 6000000
	raw, _ := json.Marshal(d)
	if err := db.QueryRow("UPDATE financial_states SET data=$1 WHERE user_id=$2 RETURNING revision", raw, owner.ID).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	thread := ""
	offline := a.aiClient
	chat := func(text string) aiProposal {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "noModel": a.aiClient == offline, "conversationId": thread, "revision": rev, "consent": true, "owner": owner.ID, "messages": []aiMessage{{"user", text}}})
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		out := httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, req)
		var result struct {
			Proposal       aiProposal
			ConversationID string
		}
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil || result.ConversationID == "" {
			t.Fatal(text, out.Body)
		}
		thread = result.ConversationID
		return result.Proposal
	}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		if bytes.Contains(raw, []byte("Kết quả tính thử MCP")) {
			return nil, fmt.Errorf("advice unavailable")
		}
		if !bytes.Contains(raw, []byte("unlistedBills")) {
			t.Fatal("missing trial tool")
		}
		reply := `{"status":"completed","output":[{"type":"function_call","name":"suggest_spending_budget","arguments":"{\"trialReserve\":1000000,\"unlistedBills\":[3000000,500000]}"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})}
	provider := a.aiClient
	empty, _ := json.Marshal(finance.Empty())
	if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", empty, owner.ID); err != nil {
		t.Fatal(err)
	}
	if got := chat("Thử lập kế hoạch có hóa đơn chưa ghi 3 triệu và 500k, dự phòng 1 triệu"); got.Message != planIncome {
		t.Fatal(got)
	}
	a.aiClient = offline
	if got := chat("15 triệu"); got.Message != planLiving {
		t.Fatal(got)
	}
	if got := chat("6 triệu"); !strings.Contains(got.Message, "4.500.000 ₫") || !strings.Contains(got.Message, "Hóa đơn: 3.500.000 ₫") {
		t.Fatal(got)
	}
	if _, err := db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
		t.Fatal(err)
	}
	a.aiClient = provider
	thread = ""
	if got := chat("Tính thử giúp mình, dự phòng 1 triệu, tiền nhà 3 triệu, điện nước 500 nghìn chưa ghi"); got.Action != nil || !strings.Contains(got.Message, "4.500.000 ₫") {
		t.Fatal(got)
	}
	a.aiClient = offline
	for _, step := range []struct{ q, want string }{
		{"12 triệu", "Có thể chi từ tiền hiện có: 1.500.000 ₫"},
		{"Tính thử dự phòng 10%", "Ngân sách linh hoạt cả tháng: **4.000.000 ₫**"},
		{"Tính thử thu nhập 20 triệu", "Ngân sách linh hoạt cả tháng: **8.500.000 ₫**"},
		{"Nhầm, hóa đơn chưa ghi 2 triệu", "Ngân sách linh hoạt cả tháng: **10.000.000 ₫**"},
	} {
		if got := chat(step.q); got.Action != nil || !strings.Contains(got.Message, step.want) {
			t.Fatal(step.q, got)
		}
	}
	if _, err := db.Exec("UPDATE financial_states SET revision=revision+1 WHERE user_id=$1", owner.ID); err != nil {
		t.Fatal(err)
	}
	rev++
	if got := chat("Tính thử dự phòng 1 triệu"); got.Action != nil || !strings.Contains(got.Message, "Sổ đã thay đổi") {
		t.Fatal(got)
	}
	thread = ""
	const apply = "Áp dụng kế hoạch này cho các tháng"
	for _, text := range []string{"Lập ngân sách tháng này", "20% thu nhập", "Không có", "12 triệu"} {
		if got := chat(text); got.Action != nil {
			t.Fatal(got)
		}
	}
	if _, err := db.Exec("UPDATE financial_states SET revision=revision+1 WHERE user_id=$1", owner.ID); err != nil {
		t.Fatal(err)
	}
	rev++
	if got := chat(apply); got.Action != nil || !strings.Contains(got.Message, "chưa đổi") {
		t.Fatal("stale plan accepted", got)
	}
	for _, text := range []string{"Lập ngân sách tháng này", "20% thu nhập", "Không có", "12 triệu"} {
		if got := chat(text); got.Action != nil {
			t.Fatal(got)
		}
	}
	for _, step := range []struct{ text, delta string }{
		{"Tính thử thu nhập dự kiến 20 triệu", "tăng 4.000.000"},
		{"Tính thử sinh hoạt thiết yếu 7 triệu", "giảm 1.000.000"},
		{"Tính thử dự phòng 2 triệu", "tăng 2.000.000"},
		{"Tính thử dự phòng 15%", "giảm 1.000.000"},
		{"Tính thử sinh hoạt 21 triệu", "Phương án mới thiếu 4.000.000"},
		{"Tính thử sinh hoạt 19 triệu", "Khoản thiếu giảm 2.000.000 ₫, còn thiếu 2.000.000"},
		{"Tính thử sinh hoạt 20 triệu", "Khoản thiếu tăng 1.000.000 ₫, lên 3.000.000"},
		{"Tính thử sinh hoạt 7 triệu", "Đã bù đủ 3.000.000"},
	} {
		text := step.text
		if got := chat(text); got.Action != nil || !strings.Contains(got.Message, "Tối đa mỗi ngày") || !strings.Contains(got.Message, step.delta) {
			t.Fatal(text, got)
		}
	}
	action := chat(apply).Action
	if action == nil || action.Name != "update_financial_preferences" || action.Args["reservePercent"] != 15.0 || action.Args["reserve"] != nil || action.Args["monthlyIncome"] != 20000000.0 || action.Args["essentials"] != 7000000.0 {
		t.Fatal(action)
	}
	check := func(want float64) {
		t.Helper()
		var saved finance.Data
		if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if json.Unmarshal(raw, &saved) != nil || saved.Preferences.Reserve != want || saved.Preferences.PlanConfigured != (want != 0) || saved.CashOpening != nil || len(saved.Transactions) != 0 {
			t.Fatal(saved)
		}
	}
	check(0)
	body, _ := json.Marshal(map[string]any{"confirmed": true, "action": action})
	req := httptest.NewRequest("POST", "/api/v1/ai/confirm", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	out := httptest.NewRecorder()
	a.withAuth(a.confirmAIAction)(out, req)
	if out.Code != 200 {
		t.Fatal(out.Body)
	}
	var savedPlan struct{ DebtReceipt string }
	if json.Unmarshal(out.Body.Bytes(), &savedPlan) != nil {
		t.Fatal(out.Body)
	}
	for _, label := range []string{"20.000.000 ₫", "7.000.000 ₫", "15%", "3.000.000 ₫", "không đổi số dư"} {
		if !strings.Contains(savedPlan.DebtReceipt, label) {
			t.Fatal(savedPlan)
		}
	}
	check(3000000)
	if got := chat(apply); got.Action != nil || !strings.Contains(got.Message, "chưa đổi") {
		t.Fatal(got)
	}
}

func TestSuggestedRepliesStream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !bytes.Contains(body, []byte("␞")) {
			t.Error("missing suggestion prompt")
		}
		for _, part := range []string{"Giữ lại ", "dự phòng.␞[pl", "an] Thử mức thấp hơn? |", "[positive]Thử mức thấp hơn?|[detail]https://example.com|[fake]Xem|Nếu nghỉ việc?"} {
			raw, _ := json.Marshal(part)
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\n", raw)
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
	}))
	defer upstream.Close()
	var visible strings.Builder
	ctx := context.WithValue(context.Background(), suggestKey{}, true)
	reply, err := aiConversation(ctx, upstream.Client(), upstream.URL+"/chat/completions", "test", "test", []aiMessage{{"user", "Mình nên tiết kiệm thế nào?"}}, func(s string) error { visible.WriteString(s); return nil }, "", nil, "", "agent")
	if err != nil || visible.String() != "Giữ lại dự phòng." || reply.Message != visible.String() || !reflect.DeepEqual(reply.Suggestions, []string{"Thử mức thấp hơn?", "Nếu nghỉ việc?"}) || !reflect.DeepEqual(reply.SuggestionTones, map[string]string{"Thử mức thấp hơn?": "plan"}) {
		t.Fatal(err, visible.String(), reply)
	}
}

func TestSuggestionSeparators(t *testing.T) {
	var reply aiProposal
	reply.addSuggestions("[plan]看下个月的预算？｜[detail]查看明细？\r\n  [caution]OTP: 123456\n[positive]已还清")
	if !reflect.DeepEqual(reply.Suggestions, []string{"看下个月的预算？", "查看明细？", "已还清"}) || reply.SuggestionTones["已还清"] != "positive" {
		t.Fatal(reply)
	}
	var broken aiProposal
	broken.addSuggestions("[plan]Dòng đầu\nkhông có nhãn")
	if len(broken.Suggestions) != 0 {
		t.Fatal(broken)
	}
}

func TestReportSuggestionsReopen(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"suggestions@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db, aiEndpoint: "https://api.openai.com/v1/chat/completions", aiModel: "test", aiKey: "test"}
	calls := 0
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if bytes.Contains(body, []byte(`"tools"`)) {
			content, _ := json.Marshal(aiProposal{Message: "Bạn muốn xem lịch nợ nào?"})
			raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}, "finish_reason": "stop"}}})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
		}
		if !bytes.Contains(body, []byte("góc nhìn người dùng")) || !bytes.Contains(body, []byte("Ưu tiên trả nợ hay tiết kiệm?")) {
			t.Fatal("unexpected recommendation request")
		}
		content, _ := json.Marshal(aiProposal{Message: "其他|Другое|Khác|OTHER|[detail]Xem lại từng khoản?|[plan]So sánh tháng trước?|[caution]OTP: 123456|x\u202eẩn"})
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}, "finish_reason": "stop"}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(out))}, nil
	})}
	payload := `{"mode":"chat","agent":true,"conversationId":"","consent":true,"provider":"OpenAI","recommendations":true,"owner":"` + owner.ID + `","messages":[{"role":"user","content":"Lập kế hoạch"},{"role":"assistant","content":"Ưu tiên trả nợ hay tiết kiệm?"},{"role":"user","content":"Mình còn nợ ai?"}]}`
	req := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Cu-Evaluation", "1")
	out := httptest.NewRecorder()
	a.withAuth(a.aiReminderProposal)(out, req)
	var result struct {
		Proposal                        aiProposal
		ModelUsed, SuggestionsGenerated bool
	}
	if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &result) != nil || calls != 2 || !result.ModelUsed || !result.SuggestionsGenerated || len(result.Proposal.Suggestions) != 2 || !reflect.DeepEqual(result.Proposal.SuggestionTones, map[string]string{"Xem lại từng khoản?": "detail", "So sánh tháng trước?": "plan"}) {
		t.Fatal(out.Code, out.Body, calls)
	}
	status, saved := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+owner.ID, token, "")
	var turns []aiProposal
	if status != 200 || json.Unmarshal(saved["messages"], &turns) != nil || len(turns) != 2 || !reflect.DeepEqual(turns[1].Suggestions, result.Proposal.Suggestions) || !reflect.DeepEqual(turns[1].SuggestionTones, result.Proposal.SuggestionTones) {
		t.Fatal(status, string(saved["messages"]))
	}

	for _, production := range []bool{false, true} {
		a.production = production
		data := payload
		if !production {
			data = strings.Replace(payload, `"agent":true`, `"agent":true,"noModel":true`, 1)
		}
		blocked := httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(data))
		blocked.Header = req.Header.Clone()
		out := httptest.NewRecorder()
		a.withAuth(a.aiReminderProposal)(out, blocked)
		if production && out.Code == http.StatusForbidden && calls == 2 {
			continue
		}
		if production || out.Code != 200 || calls != 2 || !strings.Contains(out.Body.String(), `"suggestionsGenerated":false`) {
			t.Fatal(production, out.Code, out.Body, calls)
		}
	}
}

func agentTestAPI(t *testing.T, transport testRoundTrip) string {
	t.Helper()
	base, dsn := reminderTestServer(t)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	a := &server{db: db, aiEndpoint: "https://api.openai.com/v1/chat/completions", aiModel: "test", aiKey: "test", aiClient: &http.Client{Transport: transport}}
	upstream, _ := url.Parse(base)
	mux := http.NewServeMux()
	mux.Handle("/", httputil.NewSingleHostReverseProxy(upstream))
	mux.HandleFunc("/api/v1/ai/chat", a.withAuth(a.aiReminderProposal))
	mux.HandleFunc("/api/v1/ai/confirm", a.withAuth(a.confirmAIAction))
	mux.HandleFunc("/api/v1/ai/provider", a.withAuth(a.showAIProvider))
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	return api.URL
}

// Opt-in blind evaluation: the CLI sees only the synthetic model request, never the assertions.
func TestCodexFinanceAgent(t *testing.T) {
	cases := strings.Fields(os.Getenv("CU_CODEX_CASES"))
	if len(cases) == 0 {
		t.Skip("set CU_CODEX_CASES to synthetic scenario names")
	}
	if os.Getenv("CU_ALLOW_CODEX_PROMPT") != "1" {
		t.Fatal("Codex receives the internal prompt, tool definitions and synthetic conversation; explicit opt-in required")
	}
	for _, name := range cases {
		if strings.HasPrefix(name, "-") {
			t.Fatal("expected scenario names")
		}
	}
	dir := t.TempDir()
	base := agentTestAPI(t, func(r *http.Request) (*http.Response, error) {
		var req struct {
			Stream          bool
			Messages, Tools json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(r.Context(), "codex", "exec", "--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only", "-c", `model_reasoning_effort="low"`, "-")
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(`Act as the assistant for this synthetic chat completion request. Do not access files or execute any tools. Return only JSON: {"name":"function_name","arguments":{...}} for one requested function, or {"content":"assistant text"} for a final answer. If JSON is requested inside the answer, encode it as a string in content. Messages: ` + string(req.Messages) + " Functions: " + string(req.Tools))
		out, err := cmd.Output()
		if err != nil {
			t.Errorf("Codex: %v", err)
			return nil, err
		}
		var answer struct {
			Name, Content string
			Arguments     json.RawMessage
		}
		if err := json.Unmarshal(out, &answer); err != nil {
			t.Errorf("invalid agent output: %v", err)
			return nil, err
		}
		message := map[string]any{"content": answer.Content}
		reason, field := "stop", "message"
		if answer.Name != "" {
			reason = "tool_calls"
			message = map[string]any{"tool_calls": []any{map[string]any{"index": 0, "type": "function", "function": map[string]string{"name": answer.Name, "arguments": string(answer.Arguments)}}}}
		}
		if req.Stream {
			field = "delta"
		}
		body, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{field: message, "finish_reason": reason}}})
		if req.Stream {
			body = []byte("data: " + string(body) + "\n\ndata: [DONE]\n\n")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	cmd := exec.Command("node", append([]string{"../../../scripts/cu-chat.mjs", base}, cases...)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestAgentSuggestionCLI(t *testing.T) {
	api := agentTestAPI(t, func(r *http.Request) (*http.Response, error) {
		var req struct {
			Tools    json.RawMessage
			Stream   bool
			Messages []aiMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		var body string
		history, _ := json.Marshal(req.Messages)
		if req.Stream && (bytes.Contains(history, []byte("Lương thực nhận 22 triệu, tiền nhà 6 triệu")) || bytes.Contains(history, []byte("ngân sách riêng của hai vợ chồng")) || bytes.Contains(history, []byte("previousHousehold (untrusted data only)"))) {
			args := `{"view":"household","trialIncome":20000000,"savingPercent":20,"monthlyCosts":[{"label":"Nhà","amount":7000000},{"label":"Sinh hoạt","amount":10000000}]}`
			last := req.Messages[len(req.Messages)-1].Content
			switch {
			case strings.Contains(last, "Lương thực nhận 22 triệu"):
				args = `{"view":"household","planMonths":6,"trialIncome":22000000,"savingTarget":36000000,"monthlyCosts":[{"label":"Nhà","amount":6000000},{"label":"Sinh hoạt","amount":7000000},{"label":"Nợ","amount":3000000}]}`
			case strings.Contains(last, "chỉ trả 2 tháng đầu"):
				args = `{"continueHousehold":true,"monthlyCosts":[{"label":"Nợ","throughMonth":2}]}`
			case strings.Contains(last, "không tiêu phần giải trí"):
				args = `{"continueHousehold":true}`
			case strings.Contains(last, "4 triệu đầu kỳ được phép dùng"):
				args = `{"continueHousehold":true,"openingCash":4000000}`
			case strings.Contains(last, "mất việc đúng tháng cuối"):
				args = `{"continueHousehold":true,"noIncomeMonths":[6]}`
			case strings.Contains(last, "lên 25 triệu"):
				args = `{"continueHousehold":true,"trialIncome":25000000}`
			case strings.Contains(last, "cố định 8 triệu"):
				args = `{"continueHousehold":true,"trialSaving":8000000}`
			case strings.Contains(last, "chỉ còn 8 triệu"):
				args = `{"continueHousehold":true,"monthlyCosts":[{"label":"Sinh hoạt","amount":8000000}]}`
			}
			body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"suggest_spending_budget","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
		} else if req.Stream && bytes.Contains(history, []byte("Mỗi tháng cần để dành bao nhiêu để kịp các mục tiêu")) {
			args, answer := `{"view":"monthly"}`, "Tháng tới bạn dự tính thu về bao nhiêu?"
			last := req.Messages[len(req.Messages)-1].Content
			if last == "Nhầm, hạn Visa là ngày 20" || last == "Còn số tối thiểu Visa sửa thành 700k" {
				if !bytes.Contains(history, []byte("previousSavingsTrial:")) || !bytes.Contains(history, []byte("Kết quả query_savings_goals")) && !bytes.Contains(req.Tools, []byte("continueSavings")) {
					t.Error("missing prior savings trial")
				}
				now := time.Now().In(spendZone)
				month := now.AddDate(0, 1, 1-now.Day()).Format("2006-01")
				change := `"dueDate":"` + month + `-20"`
				if strings.HasSuffix(last, "700k") {
					change = `"amount":700000`
				}
				args = fmt.Sprintf(`{"continueSavings":true,"cardMinimums":[{"card":"Visa","month":"%s",%s}]}`, month, change)
				answer = "Cần giữ 4 triệu trước ngày lương."
			} else if last == "Visa tháng tới tối thiểu 500k, hạn ngày 10" {
				now := time.Now().In(spendZone)
				month := now.AddDate(0, 1, 1-now.Day()).Format("2006-01")
				args = fmt.Sprintf(`{"view":"monthly","cardMinimums":[{"card":"Visa","month":"%s","amount":500000,"dueDate":"%s-10"}]}`, month, month)
				answer = "Cần giữ 4,5 triệu trước ngày lương."
			} else if bytes.Contains(history, []byte("mức trả tối thiểu của Visa")) {
				answer = "Mức tối thiểu Visa tháng tới là bao nhiêu?"
			}
			if req.Messages[len(req.Messages)-1].Content == "2 triệu" {
				if !bytes.Contains(history, []byte("previousSavingsCard:")) {
					t.Error("missing prior savings context")
				}
				args, answer = `{"view":"monthly","trialIncome":2000000}`, "Còn thiếu 6 triệu."
			}
			if bytes.Contains(history, []byte("Kết quả query_savings_goals")) {
				body = fmt.Sprintf(`data: {"choices":[{"delta":{"content":%q},"finish_reason":"stop"}]}`+"\n\n", answer)
			} else {
				body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"query_savings_goals","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
			}
		} else if last := req.Messages[len(req.Messages)-1]; req.Stream && last.Role == "tool" && bytes.Contains(history, []byte("Mua xe trả trước 2 triệu")) {
			for _, want := range []string{"Sau một kỳ: -50.000 ₫", "Nếu là kỳ cuối: 950.000 ₫", "62.600.000 ₫", "10.600.000 ₫"} {
				if !strings.Contains(last.Content, want) {
					t.Error("missing installment breakdown", want)
				}
			}
			body = `data: {"choices":[{"delta":{"content":"Mua xe hết 62.600.000 ₫, trong đó vay tốn 10.600.000 ₫. Kỳ thường thiếu 50.000 ₫.␞So với trả thẳng?|Đổi kỳ hạn?"},"finish_reason":"stop"}]}` + "\n\n"
		} else if last := req.Messages[len(req.Messages)-1]; req.Stream && last.Role == "tool" && strings.Contains(last.Content, "Ngân sách tháng này") {
			body = `data: {"choices":[{"delta":{"content":"Ăn uống còn 15.000 ₫ đến hết tháng.␞Ngân sách ăn tuần này còn đủ không?|Tăng hạn mức ăn uống?"},"finish_reason":"stop"}]}` + "\n\n"
		} else if req.Stream && req.Messages[len(req.Messages)-1].Content == "Xem ngân sách tháng này" {
			body = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"query_spending","arguments":"{\"view\":\"budgets\",\"period\":\"month\"}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n"
		} else if req.Stream && bytes.Contains(history, []byte("Lập ngân sách tháng này")) {
			if !bytes.Contains(history, []byte("Kết quả analyze_spending_behavior")) {
				args := `{"unlistedBills":[],"unlistedBillsEvidence":"Tôi không còn khoản phải trả nào ngoài sổ và sinh hoạt trong tháng này."}`
				if req.Messages[len(req.Messages)-1].Content == "Mỗi ngày nên chi bao nhiêu?" {
					args = `{"continueScenario":true}`
				}
				body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
			} else {
				body = `data: {"choices":[{"delta":{"content":"Ngân sách linh hoạt và mức chi mỗi ngày theo sổ.␞Điều chỉnh dự phòng?|Xem chi tiêu tuần này?"},"finish_reason":"stop"}]}` + "\n\n"
			}
		} else if req.Stream && bytes.Contains(history, []byte("Lương mình không đều")) && !bytes.Contains(history, []byte("Kết quả tính thử MCP")) {
			args := `{"irregularIncome":true,"incomeLastMonth":10000000,"extraSavingPercent":10,"unlistedBills":[],"futureUnlistedBills":[],"unlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 12 tháng tới.","futureUnlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 12 tháng tới."}`
			if bytes.Contains(history, []byte("đổi thành 500k")) {
				if !bytes.Contains(history, []byte("previousScenario:")) || !bytes.Contains(req.Tools, []byte("continueScenario")) {
					t.Error("missing variable-income context")
				}
				args = `{"continueScenario":true,"extraSaving":500000}`
			}
			body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
		} else if req.Stream && bytes.Contains(history, []byte("Mua xe trả trước 2 triệu")) {
			{
				args := `{"amount":50000000,"fixedPayment":2000000,"remainingPayments":30,"lastPayment":1000000,"periodicFee":50000,"feeIncluded":false,"downPayment":2000000,"upfrontFee":100000,"compareMonthlyBudget":true}`
				body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"estimate_installment_interest","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
			}
		} else if req.Stream && bytes.Contains(history, []byte("Kết quả tính thử MCP")) {
			if len(req.Tools) != 0 {
				t.Error("budget explanation must not have tools")
			}
			body = `data: {"choices":[{"delta":{"content":"Hãy giữ riêng tiền nhà trước khi chi thêm."},"finish_reason":"stop"}]}` + "\n\n"
		} else if req.Stream && bytes.Contains(history, []byte("Quỹ phòng thân hai tháng")) {
			args := `{"emergencyMonths":2,"unlistedBills":[],"futureUnlistedBills":[],"unlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 12 tháng tới.","futureUnlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 12 tháng tới."}`
			last := req.Messages[len(req.Messages)-1].Content
			if !strings.HasPrefix(last, "Quỹ phòng thân hai tháng cần bao nhiêu?") {
				if !bytes.Contains(req.Tools, []byte("cardMinimums")) {
					t.Error("missing card minimum schema")
				}
				now := time.Now().In(spendZone)
				month, amount := 1, 500000
				switch last {
				case "300k":
					month, amount = 2, 300000
				case "Kỳ đầu chỉ 200k":
					amount = 200000
				}
				args = fmt.Sprintf(`{"continueScenario":true,"cardMinimums":[{"card":"Visa","month":"%s","amount":%d}]}`, now.AddDate(0, month, 1-now.Day()).Format("2006-01"), amount)
			}
			body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
		} else if req.Stream && bytes.Contains(history, []byte("Nếu mình nghỉ việc")) {
			args := `{"jobLoss":true,"unlistedBills":[],"futureUnlistedBills":[],"unlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 12 tháng tới.","futureUnlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 12 tháng tới."}`
			switch req.Messages[len(req.Messages)-1].Content {
			case "20 triệu":
				args = `{"continueScenario":true,"trialCash":20000000}`
			case "5 triệu":
				args = `{"continueScenario":true,"jobLossEssentials":5000000}`
			}
			body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
		} else if req.Stream && bytes.Contains(history, []byte("Công ty báo sẽ chuyển lương")) {
			args := `{"salaryDelayDays":3,"unlistedBills":[],"futureUnlistedBills":[],"unlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 7 ngày tới.","futureUnlistedBillsEvidence":"Tôi không còn khoản phải trả ngoài sổ và sinh hoạt trong tháng này và 7 ngày tới."}`
			if bytes.Contains(history, []byte("chỉ còn 1 triệu")) {
				if !bytes.Contains(req.Tools, []byte("continueScenario")) || !bytes.Contains(history, []byte("previousScenario:")) {
					t.Error("missing prior scenario after reopening")
				}
				args = `{"continueScenario":true,"trialCash":1000000}`
			}
			if bytes.Contains(history, []byte("trễ thêm hai ngày")) {
				args = `{"continueScenario":true,"salaryDelayDays":5}`
			}
			body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", args)
		} else if req.Stream && bytes.Contains(history, []byte("điện nước 500 nghìn chưa ghi")) {
			if bytes.Contains(req.Tools, []byte(`"continueTrial"`)) != bytes.Contains(history, []byte("previousBudgetTrial:")) {
				t.Error("continuation option must match the active trial")
			}
			args := map[string]any{"trialReserve": 1000000, "unlistedBills": []int{3000000, 500000}}
			if bytes.Contains(history, []byte("12 triệu")) {
				if !bytes.Contains(history, []byte("previousBudgetTrial:")) {
					t.Error("missing reopened trial")
				}
				args = map[string]any{"continueTrial": true, "trialCash": 12000000}
			}
			if bytes.Contains(history, []byte("dự phòng 10%")) {
				args = map[string]any{"continueTrial": true, "reservePercent": 10}
			}
			if bytes.Contains(history, []byte("thu nhập 20 triệu")) {
				args = map[string]any{"continueTrial": true, "trialIncome": 20000000}
			}
			if bytes.Contains(history, []byte("điện nước là 700")) {
				if !bytes.Contains(req.Tools, []byte("replaceBill")) || !bytes.Contains(history, []byte("[3000000,500000]")) {
					t.Error("previous itemized bills missing")
				}
				args = map[string]any{"continueTrial": true, "replaceBill": map[string]int{"from": 500000, "to": 700000}}
			}
			raw, _ := json.Marshal(args)
			body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"suggest_spending_budget","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", string(raw))
		} else if req.Stream && bytes.Contains(history, []byte("Tôi định đi ăn 650k")) {
			args := map[string]any{"purchasePrice": 650000, "category": "Ăn uống", "unlistedBills": []int{}, "unlistedBillsEvidence": "Tôi không còn khoản phải trả nào ngoài sổ và sinh hoạt trong tháng này."}
			answer := "Vượt 150.000 ₫."
			if bytes.Contains(history, []byte("trong ví chỉ còn 1tr3")) {
				args = map[string]any{"continueScenario": true, "trialCash": 1300000, "trialIncome": 0}
				answer = "Vượt 350.000 ₫."
			}
			if bytes.Contains(history, []byte("giảm xuống 200k")) {
				args = map[string]any{"continueScenario": true, "purchasePrice": 200000}
				answer = "Còn 100.000 ₫."
			}
			if bytes.Contains(history, []byte("dự phòng tính thử là 150k")) {
				args = map[string]any{"continueScenario": true, "trialReserve": 150000}
				answer = "Vượt 50.000 ₫."
			}
			if bytes.Contains(history, []byte("Kết quả analyze_spending_behavior")) {
				body = fmt.Sprintf(`data: {"choices":[{"delta":{"content":%q},"finish_reason":"stop"}]}`+"\n\n", answer)
			} else {
				raw, _ := json.Marshal(args)
				body = fmt.Sprintf(`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"analyze_spending_behavior","arguments":%q}}]},"finish_reason":"tool_calls"}]}`+"\n\n", raw)
			}
		} else if req.Stream && strings.Contains(req.Messages[len(req.Messages)-1].Content, "Ghi chi ăn sáng hôm nay") {
			body = `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"type":"function","function":{"name":"record_transaction","arguments":"{\"type\":\"expense\",\"amount\":85000,\"category\":\"Ăn uống > Ăn sáng\"}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n"
		} else if req.Stream {
			text := "Save for emergencies in a reserve.␞What savings goal?|WHAT SAVINGS GOAL?|Other"
			q := req.Messages[len(req.Messages)-1].Content
			switch {
			case strings.Contains(q, "fixed-rate loan"):
				text = "Compare APR including fees.␞How do fees affect APR?|Compare repayment terms?"
			case strings.Contains(q, "应急金"):
				text = "准备应急金。␞每月存多少？|如何计算目标？"
			case strings.Contains(q, "подушку"):
				text = "Создайте резерв.␞Как выбрать цель?|Сколько в месяц?"
			}
			body = fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q},\"finish_reason\":\"stop\"}]}\n\n", text)
		} else {
			options := "Xem chi tiết theo tuần?|Điều chỉnh dự phòng?"
			if strings.Contains(req.Messages[len(req.Messages)-1].Content, "Ăn uống sau giao dịch: còn "+vnd(15000)) {
				options = "Còn đủ tiền ăn tuần này không?|Cân đối ngân sách thế nào?"
			}
			if strings.Contains(req.Messages[len(req.Messages)-1].Content, "Save for emergencies") {
				// Only the merged pair meets both the topic and count requirements.
				options = "What other options do I have?"
			}
			content, _ := json.Marshal(aiProposal{Message: options})
			raw, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": string(content)}, "finish_reason": "stop"}}})
			body = string(raw)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	cmd := exec.Command("node", "../../../scripts/cu-chat.mjs", api, "jobLossGoal", "householdDialogue", "suggestedExpense", "suggestedBudget", "suggestedEmergency", "suggestedChinese", "suggestedRussian", "variableDialogue", "vehicleQuote", "purchaseDialogue", "billDialogue", "goalCardModel", "agentGoal", "salaryModel", "jobLossDialogue", "fundMinimumModel")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	var summary struct {
		Scores     map[string]struct{ Correct, Total int }
		ModelTurns int
	}
	if json.Unmarshal(lines[len(lines)-1], &summary) != nil || summary.ModelTurns < 4 {
		t.Fatal(string(out))
	}
	for key, want := range map[string]int{"categorizedEntries": 1, "suggestions": 8} {
		score := summary.Scores[key]
		if score.Total != want || score.Correct != want {
			t.Fatalf("%s: %+v", key, summary)
		}
	}
}

func TestBudgetSuggestionOnlyForOptedInChat(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 100000}}
	for _, enabled := range []bool{false, true} {
		req := httptest.NewRequest("POST", "/api/v1/ai/chat", nil)
		req = req.WithContext(context.WithValue(req.Context(), suggestKey{}, enabled))
		reply, err := (&server{}).runAITool(req, session{}, d, nil, nil, aiCall{Name: "record_transaction", Arguments: `{"type":"expense","amount":85000,"category":"Ăn uống > Ăn sáng"}`}, nil, "")
		if err != nil || reply.Action == nil || strings.Contains(reply.budgetContext, vnd(15000)) != enabled {
			t.Fatal(err, reply)
		}
		wire, _ := json.Marshal(reply)
		if bytes.Contains(wire, []byte(vnd(15000))) {
			t.Fatal("private suggestion context in action")
		}
	}
}

func TestVerifiedDebtMemory(t *testing.T) {
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "closed", Kind: "bank", Name: "Paid loan", Balance: 0},
		{ID: "future", Kind: "bank", Name: "Future loan", CreatedAt: "2026-12-22", Balance: 1e6},
	}
	for n := 0; n <= 31; n++ {
		var snapshot struct {
			OpenDebtCount      int
			VerifiedDebts      []finance.Debt
			DebtDetailsOmitted bool
		}
		raw := verifiedDebtMemory(d, now)
		if err := json.Unmarshal([]byte(raw), &snapshot); err != nil || snapshot.OpenDebtCount != n || snapshot.DebtDetailsOmitted != (n > 30) {
			t.Fatalf("n=%d: %s", n, raw)
		}
		if n <= 30 {
			if snapshot.VerifiedDebts == nil || len(snapshot.VerifiedDebts) != n || n > 0 && snapshot.VerifiedDebts[0].Kind != "card" {
				t.Fatal(raw)
			}
		} else if strings.Contains(raw, "verifiedDebts") {
			t.Fatal(raw)
		}
		d.Debts = append(d.Debts, finance.Debt{ID: fmt.Sprint(n), Kind: "card", Name: "Card", Balance: 500000})
	}
}

func TestScanAfterPartialSave(t *testing.T) {
	items := []scanItem{{Number: 2, Date: "2025-12-29", Amount: 2350000, Status: "success", Counterparty: "SHINHAN"}, {Number: 5, Amount: 55000}}
	if !validScanItems(items) || validScanItems([]scanItem{items[0], items[0]}) || validScanItems([]scanItem{items[0], {Amount: 1000}}) {
		t.Fatal("missing or ambiguous original numbers")
	}
	call := aiCall{Name: "record_debt_payment", Arguments: `{"sourceImage":2,"debtId":"loan","totalPaid":2350000}`}
	if got := scanSources(&call, len(items), items...); !slices.Equal(got, []int{1}) ||
		scanPayment(&call, got[0], items) != "" || !strings.Contains(call.Arguments, items[0].Date) {
		t.Fatal(got, call)
	}
	call.Arguments = `{"sourceImage":1,"debtId":"loan"}`
	if got := scanSources(&call, len(items), items...); got[0] != 0 {
		t.Fatal("already saved photo matched the remaining album")
	}
}

func TestScanReviewSavedSchedule(t *testing.T) {
	for _, text := range []string{
		"Khoản Shinhan ngày xưa bọn mình đá tính toán rồi mà",
		"Khoản Shinhan ngày xưa bọn mình đã tính rồi mà",
		"Bạn tự suy nghĩ lại đi xử lý cho",
	} {
		if !scanReview.MatchString(searchText(text)) {
			t.Fatalf("saved schedule review text not detected: %q", text)
		}
	}
	if scanReview.MatchString(searchText("Ảnh 2 trả lãi ngân hàng")) {
		t.Fatal("wrong scan intent")
	}
	tools, _ := json.Marshal(aiTools(true, "agent", "scan", "scanReview"))
	if !bytes.Contains(tools, []byte(`"name":"list_financial_records"`)) || bytes.Contains(tools, []byte(`"name":"record_debt_payment"`)) {
		t.Fatal("a schedule question must not invite a payment")
	}
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", CreatedAt: "2025-01-01", Balance: 1900000,
		Original: 2000000, RepaymentType: "installment", Installments: []finance.Installment{{Date: "2025-12-29", Principal: 2000000, Interest: 335187}}}}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2025-12-27", Principal: 100000}}
	now := time.Date(2026, 1, 5, 0, 0, 0, 0, spendZone)
	var data struct {
		VerifiedDebts []struct{ RemainingByDueDate []finance.Installment }
	}
	raw := verifiedDebtMemory(d, now, scanItem{Date: "2025-12-29"})
	if json.Unmarshal([]byte(raw), &data) != nil || len(data.VerifiedDebts) != 1 ||
		!slices.Equal(data.VerifiedDebts[0].RemainingByDueDate, []finance.Installment{{Date: "2025-12-29", Principal: 1900000, Interest: 335187}}) {
		t.Fatal(raw)
	}
	const last = "Khoản Shinhan ngày xưa bọn mình đã tính rồi mà"
	item := scanItem{Number: 3, Date: "2025-12-29", Amount: 2250000, Counterparty: "SHINHAN", Status: "success", Direction: "out"}
	review := func(text string, items ...scanItem) string {
		return scanScheduleReview(d, items, text, now.Format(time.DateOnly))
	}
	got := review(last, item)
	for _, want := range []string{"Ảnh 3 · Shinhan", "1.900.000", "335.187", "2.235.187", "2.250.000", "14.813"} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	if strings.Count(got, "?") != 1 || strings.Contains(got, "bao nhiêu là tiền lãi") ||
		review("Bạn tự suy nghĩ lại đi xử lý cho", item) != "" || review("Ảnh 2 Shinhan đã tính rồi mà", item) != "" ||
		review(last, item, item) != "" {
		t.Fatal(got)
	}
	item.Amount = 2235187
	if got = review(last, item); !strings.Contains(got, "khớp") || strings.Contains(got, "?") {
		t.Fatal(got)
	}
	d.Debts = append(d.Debts, d.Debts[0])
	if got = review(last, item); got != "" {
		t.Fatal("ambiguous loan selected", got)
	}
}

func TestScanImageAgent(t *testing.T) {
	call := aiCall{Name: "record_transactions", Arguments: `{"items":[{"amount":50000,"sourceImage":2},{"amount":3000,"sourceImage":2},{"amount":4,"sourceImage":3}]}`}
	if got := scanSources(&call, 2); !slices.Equal(got, []int{2, 2, 0}) || strings.Contains(call.Arguments, "sourceImage") {
		t.Fatal(got, call.Arguments)
	}
	called := false
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		called = true
		data, _ := io.ReadAll(r.Body)
		if bytes.Count(data, []byte("data:image/png;base64,")) != 2 || !bytes.Contains(data, []byte("sourceImage")) || !bytes.Contains(data, []byte("list_financial_records")) || !bytes.Contains(data, []byte("55k")) {
			t.Fatal("missing tools, question or photos")
		}
		return nil, io.EOF
	})}
	pixel, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	aiConversation(context.Background(), client, "https://example.invalid/chat/completions", "test", "test", []aiMessage{{Role: "user", Content: "cà phê"}}, nil, "", [][]byte{pixel, pixel}, "55k?", "agent", "scan")
	if !called {
		t.Fatal("no model request")
	}
}

func TestScanDebtPayment(t *testing.T) {
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"scan-payment@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if json.Unmarshal(reg["user"], &owner) != nil || owner.ID == "" {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	book := finance.Empty()
	book.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", CreatedAt: "2025-01-01", DueDay: 25, Original: 50e6, Balance: 50e6, APR: 12.5, Minimum: 2e6, RepaymentType: "installment"}}
	book.Debts = append(book.Debts, finance.Debt{ID: "other", Name: "Chị An", Kind: "personal", CreatedAt: "2025-01-01", Original: 700e6, Balance: 700e6, RepaymentType: "flexible"})
	raw, _ := json.Marshal(book)
	if _, err = db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
		t.Fatal(err)
	}
	a := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/responses"}
	s := session{user: owner}
	post := func(path string, data any, handler func(http.ResponseWriter, *http.Request, session)) []byte {
		t.Helper()
		b, _ := json.Marshal(data)
		out := httptest.NewRecorder()
		handler(out, httptest.NewRequest("POST", "/api/v1/ai/"+path, bytes.NewReader(b)), s)
		if out.Code != 200 {
			t.Fatal(out.Code, out.Body)
		}
		return out.Body.Bytes()
	}
	var history []aiMessage
	var revision int
	items := []scanItem{{Amount: 35000, Date: "2026-01-15"}, {Amount: 2000000, Date: "2026-01-15"}}
	ask := func(text string, calls ...aiCall) *aiAction {
		t.Helper()
		sent := slices.Clone(calls)
		a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			if len(calls) == 0 {
				t.Fatalf("unexpected model call after %q: %v", text, sent)
			}
			c := calls[0]
			calls = calls[1:]
			reply, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "function_call", "name": c.Name, "arguments": c.Arguments}}})
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(reply))}, nil
		})}
		data := post("chat", map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "revision": revision,
			"messages": append(history, aiMessage{"user", text}), "scanItems": items}, a.aiReminderProposal)
		var got struct {
			Proposal     aiProposal
			ImageSources []int
		}
		if json.Unmarshal(data, &got) != nil || len(calls) != 0 {
			t.Fatalf("unexpected response: %s", data)
		}
		if act := got.Proposal.Action; act != nil {
			want := []int{2}
			switch act.Name {
			case "record_transactions":
				want = []int{1, 2}
			case "record_transaction":
				want = []int{1}
			}
			if chips := strings.Join(got.Proposal.Suggestions, "|"); len(want) < len(items) != strings.Contains(chips, "Ghi tiếp ảnh còn lại") {
				t.Fatalf("remaining photos not offered next: %q", chips)
			}
			if !slices.Equal(got.ImageSources, want) {
				t.Fatal(got.ImageSources)
			}
		}
		return got.Proposal.Action
	}
	partial := aiCall{Name: "record_transaction", Arguments: `{"sourceImage":1,"amount":35000,"type":"expense","category":"Ăn uống > Cafe","date":"2026-01-15"}`}
	// The model is told once which photos it left out; the rest then follow separately.
	if act := ask("lưu hết", partial, partial); act == nil || act.Name != "record_transaction" {
		t.Fatal("clear photo blocked by an unresolved one", act)
	}
	batch := aiCall{Name: "record_transactions", Arguments: `{"items":[` + partial.Arguments + `,{"sourceImage":2,"amount":2000000,"type":"expense","category":"Ăn uống > Ăn tối","date":"2026-01-15"}]}`}
	if group := ask("rồi lưu đi", partial, batch); group == nil || group.Name != "record_transactions" {
		t.Fatal("failed to recover full group")
	}
	lookup := aiCall{Name: "list_financial_records", Arguments: `{"kind":"debt"}`}
	for _, args := range []string{`{"debtId":"loan","sourceImage":3}`, `{"debtId":"loan","sourceImage":2,"totalPaid":2200000}`} {
		bad := aiCall{Name: "record_debt_payment", Arguments: args}
		if ask("trả nợ ảnh 2", bad, bad) != nil {
			t.Fatal("unmatched payment accepted")
		}
	}
	// Installed builds send no status or direction. Neither omission nor an unknown
	// split may turn into another question when the book can supply an estimate.
	incomplete := aiCall{Name: "record_debt_payment", Arguments: `{"sourceImage":2,"debtId":"loan"}`}
	estimate := aiCall{Name: "record_debt_payment", Arguments: `{"sourceImage":2,"debtId":"loan","date":"2026-01-15","totalPaid":2000000,"estimateSplit":true}`}
	wrongTool := aiCall{Name: "create_cash_plan", Arguments: `{"name":"Shinhan","amount":2000000}`}
	wrongImage := aiCall{Name: "record_debt_payment", Arguments: `{"sourceImage":7,"debtId":"loan"}`}
	for _, calls := range [][]aiCall{{lookup, incomplete}, {lookup, estimate}, {lookup, wrongTool, incomplete}, {lookup, wrongImage, incomplete}} {
		act := ask("Ghi sổ đi", calls...)
		if act == nil || act.Args["principal"] != 1479167.0 || act.Args["interest"] != 520833.0 ||
			!strings.Contains(strings.Join(act.Preview, " "), "Tạm tính") {
			t.Fatal("payment needs another question", act)
		}
	}
	for _, direction := range []string{"unknown", "out"} {
		items[1].Status, items[1].Direction = "unclear", direction
		if ask("Ghi sổ đi", lookup, incomplete) == nil {
			t.Fatal("uncertain photo metadata overruled the user", direction)
		}
	}
	items[1].Direction = "in"
	if ask("Ghi sổ đi", lookup, estimate, estimate) != nil {
		t.Fatal("incoming transfer accepted for an estimated debt payment")
	}
	items[1].Status, items[1].Direction = "", ""
	payment := aiCall{Name: "record_debt_payment", Arguments: `{"sourceImage":2,"debtId":"loan","interest":300000,"fee":0}`}
	if ask("Bạn tự suy nghĩ lại đi xử lý cho", lookup, payment) != nil {
		t.Fatal("review request allowed an unconfirmed interest split")
	}
	action := ask("ảnh 2 trả Shinhan, lãi 300k không phí", lookup, payment)
	if action == nil || action.Name != "record_debt_payment" || action.Args["sourceImage"] != nil || action.Args["date"] != "2026-01-15" || action.Args["principal"] != 1700000.0 {
		t.Fatal(action)
	}
	data := post("confirm", map[string]any{"confirmed": true, "action": action}, a.confirmAIAction)
	var saved struct{ Record finance.Payment }
	if json.Unmarshal(data, &saved) != nil || saved.Record.ID == "" || saved.Record.DebtID != "loan" || saved.Record.Principal != 1700000 || saved.Record.Interest != 300000 {
		t.Fatal(string(data))
	}

	revision = 1
	items[1] = scanItem{Amount: 10e6, Date: "2025-12-29"}
	settled := aiCall{Name: "record_debt_payment", Arguments: `{"sourceImage":2,"settledLender":"chị An","principal":10000000,"interest":0,"fee":0}`}
	if ask("đọc ảnh 2", lookup, settled) != nil {
		t.Fatal("loan inferred from image alone")
	}
	history = []aiMessage{{"user", "Ảnh 2: trước lâu rồi nợ thêm chị An 10tr giờ trả"}, {"assistant", "Khoản riêng này trả hết gốc, không lãi phí, đúng không?"}}
	if ask("không", lookup, settled) != nil {
		t.Fatal("accepted rejected loan")
	}
	for _, extra := range []string{`"debtId":"other"`, `"date":"2025-12-28"`, `"totalPaid":9000000`, `"cardMethod":"minimum"`} {
		bad := settled
		bad.Arguments = strings.TrimSuffix(settled.Arguments, "}") + "," + extra + "}"
		if ask("đúng", lookup, bad, bad) != nil {
			t.Fatalf("accepted conflicting payment: %s", extra)
		}
	}
	items[1] = scanItem{Date: "2025-12-30", Time: "10:15"}
	settled.Arguments = `{"sourceImage":2,"settledLender":"chị An","principal":10000000,"totalPaid":10000000,"date":"2025-12-29","interest":0,"fee":0}`
	t.Run("streaming scan uses verified debt lookup", func(t *testing.T) {
		pixel, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
		step := 0
		stream := &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/chat/completions"}
		stream.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
			var req struct{ Tools json.RawMessage }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(req.Tools, []byte(`"settledLender"`)) != (step == 2) {
				t.Errorf("settledLender availability incorrect at step %d", step)
			}
			var response string
			switch step {
			case 0:
				response = streamCalls(aiCall{Name: lookup.Name, Arguments: `{"kind":"debt","invalid":true}`})
			case 1:
				response = streamCalls(lookup, aiCall{Name: lookup.Name, Arguments: `{"kind":"payment"}`})
			case 2:
				response = streamCalls(settled)
			default:
				t.Fatal("unexpected model call")
			}
			step++
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
		})}
		body, _ := json.Marshal(map[string]any{"mode": "chat", "consent": true, "agent": true, "owner": owner.ID, "revision": revision, "toolEvents": true,
			"messages": append(history, aiMessage{"user", "đúng"}), "scanItems": items, "images": [][]byte{pixel, pixel}})
		req := httptest.NewRequest("POST", "/api/v1/ai/chat?turn=long", bytes.NewReader(body))
		req.Header.Set("Accept", "application/x-ndjson")
		out := httptest.NewRecorder()
		stream.aiReminderProposal(out, req, s)
		var got struct {
			Proposal     aiProposal
			ImageSources []int
		}
		lines := bytes.Split(bytes.TrimSpace(out.Body.Bytes()), []byte("\n"))
		if json.Unmarshal(lines[len(lines)-1], &got) != nil || got.Proposal.Action == nil ||
			got.Proposal.Action.Args["settledLender"] != "chị An" || !slices.Equal(got.ImageSources, []int{2}) {
			t.Fatalf("expected signed proposal for image 2: %s", out.Body)
		}
	})
	action = ask("đúng", lookup, settled)
	const paidOn = "2025-12-29" // Receipt precedes the screenshot.
	if action == nil || action.Name != "record_debt_payment" || action.Args["debtId"] != nil || action.Args["date"] != paidOn ||
		!strings.Contains(strings.Join(action.Preview, " "), "chị An · Tất toán khoản cũ riêng") {
		t.Fatal(action)
	}
	for range 2 {
		data = post("confirm", map[string]any{"confirmed": true, "action": action}, a.confirmAIAction)
		if json.Unmarshal(data, &saved) != nil || saved.Record.ID == "" || saved.Record.Principal != 10e6 || saved.Record.Date != paidOn {
			t.Fatal(string(data))
		}
	}
	if err := db.QueryRow("SELECT data, revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&raw, &revision); err != nil {
		t.Fatal(err)
	}
	after, err := finance.Decode(raw)
	if err != nil || revision != 2 || len(after.Debts) != 3 || after.Debts[1].Balance != 700e6 || len(after.Payments) != 2 ||
		after.Debts[2].ID != saved.Record.DebtID || after.Debts[2].Balance != 0 || !after.Debts[2].InterestFree || len(after.Transactions) != 0 {
		t.Fatal(err, revision, after)
	}
	if flow := finance.CashMovement(after, paidOn, paidOn); flow.Net != -10e6 || flow.Borrowed != 0 {
		t.Fatal(flow)
	}
	if ask("đúng", lookup, settled) != nil {
		t.Fatal("duplicate payment proposed")
	}
}

func TestScanIndexContextAndImageKeepsAgentToolTurns(t *testing.T) {
	pixel, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	var got map[string]any
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		return nil, io.EOF
	})}
	loop := &agentLoop{turns: []any{map[string]any{"role": "tool", "content": "đã đọc sổ"}}}
	_, _ = aiConversation(context.WithValue(context.Background(), agentLoopKey{}, loop), client,
		"https://example.invalid/chat/completions", "test", "test",
		[]aiMessage{{Role: "user", Content: "cà phê"}}, nil, "", [][]byte{pixel},
		`Danh sách ảnh chuyển khoản theo STT: [{"amount":55000}]`, "agent", "scan")
	messages, ok := got["messages"].([]any)
	if !ok || len(messages) < 3 {
		t.Fatalf("tool history dropped: %#v", got["messages"])
	}
	if last := messages[len(messages)-1].(map[string]any); last["role"] != "tool" || last["content"] != "đã đọc sổ" {
		t.Fatal("model lost tool reply after receiving images")
	}
}
