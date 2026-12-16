package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// Append only the new turn. Never persist client-supplied history or executable actions.
func (a *server) saveChat(ctx context.Context, owner, thread, question string, proposal aiProposal) (string, error) {
	answer := proposal.Message
	if proposal.Title != "" {
		answer += "\n\nĐề xuất lời nhắc: " + proposal.Title + " · " + proposal.DueAt
	}
	turn, err := json.Marshal([]aiMessage{{Role: "user", Content: question}, {Role: "assistant", Content: answer}})
	if err != nil {
		return "", err
	}
	if thread == "" {
		thread, err = id()
		if err != nil {
			return "", err
		}
		_, err = a.db.ExecContext(ctx, "INSERT INTO ai_chats(id,user_id,messages) VALUES($1,$2,$3)", thread, owner, turn)
	} else {
		err = a.db.QueryRowContext(ctx, "UPDATE ai_chats SET messages=messages || $3::jsonb, updated_at=now() WHERE id=$1 AND user_id=$2 RETURNING id", thread, owner, turn).Scan(&thread)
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
		err = a.db.QueryRowContext(ctx, "SELECT id,messages FROM ai_chats WHERE user_id=$1 ORDER BY updated_at DESC LIMIT 1", owner).Scan(&thread, &raw)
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
