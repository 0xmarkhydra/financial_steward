package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"financialsteward/backend/internal/finance"
)

const chatMidnight = `(date_trunc('day', now() AT TIME ZONE 'Asia/Ho_Chi_Minh') AT TIME ZONE 'Asia/Ho_Chi_Minh')`

const secretChatPattern = `(mật khẩu|mat khau|password|(^|[^a-z])otp([^a-z]|$)|mã pin|ma pin|api[ _.-]?key|số thẻ|so the|mã xác thực|ma xac thuc|cvv|cvc|` + secretValue + `)`

// Explicit values only: users can still ask about a forgotten password or OTP.
const secretValue = `(^|[^a-z])(otp|mã xác thực|ma xac thuc|mã xác minh|ma xac minh|mã đăng nhập|ma dang nhap|mã đặt lại mật khẩu|mã khôi phục|mã bảo mật|mã pin|ma pin|cvv|cvc)[[:space:]]*((của tôi|cua toi|của bạn|cua ban)[[:space:]]*)?(là|la)?[[:space:]]*[:=]?[[:space:]]*[0-9]([ -]?[0-9]){2,}` +
	`|cu-[0-9a-f]{32}|^[[:space:]]*[0-9a-f]{32}[[:space:]]*$` +
	`|(mật khẩu|mat khau|password|api[ _.-]?key)[[:space:]]*((của tôi|cua toi)[[:space:]]*)?(là[[:space:]]+|la[[:space:]]+|[:=][[:space:]]*)[^[:space:]]{4,}` +
	`|(^|[^0-9])[0-9]{4}([ -][0-9]{4}){3}([^0-9]|$)|(số thẻ|so the|card number)[[:space:]:=]*[0-9]{13,19}`

var secretChat = regexp.MustCompile("(?i)" + secretChatPattern)
var disclosedSecret = regexp.MustCompile("(?i)" + secretValue)

const unconfirmedChat = "Đề xuất chưa được xác nhận lưu."

type budgetSnapshot struct {
	Household map[string]any     `json:"household,omitempty"`
	ExtraDebt map[string]float64 `json:"extraDebt,omitempty"`
	Savings   map[string]any     `json:"savings,omitempty"`
	Scenario  map[string]any     `json:"scenario,omitempty"`
	Bills     []float64          `json:"bills,omitempty"`
	Revision  int64              `json:"revision"`
	Date      string             `json:"date"`
	Arrears   []string           `json:"arrears,omitempty"`
}

type chatReceipt struct {
	scan        string
	Snapshot    *budgetSnapshot    `json:"budgetSnapshot,omitempty"`
	Trial       map[string]float64 `json:"budgetTrial,omitempty"`
	Report      *financeCard       `json:"report,omitempty"`
	Card        *financeCard       `json:"card"`
	DeletionKey string             `json:"deletionKey"`
}

// One owner-scoped snapshot for local rules and the model, including file turns.
func (a *server) chatTurns(ctx context.Context, owner, thread string, client []aiMessage, _ bool, latest *chatReceipt) ([]aiMessage, bool, error) {
	var today bool
	var raw []byte
	err := a.db.QueryRowContext(ctx, `SELECT updated_at >= `+chatMidnight+`,
 CASE WHEN updated_at >= `+chatMidnight+` THEN messages ELSE '[]'::jsonb END
 FROM ai_chats WHERE user_id=$1 AND id=$2`, owner, thread).Scan(&today, &raw)
	if err != nil {
		return nil, false, err
	}
	last := client[len(client)-1:]
	if !today {
		return last, false, nil
	}
	var saved []struct {
		aiMessage
		chatReceipt
		PendingKey string `json:"pendingKey"`
		Note       bool   `json:"note"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, false, err
	}
	// Keep local notes out of executable turns. Only the latest scan in
	// this thread is reference data for the model.
	var scan string
	kept := saved[:0]
	for _, m := range saved {
		if !m.Note {
			kept = append(kept, m)
		} else if m.Role == "assistant" && (strings.HasPrefix(m.Content, "Cú vừa đọc ") || strings.HasPrefix(m.Content, "Đã quét ") || strings.HasPrefix(m.Content, "Cú chưa quét ")) && !secretChat.MatchString(m.Content) {
			scan = m.Content
		}
	}
	saved = kept
	turns := make([]aiMessage, 0, len(saved)+1)
	for i, m := range saved {
		if secretChat.MatchString(m.Content) || i%2 == 1 && secretChat.MatchString(saved[i-1].Content) {
			m.Content = "[ẩn thông tin bảo mật]"
		} else if m.PendingKey != "" {
			m.Content = unconfirmedChat
		}
		if latest != nil && i == len(saved)-1 && m.Role == "assistant" && m.PendingKey == "" {
			*latest = m.chatReceipt
			// Allow one conversational follow-up without copying a trial into every reply.
			// Never cross a different report, pending action or financial record.
			end := strings.TrimRight(m.Content, " \n\t\r*_")
			if i >= 2 && m.Snapshot == nil && m.Trial == nil && m.Report == nil && m.Card == nil && m.DeletionKey == "" &&
				(strings.HasSuffix(end, "?") || strings.HasSuffix(end, "？")) {
				prev := saved[i-2]
				if prev.Role == "assistant" && prev.PendingKey == "" && prev.Snapshot != nil && prev.Snapshot.Household != nil {
					latest.Snapshot = prev.Snapshot
				}
			}
		}
		turns = append(turns, m.aiMessage)
	}
	if latest != nil {
		latest.scan = scan
	}
	return append(turns, last...), true, nil
}

// Search only this account's saved turns. Deleting a chat also removes its memory.
// ponytail: Continued chats keep at most 20 recent pairs, 1000 characters each;
// replace this bounded extract with durable summaries when longer recall is needed.
func (a *server) chatMemory(ctx context.Context, owner, thread, reference string, messages []aiMessage) (string, []aiMessage, error) {
	question := messages[len(messages)-1]
	rows, err := a.db.QueryContext(ctx, `
    WITH source AS (
      SELECT COALESCE(NULLIF($6::text,''), (SELECT messages->0->>'continuedFrom'
        FROM ai_chats WHERE user_id=$1 AND id=NULLIF($2::text,'')::uuid))::uuid AS parent
    ), older AS (
      SELECT id,updated_at,messages,id IS NOT DISTINCT FROM parent AS selected
      FROM ai_chats CROSS JOIN source
      WHERE user_id=$1 AND (id::text<>$2 OR id::text=$6) ORDER BY selected DESC,updated_at DESC,id LIMIT 10
    ), turns AS (
      SELECT id,updated_at,selected,n,jsonb_array_length(messages) AS size,m->>'content' AS q,CASE WHEN messages->(n::int) ? 'pendingKey' THEN $5::text ELSE messages->(n::int)->>'content' END AS a
      FROM older CROSS JOIN LATERAL jsonb_array_elements(messages) WITH ORDINALITY AS t(m,n)
      WHERE m->>'role'='user' AND NOT m ? 'note'
    ), ranked AS (
      SELECT *,row_number() OVER (PARTITION BY id ORDER BY
        (selected AND n > size-4) DESC,
        (q ~* '(ghi nhớ|nhớ giúp|tên tôi|mục tiêu|ưu tiên|thói quen|hàng tháng|hằng tháng|mỗi tháng|đính chính)') DESC,
        (to_tsvector('simple',q) @@ plainto_tsquery('simple',$3)) DESC,n DESC) AS priority
      FROM turns WHERE q !~* $4
    ), briefs AS (
      SELECT updated_at,id,jsonb_build_object('continued',selected,'date',to_char(updated_at AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD'),
        'highlights',jsonb_agg(jsonb_build_object('user',left(q,CASE WHEN selected THEN 1000 ELSE 220 END),'assistant',
          CASE WHEN a !~* $4 THEN left(a,CASE WHEN selected THEN 1000 ELSE 160 END) ELSE '' END) ORDER BY n)) AS entry
      FROM ranked WHERE (selected AND n > size-40) OR (NOT selected AND priority<=4) GROUP BY updated_at,id,selected
    )
    SELECT entry FROM briefs ORDER BY updated_at,id`, owner, thread, question.Content, secretChatPattern, unconfirmedChat, reference)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	var memory strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return "", nil, err
		}
		memory.WriteString(line)
		memory.WriteByte('\n')
	}
	// Keep whole turns. Long answers stay in the prefix instead of being truncated.
	start := len(messages) - 1
	for start >= 2 {
		text := messages[start-2].Content
		if strings.HasPrefix(text, "[Tài liệu] ") || strings.HasPrefix(text, "[Ảnh] ") || !validAIConversation(messages[start-2:]) {
			break
		}
		start -= 2
	}
	if start > 0 {
		line, err := json.Marshal(map[string]any{"current": messages[:start]})
		if err != nil {
			return "", nil, err
		}
		memory.Write(line)
		memory.WriteByte('\n')
	}
	return memory.String(), messages[start:], rows.Err()
}

// Keep the device event distinct from typed input, preserving chat turn pairs.
func savePhotoChat(ctx context.Context, tx *sql.Tx, owner string, rows []finance.Transaction, revision int64, alerts []cardRow) (string, json.RawMessage, error) {
	turns := make([]map[string]any, 0, len(rows)*2)
	for _, row := range rows {
		// The device keeps the photo itself under this ID.
		key, err := id()
		if err != nil {
			return "", nil, err
		}
		turns = append(turns, map[string]any{"role": "user", "deviceEvent": true, "messageId": key, "content": "Ảnh thanh toán · Tự nhận diện trên thiết bị"},
			map[string]any{"role": "assistant", "content": "Đã ghi chi " + vnd(row.Amount) + " · " + row.Category + " · " + row.Date,
				"transactionIds": []string{row.ID}, "card": transactionReceipt(row, "record_transaction", revision)})
	}
	// Alerts describe the whole import, not each individual charge.
	if len(alerts) > 0 && len(turns) > 0 {
		last := turns[len(turns)-1]
		last["spendingAlerts"] = alerts
		if len(rows) > 1 {
			last["importSummary"] = fmt.Sprintf("Tổng kết sau khi ghi %d khoản từ ảnh", len(rows))
		}
	}
	return appendTodayChat(ctx, tx, owner, turns)
}

// Append only the new turn. Never persist client-supplied history or executable actions.
type activeTurn struct {
	thread, token string
}

// Don't hold a pool connection while waiting for the model. A crashed worker
// loses its claim after the request deadline, and cannot release its successor.
func (a *server) claimTurn(ctx context.Context, owner, thread string) (context.Context, func(), error) {
	token, err := id()
	if err != nil {
		return ctx, nil, err
	}
	limit := 45 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		limit = max(limit, time.Until(deadline))
	}
	wait, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	for {
		res, err := a.db.ExecContext(wait, `UPDATE ai_chats SET turn_id=$3,turn_until=clock_timestamp()+$4*interval '1 second'
			WHERE user_id=$1 AND id=$2 AND (turn_id IS NULL OR turn_until<=clock_timestamp())`, owner, thread, token, int(limit.Seconds())+10)
		if err != nil {
			return ctx, nil, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			limited, cancel := context.WithTimeout(ctx, limit)
			return context.WithValue(limited, activeTurn{}, activeTurn{thread, token}), func() {
				cancel()
				cleanup, done := context.WithTimeout(context.Background(), 2*time.Second)
				defer done()
				_, _ = a.db.ExecContext(cleanup, "UPDATE ai_chats SET turn_id=NULL,turn_until=NULL WHERE user_id=$1 AND id=$2 AND turn_id=$3", owner, thread, token)
			}, nil
		}
		var exists bool
		if err := a.db.QueryRowContext(wait, "SELECT EXISTS(SELECT 1 FROM ai_chats WHERE user_id=$1 AND id=$2)", owner, thread).Scan(&exists); err != nil {
			return ctx, nil, err
		}
		if !exists {
			return ctx, nil, sql.ErrNoRows
		}
		select {
		case <-wait.Done():
			return ctx, nil, wait.Err()
		case <-tick.C:
		}
	}
}

func (a *server) saveChat(ctx context.Context, owner, thread, reference, question string, proposal aiProposal, sentAt time.Time) (string, error) {
	thread, _, err := a.saveChatWithID(ctx, owner, thread, reference, question, proposal, sentAt)
	return thread, err
}

func (a *server) saveChatWithID(ctx context.Context, owner, thread, reference, question string, proposal aiProposal, sentAt time.Time) (string, string, error) {
	answer := proposal.Message
	if proposal.Title != "" {
		answer += "\n\nĐề xuất lời nhắc: " + proposal.Title + " · " + proposal.DueAt
	}
	reply := map[string]any{"role": "assistant", "content": answer}
	if proposal.Title == "" && len(proposal.Suggestions) > 0 {
		reply["suggestions"] = proposal.Suggestions
		if len(proposal.SuggestionTones) > 0 {
			reply["suggestionTones"] = proposal.SuggestionTones
		}
	}
	if proposal.trial != nil || proposal.snapshot.Scenario != nil || proposal.snapshot.Savings != nil || proposal.snapshot.ExtraDebt != nil || proposal.snapshot.Household != nil {
		reply["budgetSnapshot"] = proposal.snapshot
	}
	if proposal.trial != nil {
		reply["budgetTrial"] = proposal.trial
	}
	if proposal.report != nil {
		reply["report"] = proposal.report
	}
	if proposal.Action != nil {
		if key, ok := proposal.Action.Args["requestKey"].(string); ok && key != "" {
			reply["pendingKey"] = key
		}
	}
	messageID, err := id()
	if err != nil {
		return "", "", err
	}
	request := map[string]any{"role": "user", "content": question, "messageId": messageID}
	if thread == "" && reference != "" {
		request["continuedFrom"] = reference
	}
	turn, err := json.Marshal([]map[string]any{request, reply})
	if err != nil {
		return "", "", err
	}
	if thread == "" {
		thread, err = id()
		if err != nil {
			return "", "", err
		}
		_, err = a.db.ExecContext(ctx, "INSERT INTO ai_chats(id,user_id,messages,updated_at) VALUES($1,$2,$3,$4)", thread, owner, turn, sentAt)
	} else {
		claim, _ := ctx.Value(activeTurn{}).(activeTurn)
		err = a.db.QueryRowContext(ctx, `UPDATE ai_chats SET messages=messages || $3::jsonb, updated_at=greatest(updated_at,$4)
			WHERE id=$1 AND user_id=$2 AND (($5='' AND turn_id IS NULL) OR (turn_id::text=$5 AND turn_until>clock_timestamp())) RETURNING id`, thread, owner, turn, sentAt, claim.token).Scan(&thread)
	}
	if err != nil {
		return "", "", err
	}
	return thread, messageID, nil
}

const noteTitle = "Cú nhắn trong ứng dụng"

// noteChat stores lines the app wrote itself, as plain text in turn pairs.
// The client can never attach cards, actions or model history here.
func (a *server) noteChat(w http.ResponseWriter, r *http.Request, s session) {
	var in struct {
		Owner        string      `json:"owner"`
		Conversation string      `json:"conversationId"`
		Key          string      `json:"key"`
		Lines        []aiMessage `json:"lines"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Owner != s.user.ID {
		fail(w, 409, "Tài khoản đã thay đổi.")
		return
	}
	if !validReminderUUID(in.Key) || in.Conversation != "" && !validReminderUUID(in.Conversation) || len(in.Lines) == 0 || len(in.Lines) > 20 {
		fail(w, 400, "Nội dung trò chuyện không hợp lệ.")
		return
	}
	add := func(turns []map[string]any, role, content string) []map[string]any {
		return append(turns, map[string]any{"role": role, "content": content, "note": true})
	}
	var turns []map[string]any
	for _, line := range in.Lines {
		if line.Role != "user" && line.Role != "assistant" || strings.TrimSpace(line.Content) == "" || utf8.RuneCountInString(line.Content) > 5000 {
			fail(w, 400, "Nội dung trò chuyện không hợp lệ.")
			return
		}
		if disclosedSecret.MatchString(line.Content) {
			line.Content = "[ẩn thông tin bảo mật]"
		}
		if currency := currencyOf(r.Context()); currency != nil {
			line.Content = currency.typed(line.Content, false)
		}
		// Older apps rely on user and assistant alternating.
		if waiting := len(turns)%2 == 1; line.Role == "user" && waiting {
			turns = add(turns, "assistant", "…")
		} else if line.Role == "assistant" && !waiting {
			turns = add(turns, "user", noteTitle)
			turns[len(turns)-1]["deviceEvent"] = true
		}
		turns = add(turns, line.Role, line.Content)
	}
	if len(turns)%2 == 1 {
		turns = add(turns, "assistant", "…")
	}
	turns[0]["messageId"] = in.Key
	raw, err := json.Marshal(turns)
	if err != nil {
		fail(w, 503, "Chưa lưu được trò chuyện.")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "Chưa lưu được trò chuyện.")
		return
	}
	defer tx.Rollback()
	// A retry after a lost reply must not repeat the lines.
	var thread string
	_, err = tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", in.Key)
	if err == nil {
		err = tx.QueryRowContext(r.Context(), `SELECT id FROM ai_chats WHERE user_id=$1 AND updated_at > now()-interval '2 days'
			AND messages @> jsonb_build_array(jsonb_build_object('messageId',$2::text)) LIMIT 1`, in.Owner, in.Key).Scan(&thread)
	}
	if err == nil {
		response(w, 200, map[string]string{"conversationId": thread})
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		if in.Conversation != "" {
			err = tx.QueryRowContext(r.Context(), `UPDATE ai_chats SET messages=messages || $3::jsonb,updated_at=greatest(updated_at,now())
				WHERE user_id=$1 AND id=$2 RETURNING id`, in.Owner, in.Conversation, raw).Scan(&thread)
			if errors.Is(err, sql.ErrNoRows) {
				fail(w, 404, "Không tìm thấy cuộc trò chuyện.")
				return
			}
		} else if thread, err = id(); err == nil {
			_, err = tx.ExecContext(r.Context(), "INSERT INTO ai_chats(id,user_id,messages,updated_at) VALUES($1,$2,$3,now())", thread, in.Owner, raw)
		}
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Chưa lưu được trò chuyện.")
		return
	}
	response(w, 200, map[string]string{"conversationId": thread})
}

// Keep the receipt context in the model history, but show only the user's reply.
var photoQuestionPrefix = regexp.MustCompile(`^Ảnh giao dịch ngày [0-9]{4}-[0-9]{2}-[0-9]{2}, [0-9]{1,12} ₫\. (?:Tiền chuyển đi|Chưa rõ chiều tiền)\. Cú hỏi: Khoản này là gì\? Người dùng trả lời: `)

func (a *server) chats(w http.ResponseWriter, r *http.Request, s session) {
	owner := s.user.ID
	if r.URL.Query().Get("owner") != owner {
		fail(w, 409, "Tài khoản đã thay đổi.")
		return
	}
	ctx := r.Context()
	thread := r.PathValue("id")
	if thread == "" {
		rows, err := a.db.QueryContext(ctx, `SELECT id,CASE WHEN messages->0->>'content' ~* $2 THEN '[ẩn thông tin bảo mật]'
 ELSE left(messages->0->>'content',256) END,updated_at FROM ai_chats WHERE user_id=$1 ORDER BY updated_at DESC`, owner, secretChatPattern)
		if err != nil {
			fail(w, 503, "Không thể tải lịch sử.")
			return
		}
		defer rows.Close()
		type item struct {
			ID      string    `json:"id"`
			Title   string    `json:"title"`
			Updated time.Time `json:"updatedAt"`
		}
		list := []item{}
		for rows.Next() {
			var c item
			if rows.Scan(&c.ID, &c.Title, &c.Updated) != nil {
				fail(w, 503, "Không thể tải lịch sử.")
				return
			}
			title := []rune(photoQuestionPrefix.ReplaceAllString(c.Title, ""))
			c.Title = string(title[:min(len(title), 100)])
			list = append(list, c)
		}
		if rows.Err() != nil {
			fail(w, 503, "Không thể tải lịch sử.")
			return
		}
		response(w, 200, map[string]any{"chats": list})
		return
	}
	var raw json.RawMessage
	var err error
	switch {
	case thread == "latest" && r.Method == "GET":
		err = a.db.QueryRowContext(ctx, "SELECT id,messages FROM ai_chats WHERE user_id=$1 AND updated_at >= "+chatMidnight+" ORDER BY updated_at DESC LIMIT 1", owner).Scan(&thread, &raw)
		if errors.Is(err, sql.ErrNoRows) {
			response(w, 200, map[string]any{})
			return
		}
	case !validReminderUUID(thread):
		fail(w, 400, "Mã trò chuyện không hợp lệ.")
		return
	case r.Method == "DELETE":
		err = a.db.QueryRowContext(ctx, "DELETE FROM ai_chats WHERE user_id=$1 AND id=$2 RETURNING id", owner, thread).Scan(&thread)
	default:
		err = a.db.QueryRowContext(ctx, "SELECT messages FROM ai_chats WHERE user_id=$1 AND id=$2", owner, thread).Scan(&raw)
	}
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Không tìm thấy cuộc trò chuyện.")
		return
	}
	if err != nil {
		fail(w, 503, "Không thể truy cập lịch sử.")
		return
	}
	if bytes.Contains(raw, []byte("Ảnh giao dịch ngày ")) || bytes.Contains(raw, []byte(`"budgetTrial"`)) || bytes.Contains(raw, []byte(`"budgetSnapshot"`)) {
		var messages []map[string]json.RawMessage
		if json.Unmarshal(raw, &messages) != nil {
			fail(w, 503, "Không thể tải lịch sử.")
			return
		}
		for _, m := range messages {
			delete(m, "budgetTrial")
			delete(m, "budgetSnapshot")
			var content string
			if string(m["role"]) == `"user"` && json.Unmarshal(m["content"], &content) == nil && photoQuestionPrefix.MatchString(content) {
				m["content"], _ = json.Marshal(photoQuestionPrefix.ReplaceAllString(content, ""))
			}
		}
		response(w, 200, map[string]any{"conversationId": thread, "messages": messages})
		return
	}
	response(w, 200, map[string]any{"conversationId": thread, "messages": raw})
}

func finishChatAction(ctx context.Context, tx *sql.Tx, owner string, act aiAction) error {
	key, ok := act.Args["requestKey"].(string)
	if !ok || key == "" {
		return nil
	}
	text := "Đã ghi sổ."
	if amount, ok := act.Args["amount"].(float64); ok {
		text += " " + vnd(amount)
	}
	switch act.Name {
	case "record_refund":
		text = "Đã ghi hoàn tiền " + vnd(act.Args["amount"].(float64)) + " · Giảm chi tiêu, không tính thu nhập."
	case "record_card_purchase":
		text += " · Chi thẻ · " + act.Args["category"].(string) + " · Tiền mặt không đổi."
	case "record_transaction":
		direction := "Chi"
		if act.Args["type"] == "income" {
			direction = "Thu"
		}
		category, _ := act.Args["category"].(string)
		date, _ := act.Args["date"].(string)
		text += " · " + direction + " · " + category + " · " + date
	case "create_cash_plan":
		text = "Đã lên lịch " + act.Args["title"].(string) + " · " + vnd(act.Args["amount"].(float64)) + " · " + act.Args["dueDate"].(string) + ". Chưa phát sinh giao dịch."
	case "cancel_cash_plan":
		text = "Đã hủy kế hoạch. Không phát sinh giao dịch."
	case "void_financial_record", "remove_duplicate_debt":
		text = "Đã xóa bản ghi đã chọn."
	case "correct_transaction":
		text = "Đã sửa giao dịch đã chọn."
	case "restore_transaction":
		text = "Đã khôi phục giao dịch vừa xóa."
	}
	_, err := tx.ExecContext(ctx, `UPDATE ai_chats SET messages=(
		SELECT jsonb_agg(CASE WHEN m->>'pendingKey'=$2 THEN
			jsonb_strip_nulls(jsonb_build_object('role','assistant','content',COALESCE((SELECT result->>'debtReceipt' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2),$3::text),
                'suggestions',m->'suggestions',
                'suggestionTones',m->'suggestionTones',
                'deletionKey',CASE WHEN $4 THEN $2::text END,
                'importSummary',(SELECT result->'importSummary' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2),
                'spendingAlerts',(SELECT result->'spendingAlerts' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2),
                'card',(SELECT result->'card' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2),
                'transactionIds',(SELECT result->'transactionIds' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2))) ELSE m END ORDER BY n)
		FROM jsonb_array_elements(messages) WITH ORDINALITY AS t(m,n))
		WHERE user_id=$1 AND messages @> jsonb_build_array(jsonb_build_object('pendingKey',$2::text))`, owner, key, text, act.Name == "void_financial_record" && act.Args["kind"] == "transaction")
	return err
}
