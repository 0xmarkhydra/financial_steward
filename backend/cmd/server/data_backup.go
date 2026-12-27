package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"financialsteward/backend/internal/finance"
)

const backupFormat = "financial-steward-finance"

// Version 2 is the older web file: the book only. Version 3 adds reminders and chats.
type backupFile struct {
	Format     string           `json:"format"`
	Version    int              `json:"version"`
	ExportedAt string           `json:"exportedAt,omitempty"`
	Finance    json.RawMessage  `json:"finance"`
	Reminders  []backupReminder `json:"reminders"`
	Chats      []backupChat     `json:"chats"`
}

type backupReminder struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	DueAt    time.Time `json:"dueAt"`
	TimeZone string    `json:"timeZone"`
	Monthly  bool      `json:"monthly,omitempty"`
}

type backupChat struct {
	ID        string          `json:"id"`
	UpdatedAt time.Time       `json:"updatedAt"`
	Messages  []backupMessage `json:"messages"`
}

// Only the words. Cards, pending keys and budget trials act on one account.
type backupMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (a *server) exportBackup(w http.ResponseWriter, r *http.Request, s session) {
	out, err := a.readBackup(r.Context(), s.user.ID)
	if err != nil {
		fail(w, 500, "Không thể xuất dữ liệu.")
		return
	}
	response(w, 200, out)
}

func (a *server) readBackup(ctx context.Context, owner string) (backupFile, error) {
	out := backupFile{Format: backupFormat, Version: 3, ExportedAt: time.Now().UTC().Format(time.RFC3339), Reminders: []backupReminder{}, Chats: []backupChat{}}
	// One snapshot, so the file never mixes two moments.
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&out.Finance); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id,title,due_at,time_zone,monthly FROM reminders WHERE user_id=$1 ORDER BY due_at,id", owner)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var item backupReminder
		if err = rows.Scan(&item.ID, &item.Title, &item.DueAt, &item.TimeZone, &item.Monthly); err != nil {
			return out, err
		}
		out.Reminders = append(out.Reminders, item)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	chats, err := tx.QueryContext(ctx, "SELECT id,updated_at,messages FROM ai_chats WHERE user_id=$1 ORDER BY updated_at,id", owner)
	if err != nil {
		return out, err
	}
	defer chats.Close()
	for chats.Next() {
		var item backupChat
		var raw []byte
		if err = chats.Scan(&item.ID, &item.UpdatedAt, &raw); err != nil {
			return out, err
		}
		if err = json.Unmarshal(raw, &item.Messages); err != nil {
			return out, err
		}
		for i, m := range item.Messages {
			if m.Role == "user" {
				item.Messages[i].Content = photoQuestionPrefix.ReplaceAllString(m.Content, "")
			}
		}
		out.Chats = append(out.Chats, item)
	}
	return out, chats.Err()
}

func (f backupFile) check() (finance.Data, error) {
	if f.Format != backupFormat || f.Version != 2 && f.Version != 3 {
		return finance.Data{}, errors.New("Tệp không phải bản xuất của Cú Quản Gia.")
	}
	data, err := finance.Decode(f.Finance)
	if err != nil {
		return data, errors.New("Sổ trong tệp không hợp lệ: " + err.Error())
	}
	for _, item := range f.Reminders {
		title := item.Title
		if _, ok := validateReminder(&title, item.DueAt.UTC().Format(time.RFC3339), "UTC"); !ok || item.ID == "" ||
			item.Monthly && item.TimeZone != "Asia/Ho_Chi_Minh" || item.TimeZone == "" || item.TimeZone == "Local" {
			return data, errors.New("Tệp có lời nhắc không hợp lệ.")
		}
		if _, err := time.LoadLocation(item.TimeZone); err != nil {
			return data, errors.New("Tệp có lời nhắc không hợp lệ.")
		}
	}
	for _, chat := range f.Chats {
		if chat.ID == "" || len(chat.Messages) == 0 || chat.UpdatedAt.Year() < 2000 {
			return data, errors.New("Tệp có cuộc trò chuyện không hợp lệ.")
		}
		for _, m := range chat.Messages {
			if m.Role != "user" && m.Role != "assistant" || !utf8.ValidString(m.Content) || bytes.IndexByte([]byte(m.Content), 0) >= 0 {
				return data, errors.New("Tệp có cuộc trò chuyện không hợp lệ.")
			}
		}
	}
	return data, nil
}

// The same row imported twice by one person gets the same ID; another person's never collides.
func importedID(owner, kind, source string) string {
	sum := sha256.Sum256([]byte("backup\x00" + owner + "\x00" + kind + "\x00" + source))
	sum[6], sum[8] = sum[6]&0x0f|0x40, sum[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}

// importBackup replaces the book and adds reminders and chats that are not there yet.
func (a *server) importBackup(w http.ResponseWriter, r *http.Request, s session) {
	var in struct {
		Owner    string     `json:"owner"`
		Revision int64      `json:"revision"`
		Backup   backupFile `json:"backup"`
	}
	// Chats make this larger than the 4 MB book limit.
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		fail(w, 400, "Tệp không đúng định dạng hoặc quá lớn.")
		return
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		fail(w, 400, "Tệp không đúng định dạng.")
		return
	}
	owner, ctx := s.user.ID, r.Context()
	if in.Owner != owner {
		fail(w, 409, "Tài khoản đã thay đổi. Hãy tải lại sổ.")
		return
	}
	data, err := in.Backup.check()
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	raw, err := json.Marshal(data)
	// Later saves send the whole book through the 4 MB limit.
	if err != nil || len(raw) > 4<<20-4096 {
		fail(w, 400, "Sổ trong tệp quá lớn.")
		return
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500, "Không thể nhập dữ liệu.")
		return
	}
	defer tx.Rollback()
	var current int64
	var stored []byte
	if err = tx.QueryRowContext(ctx, "SELECT revision,data FROM financial_states WHERE user_id=$1 FOR UPDATE", owner).Scan(&current, &stored); err != nil {
		fail(w, 500, "Không thể đọc dữ liệu hiện tại.")
		return
	}
	if current != in.Revision {
		fail(w, 409, "Dữ liệu đã thay đổi ở thiết bị khác. Hãy tải lại trước khi tiếp tục.")
		return
	}
	previous, err := finance.Decode(stored)
	if err != nil {
		fail(w, 500, "Dữ liệu đã lưu không hợp lệ.")
		return
	}
	reminders, chats, err := saveBackup(ctx, tx, owner, current+1, previous, data, raw, in.Backup)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "Không thể nhập dữ liệu. Sổ hiện tại không thay đổi.")
		return
	}
	response(w, 200, map[string]any{"revision": current + 1, "reminders": reminders, "chats": chats})
}

func saveBackup(ctx context.Context, tx *sql.Tx, owner string, revision int64, previous, data finance.Data, raw []byte, file backupFile) (reminders, chats int64, err error) {
	if _, err = tx.ExecContext(ctx, "UPDATE financial_states SET data=$1,revision=$2,updated_at=now() WHERE user_id=$3", raw, revision, owner); err != nil {
		return
	}
	if err = syncLedger(ctx, tx, owner, revision, previous, data, "state", nil); err != nil {
		return
	}
	if _, err = spendAfterWrite(ctx, tx, owner, revision, previous, data, time.Now(), nil, nil); err != nil {
		return
	}
	for _, change := range financeStateChanges(previous, data) {
		if _, err = tx.ExecContext(ctx, "INSERT INTO financial_journal (user_id,revision,event_type,action,record_id,title,amount) VALUES ($1,$2,$3,$4,$5,$6,$7)",
			owner, revision, change.Kind, change.Action, change.ID, change.Title, change.Amount); err != nil {
			return
		}
	}
	add := func(count *int64, query string, args ...any) error {
		result, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		*count += n
		return err
	}
	for _, item := range file.Reminders {
		if err = add(&reminders, `INSERT INTO reminders(id,user_id,title,due_at,time_zone,monthly) SELECT $1,$2,$3,$4,$5,$6
			WHERE NOT EXISTS(SELECT 1 FROM reminders WHERE user_id=$2 AND id::text=$7) ON CONFLICT (id) DO NOTHING`,
			importedID(owner, "reminder", item.ID), owner, item.Title, item.DueAt, item.TimeZone, item.Monthly, item.ID); err != nil {
			return
		}
	}
	for _, chat := range file.Chats {
		var messages []byte
		if messages, err = json.Marshal(chat.Messages); err != nil {
			return
		}
		if err = add(&chats, `INSERT INTO ai_chats(id,user_id,messages,updated_at) SELECT $1,$2,$3,least($4::timestamptz,now())
			WHERE NOT EXISTS(SELECT 1 FROM ai_chats WHERE user_id=$2 AND id::text=$5) ON CONFLICT (id) DO NOTHING`,
			importedID(owner, "chat", chat.ID), owner, messages, chat.UpdatedAt, chat.ID); err != nil {
			return
		}
	}
	return
}
