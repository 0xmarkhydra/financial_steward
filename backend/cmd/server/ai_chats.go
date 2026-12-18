package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const chatMidnight = `(date_trunc('day', now() AT TIME ZONE 'Asia/Ho_Chi_Minh') AT TIME ZONE 'Asia/Ho_Chi_Minh')`

// Search only this account's saved turns. Deleting a chat also removes its memory.
func (a *server) chatMemory(ctx context.Context, owner, thread, question string, recent int) (string, error) {
	// Keep new turns, explicit preferences and topical matches from older chats.
	// Exclude the tail already sent by the client and avoid replaying credentials.
	rows, err := a.db.QueryContext(ctx, `
    WITH turns AS (
      SELECT updated_at, n, m->>'content' AS q, messages->(n::int)->>'content' AS a
      FROM ai_chats CROSS JOIN LATERAL jsonb_array_elements(messages) WITH ORDINALITY AS t(m,n)
      WHERE user_id=$1 AND m->>'role'='user'
        AND (id::text<>$2 OR n<=jsonb_array_length(messages)-$3::int)
    ), ranked AS (
      SELECT *,row_number() OVER (ORDER BY updated_at DESC,n DESC) AS recency,
        q ~* '(hãy nhớ|nhớ giúp|ghi nhớ|gọi tôi|gọi mình|tên tôi|tên mình|mục tiêu|ưu tiên|thích|thói quen|hàng tháng|mỗi tháng|từ nay|đính chính)' AS personal,
        cardinality(ARRAY(SELECT unnest(tsvector_to_array(to_tsvector('simple',left(q,2000))))
          INTERSECT SELECT word FROM unnest(tsvector_to_array(to_tsvector('simple',$4))) word
          WHERE length(word)>1 AND word NOT IN ('tôi','mình','bạn','của','là','có','cho','và','bao','nhiêu','không','thì','gì','đã','nhé'))) AS relevance
      FROM turns WHERE q !~* '(mật khẩu|password|otp|mã pin|api.key|số thẻ)'
    ), selected AS (
      SELECT * FROM ranked ORDER BY (recency<=3) DESC, (relevance + personal::int * 2) DESC, recency LIMIT 16
    )
    SELECT to_char(updated_at AT TIME ZONE 'Asia/Ho_Chi_Minh','YYYY-MM-DD'),left(q,400),
           CASE WHEN recency<=3 AND a !~* '(mật khẩu|password|otp|mã pin|api.key|số thẻ)' THEN left(a,300) ELSE '' END
    FROM selected ORDER BY recency DESC`, owner, thread, recent, question)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var memory strings.Builder
	for rows.Next() {
		var day, q, answer string
		if err := rows.Scan(&day, &q, &answer); err != nil {
			return "", err
		}
		line, _ := json.Marshal(map[string]string{"date": day, "user": q, "assistant": answer})
		memory.Write(line)
		memory.WriteByte('\n')
	}
	return memory.String(), rows.Err()
}

// Append only the new turn. Never persist client-supplied history or executable actions.
func (a *server) saveChat(ctx context.Context, owner, thread, question string, proposal aiProposal, sentAt time.Time) (string, error) {
	answer := proposal.Message
	if proposal.Title != "" {
		answer += "\n\nĐề xuất lời nhắc: " + proposal.Title + " · " + proposal.DueAt
	}
	reply := map[string]string{"role": "assistant", "content": answer}
	if proposal.Action != nil {
		if key, ok := proposal.Action.Args["requestKey"].(string); ok && key != "" {
			reply["pendingKey"] = key
		}
	}
	turn, err := json.Marshal([]map[string]string{{"role": "user", "content": question}, reply})
	if err != nil {
		return "", err
	}
	if thread == "" {
		thread, err = id()
		if err != nil {
			return "", err
		}
		_, err = a.db.ExecContext(ctx, "INSERT INTO ai_chats(id,user_id,messages,updated_at) VALUES($1,$2,$3,$4)", thread, owner, turn, sentAt)
	} else {
		err = a.db.QueryRowContext(ctx, "UPDATE ai_chats SET messages=messages || $3::jsonb, updated_at=greatest(updated_at,$4) WHERE id=$1 AND user_id=$2 RETURNING id", thread, owner, turn, sentAt).Scan(&thread)
	}
	return thread, err
}

func (a *server) chats(w http.ResponseWriter, r *http.Request, s session) {
	owner := s.user.ID
	if r.URL.Query().Get("owner") != owner {
		fail(w, 409, "Tài khoản đã thay đổi.")
		return
	}
	ctx := r.Context()
	thread := r.PathValue("id")
	if thread == "" {
		rows, err := a.db.QueryContext(ctx, "SELECT id,left(messages->0->>'content',100),updated_at FROM ai_chats WHERE user_id=$1 ORDER BY updated_at DESC", owner)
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
	response(w, 200, map[string]any{"conversationId": thread, "messages": raw})
}

func (a *server) finishChatAction(ctx context.Context, owner string, act aiAction) error {
	key, ok := act.Args["requestKey"].(string)
	if !ok || key == "" {
		return nil
	}
	text := "Đã ghi sổ."
	if amount, ok := act.Args["amount"].(float64); ok {
		text += " " + vnd(amount)
	}
	_, err := a.db.ExecContext(ctx, `UPDATE ai_chats SET messages=(
		SELECT jsonb_agg(CASE WHEN m->>'pendingKey'=$2 THEN
			jsonb_strip_nulls(jsonb_build_object('role','assistant','content',$3::text,
                'transactionIds',(SELECT result->'transactionIds' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2))) ELSE m END ORDER BY n)
		FROM jsonb_array_elements(messages) WITH ORDINALITY AS t(m,n))
		WHERE user_id=$1 AND messages @> jsonb_build_array(jsonb_build_object('pendingKey',$2::text))`, owner, key, text)
	return err
}
