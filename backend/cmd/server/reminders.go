package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"
	"unicode/utf8"
)

type reminder struct {
	Monthly  bool      `json:"monthly,omitempty"`
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	DueAt    time.Time `json:"dueAt"`
	TimeZone string    `json:"timeZone"`
	Revision int64     `json:"revision"`
}

type reminderInput struct {
	Monthly    bool   `json:"monthly,omitempty"`
	RequestKey string `json:"requestKey"`
	Title      string `json:"title"`
	DueAt      string `json:"dueAt"`
	TimeZone   string `json:"timeZone"`
}

func readReminder(row interface{ Scan(...any) error }) (reminder, error) {
	var result reminder
	if err := row.Scan(&result.ID, &result.Title, &result.DueAt, &result.TimeZone, &result.Revision, &result.Monthly); err != nil {
		return result, err
	}
	zone, err := time.LoadLocation(result.TimeZone)
	if err != nil {
		return reminder{}, err
	}
	result.DueAt = result.DueAt.In(zone)
	return result, nil
}

func validateReminder(title *string, dueAt, timeZone string) (time.Time, bool) {
	*title = strings.TrimSpace(*title)
	if *title == "" || utf8.RuneCountInString(*title) > 200 || strings.IndexFunc(*title, unicode.IsControl) >= 0 ||
		timeZone == "" || timeZone == "Local" {
		return time.Time{}, false
	}
	when, err := time.Parse(time.RFC3339, dueAt)
	if err != nil || when.Year() < 1 {
		return time.Time{}, false
	}
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return time.Time{}, false
	}
	_, actual := when.Zone()
	_, expected := when.In(loc).Zone()
	return when, actual == expected
}

func reminderFailure(status int, message string) (int, map[string]any) {
	return status, map[string]any{"error": message}
}

func (a *server) createReminder(w http.ResponseWriter, r *http.Request, s session) {
	var in reminderInput
	if !decode(w, r, &in) {
		return
	}
	status, out := a.saveReminder(r.Context(), s.user.ID, in)
	response(w, status, out)
}

func validReminderKey(key string) bool {
	return validReminderUUID(key) && key[14] == '4' && strings.ContainsRune("89ab", rune(key[19]))
}

func (a *server) saveReminder(ctx context.Context, owner string, in reminderInput) (int, map[string]any) {
	in.RequestKey = strings.ToLower(in.RequestKey)
	when, ok := validateReminder(&in.Title, in.DueAt, in.TimeZone)
	if !ok || in.Monthly && in.TimeZone != "Asia/Ho_Chi_Minh" || !validReminderKey(in.RequestKey) {
		return reminderFailure(400, "Lời nhắc không hợp lệ.")
	}
	payload, err := json.Marshal(struct {
		Title    string    `json:"title"`
		DueAt    time.Time `json:"dueAt"`
		TimeZone string    `json:"timeZone"`
		Monthly  bool      `json:"monthly,omitempty"`
	}{in.Title, when.UTC(), in.TimeZone, in.Monthly})
	if err != nil {
		return reminderFailure(500, "Không thể tạo lời nhắc.")
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(payload))
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return reminderFailure(500, "Không thể tạo lời nhắc.")
	}
	defer tx.Rollback()
	var userID string
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", owner).Scan(&userID); err != nil {
		return reminderFailure(500, "Không thể tạo lời nhắc.")
	}
	var storedFingerprint sql.NullString
	var reminderID string
	err = tx.QueryRowContext(ctx, `SELECT fingerprint,reminder_id FROM reminder_requests WHERE user_id=$1 AND request_key=$2`, userID, in.RequestKey).
		Scan(&storedFingerprint, &reminderID)
	if err == nil {
		if !storedFingerprint.Valid {
			var exists bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM reminders WHERE user_id=$1 AND id=$2)`, userID, reminderID).Scan(&exists); err != nil {
				return reminderFailure(500, "Không thể kiểm tra lời nhắc.")
			} else if exists {
				return reminderFailure(409, "Lời nhắc đã thay đổi. Hãy tải lại.")
			} else {
				return reminderFailure(410, "Lời nhắc đã bị xóa.")
			}
		}
		if storedFingerprint.String != fingerprint {
			return reminderFailure(409, "Mã yêu cầu đã được dùng cho lời nhắc khác.")
		}
		var result reminder
		result, err = readReminder(tx.QueryRowContext(ctx, `SELECT id,title,due_at,time_zone,revision,monthly FROM reminders WHERE user_id=$1 AND id=$2`, userID, reminderID))
		if errors.Is(err, sql.ErrNoRows) {
			return reminderFailure(410, "Lời nhắc đã bị xóa.")
		}
		if err != nil {
			return reminderFailure(500, "Không thể tải lời nhắc.")
		}
		if err = tx.Commit(); err != nil {
			return reminderFailure(500, "Không thể tải lời nhắc.")
		}
		return 200, map[string]any{"reminder": result}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return reminderFailure(500, "Không thể kiểm tra lời nhắc.")
	}
	reminderID, err = id()
	if err != nil {
		return reminderFailure(500, "Không thể tạo lời nhắc.")
	}
	var result reminder
	result, err = readReminder(tx.QueryRowContext(ctx, `INSERT INTO reminders (id,user_id,title,due_at,time_zone,monthly)
		SELECT $1,$2,$3,$4,$5,$6 WHERE $4::timestamptz > clock_timestamp()
		RETURNING id,title,due_at,time_zone,revision,monthly`, reminderID, owner, in.Title, when, in.TimeZone, in.Monthly))
	if errors.Is(err, sql.ErrNoRows) {
		return reminderFailure(400, "Thời gian lời nhắc phải ở trong tương lai.")
	}
	if err != nil {
		return reminderFailure(500, "Không thể lưu lời nhắc.")
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO reminder_requests(user_id,request_key,fingerprint,reminder_id) VALUES($1,$2,$3,$4)`, userID, in.RequestKey, fingerprint, reminderID); err != nil {
		return reminderFailure(500, "Không thể lưu lời nhắc.")
	}
	if err = tx.Commit(); err != nil {
		return reminderFailure(500, "Không thể lưu lời nhắc. Hãy thử lại với cùng mã yêu cầu.")
	}
	return 201, map[string]any{"reminder": result}
}

func (a *server) listReminders(w http.ResponseWriter, r *http.Request, s session) {
	query := r.URL.Query()
	limit := 100
	if values, present := query["limit"]; present {
		if len(values) != 1 {
			fail(w, 400, "Giới hạn trang không hợp lệ.")
			return
		}
		var err error
		limit, err = strconv.Atoi(values[0])
		if err != nil || limit < 1 || limit > 100 {
			fail(w, 400, "Giới hạn trang không hợp lệ.")
			return
		}
	}
	// ponytail: this is not a snapshot; inserts before the cursor need a refresh.
	// Add a snapshot or change feed when clients need complete concurrent sync.
	cursor := "00000000-0000-0000-0000-000000000000"
	if values, present := query["cursor"]; present {
		if len(values) != 1 || !validReminderUUID(values[0]) {
			fail(w, 400, "Con trỏ trang không hợp lệ.")
			return
		}
		cursor = values[0]
	}
	status, out := a.reminderPage(r.Context(), s.user.ID, cursor, limit)
	response(w, status, out)
}

func (a *server) reminderPage(ctx context.Context, owner string, cursor string, limit int) (int, map[string]any) {
	rows, err := a.db.QueryContext(ctx, `SELECT id,title,due_at,time_zone,revision,monthly FROM reminders
		WHERE user_id=$1 AND id>$2 ORDER BY id LIMIT $3`, owner, cursor, limit+1)
	if err != nil {
		return reminderFailure(500, "Không thể tải lời nhắc.")
	}
	defer rows.Close()
	items := make([]reminder, 0)
	for rows.Next() {
		item, err := readReminder(rows)
		if err != nil {
			return reminderFailure(500, "Không thể tải lời nhắc.")
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return reminderFailure(500, "Không thể tải lời nhắc.")
	}
	var nextCursor any
	if len(items) > limit {
		items = items[:limit]
		nextCursor = items[len(items)-1].ID
	}
	return 200, map[string]any{"reminders": items, "nextCursor": nextCursor}
}

func (a *server) reminderNotificationSnapshot(w http.ResponseWriter, r *http.Request, s session) {
	// ponytail: at most 50 local schedules; add replenishment when background sync is available.
	rows, err := a.db.QueryContext(r.Context(), `WITH upcoming AS (
        SELECT id,due_at,revision FROM reminders
        WHERE user_id=$1 AND NOT monthly AND due_at>CURRENT_TIMESTAMP
        UNION ALL
        SELECT CASE WHEN n=0 THEN id ELSE md5(id::text || ':' || n::text)::uuid END, occurrence, revision
        FROM reminders r
        CROSS JOIN LATERAL (
          SELECT due_at AT TIME ZONE 'Asia/Ho_Chi_Minh' AS anchor,
                 CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Ho_Chi_Minh' AS local_now
        ) local_time
        CROSS JOIN LATERAL (
          SELECT greatest(0, (extract(year from local_now)-extract(year from anchor))*12
                  + extract(month from local_now)-extract(month from anchor))::int AS first_month
        ) offsets
        CROSS JOIN LATERAL (
          SELECT n, reminder_occurrence(r.due_at, n) AS occurrence
          FROM generate_series(first_month,first_month+12) n
          WHERE reminder_occurrence(r.due_at, n) > CURRENT_TIMESTAMP
          ORDER BY n LIMIT 12
        ) dates
        WHERE user_id=$1 AND monthly
    ) SELECT id,due_at,revision,COUNT(*) OVER() FROM upcoming ORDER BY due_at,id LIMIT 50`, s.user.ID)
	if err != nil {
		fail(w, 500, "Không thể tải lịch thông báo.")
		return
	}
	defer rows.Close()
	type notificationReminder struct {
		ID       string    `json:"id"`
		DueAt    time.Time `json:"dueAt"`
		Revision int64     `json:"revision"`
	}
	items := make([]notificationReminder, 0)
	var total int64
	for rows.Next() {
		var item notificationReminder
		if err = rows.Scan(&item.ID, &item.DueAt, &item.Revision, &total); err != nil {
			fail(w, 500, "Không thể tải lịch thông báo.")
			return
		}
		item.DueAt = item.DueAt.UTC()
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		fail(w, 500, "Không thể tải lịch thông báo.")
		return
	}
	var revision int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT revision FROM financial_states WHERE user_id=$1", s.user.ID).Scan(&revision); err != nil {
		fail(w, 500, "Không thể kiểm tra phiên bản sổ.")
		return
	}
	response(w, 200, map[string]any{"reminders": items, "total": total, "bookRevision": revision})
}

func validReminderUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	raw := strings.ReplaceAll(value, "-", "")
	if len(raw) != 32 {
		return false
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return false
	}
	return true
}

func reminderID(r *http.Request) string {
	value := r.PathValue("id")
	if !validReminderUUID(value) {
		return ""
	}
	return value
}

func (a *server) getReminder(w http.ResponseWriter, r *http.Request, s session) {
	id := reminderID(r)
	if id == "" {
		fail(w, 404, "Không tìm thấy lời nhắc.")
		return
	}
	item, err := readReminder(a.db.QueryRowContext(r.Context(), `SELECT id,title,due_at,time_zone,revision,monthly FROM reminders WHERE user_id=$1 AND id=$2`, s.user.ID, id))
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Không tìm thấy lời nhắc.")
		return
	}
	if err != nil {
		fail(w, 500, "Không thể tải lời nhắc.")
		return
	}
	response(w, 200, map[string]any{"reminder": item})
}

func (a *server) reminderChangeConflict(ctx context.Context, owner, id string) (int, map[string]any) {
	var revision int64
	err := a.db.QueryRowContext(ctx, `SELECT revision FROM reminders WHERE user_id=$1 AND id=$2`, owner, id).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return reminderFailure(404, "Không tìm thấy lời nhắc.")
	} else if err != nil {
		return reminderFailure(500, "Không thể kiểm tra lời nhắc.")
	} else {
		return reminderFailure(409, "Lời nhắc đã thay đổi. Hãy tải lại trước khi tiếp tục.")
	}
}

type reminderEdit struct {
	Title    string `json:"title"`
	DueAt    string `json:"dueAt"`
	TimeZone string `json:"timeZone"`
	Revision int64  `json:"revision"`
}

func (a *server) updateReminder(w http.ResponseWriter, r *http.Request, s session) {
	id := reminderID(r)
	if id == "" {
		fail(w, 404, "Không tìm thấy lời nhắc.")
		return
	}
	var in reminderEdit
	if !decode(w, r, &in) {
		return
	}
	status, out := a.changeReminder(r.Context(), s.user.ID, id, in)
	response(w, status, out)
}

func (a *server) changeReminder(ctx context.Context, owner string, id string, in reminderEdit) (int, map[string]any) {
	when, ok := validateReminder(&in.Title, in.DueAt, in.TimeZone)
	if !ok || in.Revision < 1 {
		return reminderFailure(400, "Lời nhắc không hợp lệ.")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return reminderFailure(500, "Không thể cập nhật lời nhắc.")
	}
	defer tx.Rollback()
	var userID string
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", owner).Scan(&userID); err != nil {
		return reminderFailure(500, "Không thể cập nhật lời nhắc.")
	}
	item, err := readReminder(tx.QueryRowContext(ctx, `UPDATE reminders SET title=$4,due_at=$5,time_zone=$6,revision=revision+1
		WHERE user_id=$1 AND id=$2 AND revision=$3 AND (NOT monthly OR $6='Asia/Ho_Chi_Minh')
		AND ($5::timestamptz > clock_timestamp() OR (monthly AND due_at <= clock_timestamp() AND
		    (due_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date = ($5::timestamptz AT TIME ZONE 'Asia/Ho_Chi_Minh')::date))
		RETURNING id,title,due_at,time_zone,revision,monthly`,
		userID, id, in.Revision, in.Title, when, in.TimeZone))
	if errors.Is(err, sql.ErrNoRows) {
		var revision int64
		err = tx.QueryRowContext(ctx, `SELECT revision FROM reminders WHERE user_id=$1 AND id=$2`, userID, id).Scan(&revision)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return reminderFailure(404, "Không tìm thấy lời nhắc.")
		case err != nil:
			return reminderFailure(500, "Không thể kiểm tra lời nhắc.")
		case revision != in.Revision:
			return reminderFailure(409, "Lời nhắc đã thay đổi. Hãy tải lại trước khi tiếp tục.")
		default:
			return reminderFailure(400, "Thời gian lời nhắc phải ở trong tương lai.")
		}
	}
	if err != nil {
		return reminderFailure(500, "Không thể cập nhật lời nhắc.")
	}
	result, err := tx.ExecContext(ctx, `UPDATE reminder_requests SET fingerprint=NULL WHERE user_id=$1 AND reminder_id=$2`, userID, id)
	if err != nil {
		return reminderFailure(500, "Không thể cập nhật lời nhắc.")
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return reminderFailure(500, "Không thể cập nhật lời nhắc.")
	}
	if err = tx.Commit(); err != nil {
		return reminderFailure(500, "Không thể xác nhận cập nhật. Hãy tải lại.")
	}
	return 200, map[string]any{"reminder": item}
}

func (a *server) deleteReminder(w http.ResponseWriter, r *http.Request, s session) {
	id := reminderID(r)
	if id == "" {
		fail(w, 404, "Không tìm thấy lời nhắc.")
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decode(w, r, &in) {
		return
	}
	status, out := a.removeReminder(r.Context(), s.user.ID, id, in.Revision)
	response(w, status, out)
}

func (a *server) removeReminder(ctx context.Context, owner string, id string, revision int64) (int, map[string]any) {
	if revision < 1 {
		return reminderFailure(400, "Phiên bản lời nhắc không hợp lệ.")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return reminderFailure(500, "Không thể xóa lời nhắc.")
	}
	defer tx.Rollback()
	var userID string
	if err = tx.QueryRowContext(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", owner).Scan(&userID); err != nil {
		return reminderFailure(500, "Không thể xóa lời nhắc.")
	}
	var deletedID string
	err = tx.QueryRowContext(ctx, `DELETE FROM reminders WHERE user_id=$1 AND id=$2 AND revision=$3 RETURNING id`, userID, id, revision).Scan(&deletedID)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		return a.reminderChangeConflict(ctx, owner, id)
	}
	if err != nil {
		return reminderFailure(500, "Không thể xóa lời nhắc.")
	}
	result, err := tx.ExecContext(ctx, `UPDATE reminder_requests SET fingerprint=NULL WHERE user_id=$1 AND reminder_id=$2`, userID, deletedID)
	if err != nil {
		return reminderFailure(500, "Không thể xóa lời nhắc.")
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return reminderFailure(500, "Không thể xóa lời nhắc.")
	}
	if err = tx.Commit(); err != nil {
		return reminderFailure(500, "Không thể xác nhận lời nhắc đã xóa. Hãy tải lại.")
	}
	return 200, map[string]any{"deleted": true}
}
