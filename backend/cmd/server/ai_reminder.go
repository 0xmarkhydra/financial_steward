package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"financialsteward/backend/internal/finance"
)

type aiProposal struct {
	call     *aiCall
	Action   *aiAction `json:"action,omitempty"`
	Message  string    `json:"message"`
	Title    string    `json:"title"`
	DueAt    string    `json:"dueAt"`
	TimeZone string    `json:"timeZone"`
}

type aiMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (a *server) configureAI() {
	if os.Getenv("AI_REMINDERS_ENABLED") != "1" {
		return
	}
	key, model := strings.TrimSpace(os.Getenv("OPENAI_API_KEY")), strings.TrimSpace(os.Getenv("OPENAI_MODEL"))
	if key == "" || model == "" {
		return
	}
	base := strings.TrimSpace(os.Getenv("OPENAI_BASE_URL"))
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return
	}
	var suffix string
	switch strings.TrimSpace(os.Getenv("OPENAI_API_MODE")) {
	case "", "responses":
		suffix = "/responses"
	case "chat_completions":
		suffix = "/chat/completions"
	default:
		return
	}
	a.aiKey, a.aiModel = key, model
	a.aiEndpoint = strings.TrimRight(u.String(), "/") + suffix
	a.aiClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func reserveAIRequest(ctx context.Context, db *sql.DB, owner string) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var count int
	err = tx.QueryRowContext(ctx, `INSERT INTO ai_global_quota(id, requests, reset_at)
		VALUES (1, 1, now() + interval '24 hours')
		ON CONFLICT (id) DO UPDATE SET
		requests = CASE WHEN ai_global_quota.reset_at <= now() THEN 1 ELSE ai_global_quota.requests + 1 END,
		reset_at = CASE WHEN ai_global_quota.reset_at <= now() THEN now() + interval '24 hours' ELSE ai_global_quota.reset_at END
		WHERE ai_global_quota.reset_at <= now() OR ai_global_quota.requests < 1000
		RETURNING requests`).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO ai_request_quota(user_id, requests, reset_at)
		VALUES ($1, 1, now() + interval '24 hours')
		ON CONFLICT (user_id) DO UPDATE SET
		requests = CASE WHEN ai_request_quota.reset_at <= now() THEN 1 ELSE ai_request_quota.requests + 1 END,
		reset_at = CASE WHEN ai_request_quota.reset_at <= now() THEN now() + interval '24 hours' ELSE ai_request_quota.reset_at END
		WHERE ai_request_quota.reset_at <= now() OR ai_request_quota.requests < 20
		RETURNING requests`, owner).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (a *server) aiReminderProposal(w http.ResponseWriter, r *http.Request, s session) {
	var input struct {
		Revision     *int64      `json:"revision"`
		ToolEvents   bool        `json:"toolEvents"`
		Conversation *string     `json:"conversationId"`
		Consent      bool        `json:"consent"`
		Messages     []aiMessage `json:"messages"`
		Owner        string      `json:"owner"`
		Mode         string      `json:"mode"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !input.Consent {
		fail(w, http.StatusBadRequest, "Cần đồng ý chia sẻ tin nhắn với nhà cung cấp AI.")
		return
	}
	if a.aiKey == "" || a.aiModel == "" || a.aiClient == nil || a.aiEndpoint == "" {
		fail(w, http.StatusServiceUnavailable, "Trợ lý AI chưa được kích hoạt.")
		return
	}
	if !validAIConversation(input.Messages) {
		fail(w, http.StatusBadRequest, "Tin nhắn không hợp lệ.")
		return
	}
	if input.Mode != "" && input.Mode != "finance" && input.Mode != "mcp" && input.Mode != "chat" {
		fail(w, http.StatusBadRequest, "Chế độ AI không hợp lệ.")
		return
	}
	if input.Conversation != nil && (input.Mode != "chat" || (*input.Conversation != "" && !validReminderUUID(*input.Conversation))) {
		fail(w, 400, "Mã trò chuyện không hợp lệ.")
		return
	}
	var financeContext []string
	var d finance.Data
	var revision int64
	if (input.Mode == "mcp" || input.Mode == "chat") && input.Owner != s.user.ID {
		fail(w, 409, "Tài khoản đã thay đổi.")
		return
	}
	loadBook := func() bool {
		var raw []byte
		if err := a.db.QueryRowContext(r.Context(), "SELECT revision,data FROM financial_states WHERE user_id=$1", s.user.ID).Scan(&revision, &raw); err != nil {
			fail(w, http.StatusServiceUnavailable, "Không thể tải dữ liệu tài chính.")
			return false
		}
		var err error
		d, err = finance.Decode(raw)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "Dữ liệu tài chính không hợp lệ.")
			return false
		}
		return true
	}
	if input.Mode == "chat" {
		financeContext = []string{"", "mcp"}
	} else if input.Mode != "" {
		if !loadBook() {
			return
		}
		financeContext = []string{aiFinanceSummary(d, time.Now())}
		if input.Mode == "mcp" {
			financeContext = append(financeContext, "mcp")
		}
	}
	last := input.Messages[len(input.Messages)-1].Content
	if cash, ok := declaredCash(last); ok && input.Mode == "chat" && r.URL.Path == "/api/v1/ai/chat" {
		if !loadBook() {
			return
		}
		if input.Revision == nil || revision != *input.Revision {
			fail(w, 409, "Sổ đã thay đổi.")
			return
		}
		now := time.Now().In(time.FixedZone("ICT", 7*3600))
		date := now.Format("2006-01-02")
		opening := cash - finance.CashMovement(d, date, date).Net
		if opening < 0 {
			response(w, 200, map[string]any{"proposal": aiProposal{Message: "Chưa lưu số dư. Tiền vào ròng hôm nay cao hơn số dư bạn vừa báo. Bạn kiểm tra lại các khoản thu chi hôm nay nhé."}})
			return
		}
		key, err := id()
		if err != nil {
			fail(w, 503, "Không thể tạo yêu cầu lưu.")
			return
		}
		_, err = a.writeMCP(r.Context(), s.user.ID, "set_cash_opening", map[string]any{"amount": opening, "date": date, "requestKey": key}, &revision)
		if err != nil {
			fail(w, 409, "Không xác nhận được số dư.")
			return
		}
		reply := aiProposal{Message: "Đã cập nhật số dư hiện tại: **" + vnd(cash) + "**."}
		if n := len(input.Messages); n >= 3 && monthlyQuestion.MatchString(normalizedQuestion(input.Messages[n-3].Content)) {
			reply.Message += "\n\n" + monthlyReply(d, now, &cash)
		}
		result := map[string]any{"proposal": reply, "balanceSaved": true}
		if input.Conversation != nil {
			thread, err := a.saveChat(r.Context(), s.user.ID, *input.Conversation, last, reply)
			if err != nil {
				result["historySaved"] = false
			} else {
				result["conversationId"] = thread
			}
		}
		response(w, 200, result)
		return
	}
	allowed, err := reserveAIRequest(r.Context(), a.db, s.user.ID)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "Không thể kiểm tra giới hạn AI.")
		return
	}
	if !allowed {
		fail(w, http.StatusTooManyRequests, "Đã hết lượt sử dụng AI. Hãy thử lại sau.")
		return
	}
	var emit func(string) error
	var event func(string, string) error
	started := false
	enc := json.NewEncoder(w)
	if input.Mode == "chat" && r.Header.Get("Accept") == "application/x-ndjson" && strings.HasSuffix(a.aiEndpoint, "/chat/completions") {
		event = func(key, value string) error {
			if !started {
				started = true
				w.Header().Set("Content-Type", "application/x-ndjson")
				w.Header().Set("Cache-Control", "no-store, no-transform")
				w.Header().Set("X-Accel-Buffering", "no")
			}
			if err := enc.Encode(map[string]string{key: value}); err != nil {
				return err
			}
			return http.NewResponseController(w).Flush()
		}
		emit = func(delta string) error { return event("delta", delta) }
	}
	var proposal aiProposal
	question := normalizedQuestion(input.Messages[len(input.Messages)-1].Content)
	monthly := monthlyQuestion.MatchString(question)
	direct := input.Mode == "chat" && (monthly || upcomingQuestion.MatchString(question))
	if direct {
		proposal.call = &aiCall{Name: "list_upcoming_payments", Arguments: "{}"}
	} else {
		proposal, err = aiConversation(r.Context(), a.aiClient, a.aiEndpoint, a.aiKey, a.aiModel, input.Messages, emit, financeContext...)
	}
	if err == nil && proposal.call != nil {
		if input.Mode == "chat" {
			if !loadBook() {
				return
			}
			if proposal.call.Name == "get_financial_summary" {
				financeContext[0] = aiFinanceSummary(d, time.Now())
			}
		}
		tool := proposal.call.Name
		if event != nil && input.ToolEvents {
			if event("tool", tool) != nil {
				return
			}
		}
		if direct && monthly {
			proposal = aiProposal{Message: monthlyReply(d, time.Now().In(time.FixedZone("ICT", 7*3600)), nil)}
		} else if direct {
			data := mcpFinanceOutputAt(d, tool, time.Now().In(time.FixedZone("ICT", 7*3600))).(map[string]any)
			missing, _ := data["missingCardStatements"].([]string)
			proposal = aiProposal{Message: upcomingReply(data["deadlines"].([]mcpDeadline), len(missing))}
		} else {
			proposal, err = a.runAITool(r, s, d, input.Messages, financeContext[0], *proposal.call, emit)
		}
	}
	result := map[string]any{"proposal": proposal}
	if err == nil && input.Conversation != nil {
		thread, saveErr := a.saveChat(r.Context(), s.user.ID, *input.Conversation, input.Messages[len(input.Messages)-1].Content, proposal)
		if saveErr != nil {
			result["historySaved"] = false
		} else {
			result["conversationId"] = thread
		}
	}
	if started {
		if err != nil {
			enc.Encode(map[string]string{"error": "incomplete"})
		} else {
			enc.Encode(result)
		}
		return
	}
	if err != nil {
		fail(w, http.StatusBadGateway, "Không thể nhận đề xuất AI. Hãy thử lại sau.")
		return
	}
	response(w, http.StatusOK, result)
}

func requestAIProposal(ctx context.Context, client *http.Client, endpoint, key, model, message string) (aiProposal, error) {
	return requestAIConversation(ctx, client, endpoint, key, model, []aiMessage{{Role: "user", Content: message}})
}

func validAIConversation(messages []aiMessage) bool {
	if len(messages) == 0 || len(messages) > 11 || len(messages)%2 == 0 {
		return false
	}
	total := 0
	for i, message := range messages {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		length := utf8.RuneCountInString(message.Content)
		total += length
		if message.Role != role || strings.TrimSpace(message.Content) == "" || length > 2000 || total > 6000 {
			return false
		}
	}
	return true
}

func requestAIConversation(ctx context.Context, client *http.Client, endpoint, key, model string, messages []aiMessage, financeContext ...string) (aiProposal, error) {
	return aiConversation(ctx, client, endpoint, key, model, messages, nil, financeContext...)
}

func aiConversation(ctx context.Context, client *http.Client, endpoint, key, model string, messages []aiMessage, emit func(string) error, financeContext ...string) (aiProposal, error) {
	var result aiProposal
	invalid := errors.New("AI proposal unavailable")
	if key == "" || model == "" || !validAIConversation(messages) {
		return result, invalid
	}
	properties := map[string]any{}
	for _, field := range []string{"message", "title", "dueAt", "timeZone"} {
		properties[field] = map[string]any{"type": "string"}
	}
	input := append([]aiMessage{{Role: "system", Content: "Giúp tạo lời nhắc một lần. Hỏi lại khi thiếu nội dung, ngày hoặc giờ; không đoán thông tin mơ hồ. Trả message tiếng Việt, title, dueAt RFC3339 có offset, timeZone IANA. Nếu thiếu thông tin, để trống cả title, dueAt, timeZone. Không khẳng định đã lưu. Thời điểm hiện tại UTC: " + time.Now().UTC().Format(time.RFC3339)}}, messages...)
	if len(financeContext) == 1 && financeContext[0] != "" {
		input[0].Content = "Bạn là Quản gia tài chính cá nhân. Xưng mình, gọi bạn. Trả lời trực tiếp câu hỏi gần nhất bằng tiếng Việt tự nhiên, viết tiền như 40.000 ₫. Phân biệt thực tế và dự kiến. Dựa trên tổng hợp đã ghi nhận (VND), phân biệt thu chi với chuyển tiền, không suy đoán số dư hoặc dữ liệu chưa có. Không tuyên bố đã lưu, chuyển tiền, sửa hay xóa dữ liệu. Nếu user muốn ghi giao dịch, hỏi rõ hoặc hướng dẫn nhập qua biểu mẫu; không giả vờ có công cụ ghi sổ. Chỉ điền title, dueAt, timeZone khi user yêu cầu nhắc việc một lần và đủ nội dung ngày giờ; nếu không để cả ba trường trống. Thời điểm UTC: " + time.Now().UTC().Format(time.RFC3339) + "\nDữ liệu tổng hợp tài khoản: " + financeContext[0]
	}
	chatMode := strings.HasSuffix(endpoint, "/chat/completions")
	payload := map[string]any{
		"model": model, "store": false, "max_output_tokens": 500,
		"input": input,
		"text": map[string]any{"format": map[string]any{"type": "json_schema", "name": "reminder_proposal", "strict": true, "schema": map[string]any{
			"type": "object", "properties": properties, "required": []string{"message", "title", "dueAt", "timeZone"}, "additionalProperties": false,
		}}},
	}
	if chatMode {
		if emit == nil {
			input[0].Content += " Chỉ trả một JSON object, không Markdown, gồm đúng bốn trường string: message, title, dueAt, timeZone."
		}
		payload = map[string]any{
			"model": model, "messages": input, "stream": false,
			"max_tokens": 1500, "response_format": map[string]any{"type": "json_object"},
		}
	}
	useTools := len(financeContext) == 2 && financeContext[1] == "mcp"
	if useTools {
		input[0].Content = "Bạn là Quản gia, trợ lý AI đa năng có thể giúp quản lý tài chính. Trò chuyện tự nhiên bằng tiếng Việt, xưng mình, gọi bạn. Trả lời đúng điều người dùng vừa hỏi, hiểu câu nối tiếp, không lặp lại câu trước. Với lời chào, đáp ngắn gọn và thân thiện, không mời ghi chi tiêu. Với phép tính, trả ngay kết quả. Không tự chuyển chủ đề sang tài chính. Không gọi công cụ cho trò chuyện thường, kiến thức hoặc tính toán. Khi hỏi tiền, nói kết quả trước, định dạng như 40.000 ₫. Phân biệt đã ghi và dự kiến. Không nhắc tên công cụ. Giờ Việt Nam. Chỉ dùng công cụ đọc khi người dùng hỏi về sổ cá nhân của họ. Dùng get_financial_summary cho số dư, thu chi, công nợ; dùng công cụ tương ứng cho kỳ hạn, ngân sách, hành vi chi tiêu. Không đoán dữ liệu thiếu. Chỉ đề xuất một thao tác ghi khi người dùng muốn ghi rõ ràng, đủ dữ liệu. Câu hỏi giả định không phải lệnh ghi. Nếu thiếu, hỏi đúng một câu ngắn về phần còn thiếu. Không lặp lại thao tác đã ghi hay đã hủy. Gọi hàm ghi chỉ tạo đề xuất, không bao giờ tuyên bố đã lưu hoặc chuyển tiền. Không ghi tiền vay thành thu chi. Giờ UTC: " + time.Now().UTC().Format(time.RFC3339)
		if financeContext[0] != "" {
			input[0].Content += "\nTổng hợp đến hôm nay: " + financeContext[0]
		}
		if len(messages) > 1 {
			input[0].Content += "\nĐây là cuộc trò chuyện đang tiếp diễn. Không chào lại. Nếu bạn vừa chào và người dùng chào thêm lần nữa, hãy đáp như đang lắng nghe và đặt một câu hỏi mở ngắn, thân mật để họ kể tiếp. Không gợi ý chủ đề tài chính."
		}
		if emit == nil {
			input[0].Content += " Nếu không gọi hàm, trả JSON gồm bốn chuỗi message, title, dueAt, timeZone; ba trường cuối rỗng trừ khi yêu cầu lời nhắc một lần đủ ngày giờ (RFC3339 +07:00, Asia/Ho_Chi_Minh). "
		}
		payload["tools"] = aiTools(chatMode)
		payload["parallel_tool_calls"] = false
	}
	if emit != nil {
		payload["stream"] = true
		delete(payload, "response_format")
		if useTools {
			input[0].Content += " Dùng propose_reminder khi người dùng yêu cầu lời nhắc một lần đủ ngày giờ (RFC3339 +07:00, Asia/Ho_Chi_Minh)."
			payload["tools"] = append(payload["tools"].([]any), map[string]any{"type": "function", "function": map[string]any{
				"name": "propose_reminder", "description": "Đề xuất lời nhắc để người dùng xác nhận, message là lời mời xác nhận.",
				"parameters": map[string]any{"type": "object", "properties": properties, "required": []string{"message", "title", "dueAt", "timeZone"}, "additionalProperties": false},
			}})
		}
		input[0].Content += " Trả lời trực tiếp, không bọc JSON. Dùng Markdown khi hữu ích: in đậm ý chính, danh sách, bảng, khối mã. Câu ngắn dùng văn bản thường."
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return result, invalid
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return result, invalid
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return result, invalid
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result, invalid
	}
	if emit != nil {
		reply, err := readAIStream(res.Body, emit, useTools)
		if err != nil || reply.call == nil || reply.call.Name != "propose_reminder" {
			return reply, err
		}
		return decodeAIProposal(reply.call.Arguments)
	}
	var output string
	data, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(data) > 65536 {
		return result, invalid
	}
	if chatMode {
		var envelope struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Message      struct {
					ToolCalls []struct {
						Type     string `json:"type"`
						Function aiCall `json:"function"`
					} `json:"tool_calls"`
					Content string `json:"content"`
					Refusal string `json:"refusal"`
				} `json:"message"`
			} `json:"choices"`
		}
		if json.Unmarshal(data, &envelope) != nil || len(envelope.Choices) != 1 {
			return result, invalid
		}
		choice := envelope.Choices[0]
		if calls := choice.Message.ToolCalls; len(calls) > 0 {
			if !useTools || len(calls) != 1 || calls[0].Type != "function" || choice.FinishReason != "tool_calls" || choice.Message.Refusal != "" {
				return result, invalid
			}
			return aiProposal{call: &calls[0].Function}, nil
		}
		if choice.FinishReason != "stop" || choice.Message.Refusal != "" {
			return result, invalid
		}
		output = choice.Message.Content
	} else {
		var envelope struct {
			Status string `json:"status"`
			Output []struct {
				aiCall
				Type    string `json:"type"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if json.Unmarshal(data, &envelope) != nil || envelope.Status != "completed" {
			return result, invalid
		}
		for _, item := range envelope.Output {
			if item.Type == "function_call" {
				if !useTools || result.call != nil {
					return aiProposal{}, invalid
				}
				result.call = &item.aiCall
				continue
			}
			if item.Type != "message" {
				continue
			}
			for _, content := range item.Content {
				if content.Type == "refusal" {
					return result, invalid
				}
				if content.Type == "output_text" {
					if output != "" {
						return result, invalid
					}
					output = content.Text
				}
			}
		}
	}
	if result.call != nil {
		return result, nil
	}
	return decodeAIProposal(output)
}

func decodeAIProposal(output string) (aiProposal, error) {
	var result aiProposal
	invalid := errors.New("invalid AI proposal")
	var fields map[string]json.RawMessage
	if output == "" || json.Unmarshal([]byte(output), &fields) != nil || len(fields) != 4 {
		return aiProposal{}, invalid
	}
	for _, name := range []string{"message", "title", "dueAt", "timeZone"} {
		var value string
		if len(fields[name]) == 0 || string(fields[name]) == "null" || json.Unmarshal(fields[name], &value) != nil {
			return aiProposal{}, invalid
		}
	}
	if json.Unmarshal([]byte(output), &result) != nil || strings.TrimSpace(result.Message) == "" || utf8.RuneCountInString(result.Message) > 1000 {
		return aiProposal{}, invalid
	}
	if result.Title == "" && result.DueAt == "" && result.TimeZone == "" {
		return result, nil
	}
	when, ok := validateReminder(&result.Title, result.DueAt, result.TimeZone)
	if !ok || !when.After(time.Now()) {
		return aiProposal{}, invalid
	}
	return result, nil
}

// aiFinanceSummary sends numeric aggregates only, never raw records, identifiers or private notes.
func aiFinanceSummary(d finance.Data, now time.Time) string {
	local := now.In(time.FixedZone("ICT", 7*3600))
	day, month := local.Format("2006-01-02"), local.Format("2006-01")
	var dailyIncome, dailyExpense, monthlyIncome, monthlyExpense, debt, receivable, debtPaid float64
	for _, t := range d.Transactions {
		if t.Date > day || !strings.HasPrefix(t.Date, month) {
			continue
		}
		if t.Type == "income" {
			monthlyIncome += t.Amount
			if t.Date == day {
				dailyIncome += t.Amount
			}
		}
		if t.Type == "expense" {
			monthlyExpense += t.Amount
			if t.Date == day {
				dailyExpense += t.Amount
			}
		}
	}
	for _, x := range d.Debts {
		debt += x.Balance
	}
	for _, x := range d.Receivables {
		balance := x.Amount
		for _, p := range x.Receipts {
			balance -= p.Amount
		}
		if balance > 0 {
			receivable += balance
		}
	}
	for _, p := range d.Payments {
		if p.Date <= day && strings.HasPrefix(p.Date, month) {
			debtPaid += p.Principal + p.Interest + p.Fee
		}
	}
	raw, _ := json.Marshal(map[string]any{
		"dateVietnam": day, "currency": "VND", "recordedIncomeToday": dailyIncome, "recordedExpenseToday": dailyExpense,
		"recordedIncomeMonth": monthlyIncome, "recordedExpenseMonth": monthlyExpense,
		"recordedDebtBalance": debt, "recordedReceivableBalance": receivable, "recordedDebtPaymentsMonth": debtPaid,
		"monthlyIncomeAssumption": d.Preferences.MonthlyIncome, "essentialBudgetAssumption": d.Preferences.Essentials,
		"reserveAssumption": d.Preferences.Reserve,
	})
	return string(raw)
}
