package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"financialsteward/backend/internal/finance"
)

type aiCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type aiAction struct {
	Name      string         `json:"name"`
	Args      map[string]any `json:"arguments"`
	Expires   int64          `json:"expires"`
	Signature string         `json:"signature"`
}

func aiWritable(name string) bool {
	switch name {
	case "record_transaction", "record_loan_given", "set_budget", "create_cash_plan":
		return true
	}
	return false
}

func aiTools(chat bool) []any {
	var tools []any
	for _, raw := range append(mcpReadTools(), mcpExtraTools()...) {
		tool := raw.(map[string]any)
		name := tool["name"].(string)
		schema := tool["inputSchema"].(map[string]any)
		if tool["annotations"] != nil {
			if !aiWritable(name) {
				continue
			}
			props := schema["properties"].(map[string]any)
			for _, key := range []string{"requestKey", "trigger", "need", "note"} {
				delete(props, key)
			}
			required := schema["required"].([]string)
			schema["required"] = required[:len(required)-1]
		}
		f := map[string]any{"name": name, "description": tool["description"], "parameters": schema, "strict": false}
		if chat {
			tools = append(tools, map[string]any{"type": "function", "function": f})
		} else {
			f["type"] = "function"
			tools = append(tools, f)
		}
	}
	return tools
}

func (a *server) signAction(s session, action aiAction) string {
	action.Signature = ""
	mac := hmac.New(sha256.New, []byte(a.aiKey))
	json.NewEncoder(mac).Encode([]any{"finance-action-v1", s.user.ID, s.hash, action})
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *server) confirmAIAction(w http.ResponseWriter, r *http.Request, s session) {
	var in struct {
		Confirmed bool     `json:"confirmed"`
		Action    aiAction `json:"action"`
	}
	if !decode(w, r, &in) {
		return
	}
	act := in.Action
	if !in.Confirmed || a.aiKey == "" || !aiWritable(act.Name) || act.Expires <= time.Now().Unix() || !hmac.Equal([]byte(act.Signature), []byte(a.signAction(s, act))) {
		fail(w, 400, "Đề xuất không hợp lệ hoặc đã hết hạn.")
		return
	}
	result, err := a.mcpExtra(r.Context(), s.user.ID, act.Name, act.Args)
	if err != nil {
		fail(w, 409, "Không thể xác nhận ghi sổ. Hãy kiểm tra lại dữ liệu.")
		return
	}
	response(w, 200, result)
}

// Totals cover only the tool's 30-day window, split by calendar month.
func upcomingOutflows(rows []mcpDeadline) map[string]float64 {
	totals := map[string]float64{}
	for _, row := range rows {
		switch row.Kind {
		case "scheduled_payable", "phuong_contribution", "card_rollover_fee", "card_minimum", "contractual_installment", "recurring_estimate":
			totals[row.Date[:7]] += row.Amount
		}
	}
	return totals
}

func (a *server) runAITool(r *http.Request, s session, d finance.Data, messages []aiMessage, summary string, call aiCall, emit func(string) error) (aiProposal, error) {
	var args map[string]any
	invalid := errors.New("invalid AI tool call")
	if json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil {
		return aiProposal{}, invalid
	}
	now := time.Now().In(time.FixedZone("ICT", 7*3600))
	if aiWritable(call.Name) {
		for _, key := range []string{"requestKey", "trigger", "need", "note"} {
			if _, ok := args[key]; ok {
				return aiProposal{}, invalid
			}
		}
		key, err := id()
		if err != nil {
			return aiProposal{}, err
		}
		args["requestKey"] = key
		today := now.Format("2006-01-02")
		if (call.Name == "record_transaction" || call.Name == "record_loan_given") && args["date"] == nil {
			args["date"] = today
		}
		if _, err := applyMCPWrite(&d, call.Name, args, key, today); err != nil {
			return aiProposal{}, err
		}
		action := aiAction{Name: call.Name, Args: args, Expires: now.Add(5 * time.Minute).Unix()}
		action.Signature = a.signAction(s, action)
		return aiProposal{Message: "Kiểm tra đề xuất trước khi ghi sổ.", Action: &action}, nil
	}
	for _, raw := range mcpReadTools() {
		if raw.(map[string]any)["name"] != call.Name || len(args) != 0 {
			continue
		}
		result := mcpFinanceOutputAt(d, call.Name, now).(map[string]any)
		delete(result, "cashOpening")
		delete(result, "categorySuggestions")
		if missing, ok := result["missingCardStatements"].([]string); ok {
			delete(result, "missingCardStatements")
			result["missingStatementCount"] = len(missing)
		}
		if rows, ok := result["deadlines"].([]mcpDeadline); ok {
			result["outflowsByMonth"] = upcomingOutflows(rows)
			if emit != nil {
				summary += "\nKhi có nhiều khoản, dùng Markdown: chia theo tháng, mở mỗi nhóm bằng tổng in đậm, rồi mỗi khoản một dòng danh sách dạng “- DD/MM · **số tiền ₫** — loại khoản”. Thay ngày, tiền, loại theo dữ liệu thật. scheduled_payable là Đã lên lịch, recurring_estimate là Ước tính định kỳ. Không gộp thành đoạn văn. Nếu hỏi chi sắp tới, dùng outflowsByMonth cho tổng chi từng tháng trong cửa sổ 30 ngày, không cộng khoản thu, mốc đáo hạn hoặc đối soát. Nếu người dùng giới hạn thời gian hẹp hơn thì chỉ tính các khoản phù hợp. Nếu truncated, nói rõ danh sách chưa đầy đủ."
			}
			if len(rows) > 60 {
				rows = rows[:60]
				result["truncated"] = true
			}
			for i := range rows {
				rows[i].Name = ""
			}
			result["deadlines"] = rows
		}
		data, err := json.Marshal(result)
		if err != nil {
			return aiProposal{}, err
		}
		reply, err := aiConversation(r.Context(), a.aiClient, a.aiEndpoint, a.aiKey, a.aiModel, messages, emit, summary+"\nKết quả "+call.Name+" (đã ẩn tên; tổng cả tháng có thể bao gồm ngày tương lai): "+string(data))
		if reply.Title != "" || reply.call != nil {
			return aiProposal{}, invalid
		}
		return reply, err
	}
	return aiProposal{}, invalid
}
