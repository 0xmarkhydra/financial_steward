package main

import (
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

func (a *server) createReminder(w http.ResponseWriter, r *http.Request, s session) {
	var in reminderInput
	if !decode(w, r, &in) {
		return
	}
	when, ok := validateReminder(&in.Title, in.DueAt, in.TimeZone)
	in.RequestKey = strings.ToLower(in.RequestKey)
	if !ok || (in.Monthly && in.TimeZone != "Asia/Ho_Chi_Minh") || !validReminderUUID(in.RequestKey) || in.RequestKey[14] != '4' || !strings.ContainsRune("89ab", rune(in.RequestKey[19])) {
		fail(w, 400, "Lời nhắc không hợp lệ.")
		return
	}
	payload, err := json.Marshal(struct {
		Title    string    `json:"title"`
		DueAt    time.Time `json:"dueAt"`
		TimeZone string    `json:"timeZone"`
		Monthly  bool      `json:"monthly,omitempty"`
	}{in.Title, when.UTC(), in.TimeZone, in.Monthly})
	if err != nil {
		fail(w, 500, "Không thể tạo lời nhắc.")
		return
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(payload))
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "Không thể tạo lời nhắc.")
		return
	}
	defer tx.Rollback()
	var userID string
	if err = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE id=$1 FOR UPDATE", s.user.ID).Scan(&userID); err != nil {
		fail(w, 500, "Không thể tạo lời nhắc.")
		return
	}
	var storedFingerprint sql.NullString
	var reminderID string
	err = tx.QueryRowContext(r.Context(), `SELECT fingerprint,reminder_id FROM reminder_requests WHERE user_id=$1 AND request_key=$2`, userID, in.RequestKey).
		Scan(&storedFingerprint, &reminderID)
	if err == nil {
		if !storedFingerprint.Valid {
			var exists bool
			if err = tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM reminders WHERE user_id=$1 AND id=$2)`, userID, reminderID).Scan(&exists); err != nil {
				fail(w, 500, "Không thể kiểm tra lời nhắc.")
			} else if exists {
				fail(w, 409, "Lời nhắc đã thay đổi. Hãy tải lại.")
			} else {
				fail(w, 410, "Lời nhắc đã bị xóa.")
			}
			return
		}
		if storedFingerprint.String != fingerprint {
			fail(w, 409, "Mã yêu cầu đã được dùng cho lời nhắc khác.")
			return
		}
		var result reminder
		result, err = readReminder(tx.QueryRowContext(r.Context(), `SELECT id,title,due_at,time_zone,revision,monthly FROM reminders WHERE user_id=$1 AND id=$2`, userID, reminderID))
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, 410, "Lời nhắc đã bị xóa.")
			return
		}
		if err != nil {
			fail(w, 500, "Không thể tải lời nhắc.")
			return
		}
		if err = tx.Commit(); err != nil {
			fail(w, 500, "Không thể tải lời nhắc.")
			return
		}
		response(w, 200, map[string]any{"reminder": result})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		fail(w, 500, "Không thể kiểm tra lời nhắc.")
		return
	}
	reminderID, err = id()
	if err != nil {
		fail(w, 500, "Không thể tạo lời nhắc.")
		return
	}
	var result reminder
	result, err = readReminder(tx.QueryRowContext(r.Context(), `INSERT INTO reminders (id,user_id,title,due_at,time_zone,monthly)
		SELECT $1,$2,$3,$4,$5,$6 WHERE $4::timestamptz > clock_timestamp()
		RETURNING id,title,due_at,time_zone,revision,monthly`, reminderID, s.user.ID, in.Title, when, in.TimeZone, in.Monthly))
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 400, "Thời gian lời nhắc phải ở trong tương lai.")
		return
	}
	if err != nil {
		fail(w, 500, "Không thể lưu lời nhắc.")
		return
	}
	if _, err = tx.ExecContext(r.Context(), `INSERT INTO reminder_requests(user_id,request_key,fingerprint,reminder_id) VALUES($1,$2,$3,$4)`, userID, in.RequestKey, fingerprint, reminderID); err != nil {
		fail(w, 500, "Không thể lưu lời nhắc.")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "Không thể lưu lời nhắc. Hãy thử lại với cùng mã yêu cầu.")
		return
	}
	response(w, 201, map[string]any{"reminder": result})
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
	rows, err := a.db.QueryContext(r.Context(), `SELECT id,title,due_at,time_zone,revision,monthly FROM reminders
		WHERE user_id=$1 AND id>$2 ORDER BY id LIMIT $3`, s.user.ID, cursor, limit+1)
	if err != nil {
		fail(w, 500, "Không thể tải lời nhắc.")
		return
	}
	defer rows.Close()
	items := make([]reminder, 0)
	for rows.Next() {
		item, err := readReminder(rows)
		if err != nil {
			fail(w, 500, "Không thể tải lời nhắc.")
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		fail(w, 500, "Không thể tải lời nhắc.")
		return
	}
	var nextCursor any
	if len(items) > limit {
		items = items[:limit]
		nextCursor = items[len(items)-1].ID
	}
	response(w, 200, map[string]any{"reminders": items, "nextCursor": nextCursor})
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
          SELECT n, (anchor + make_interval(months => n)) AT TIME ZONE 'Asia/Ho_Chi_Minh' AS occurrence
          FROM generate_series(first_month,first_month+12) n
          WHERE anchor + make_interval(months => n) > local_now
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
	response(w, 200, map[string]any{"reminders": items, "total": total})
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

func (a *server) reminderChangeConflict(w http.ResponseWriter, r *http.Request, s session, id string) {
	var revision int64
	err := a.db.QueryRowContext(r.Context(), `SELECT revision FROM reminders WHERE user_id=$1 AND id=$2`, s.user.ID, id).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "Không tìm thấy lời nhắc.")
	} else if err != nil {
		fail(w, 500, "Không thể kiểm tra lời nhắc.")
	} else {
		fail(w, 409, "Lời nhắc đã thay đổi. Hãy tải lại trước khi tiếp tục.")
	}
}

func (a *server) updateReminder(w http.ResponseWriter, r *http.Request, s session) {
	id := reminderID(r)
	if id == "" {
		fail(w, 404, "Không tìm thấy lời nhắc.")
		return
	}
	var in struct {
		Title    string `json:"title"`
		DueAt    string `json:"dueAt"`
		TimeZone string `json:"timeZone"`
		Revision int64  `json:"revision"`
	}
	if !decode(w, r, &in) {
		return
	}
	when, ok := validateReminder(&in.Title, in.DueAt, in.TimeZone)
	if !ok || in.Revision < 1 {
		fail(w, 400, "Lời nhắc không hợp lệ.")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "Không thể cập nhật lời nhắc.")
		return
	}
	defer tx.Rollback()
	var userID string
	if err = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE id=$1 FOR UPDATE", s.user.ID).Scan(&userID); err != nil {
		fail(w, 500, "Không thể cập nhật lời nhắc.")
		return
	}
	item, err := readReminder(tx.QueryRowContext(r.Context(), `UPDATE reminders SET title=$4,due_at=$5,time_zone=$6,revision=revision+1
		WHERE user_id=$1 AND id=$2 AND revision=$3 AND (NOT monthly OR $6='Asia/Ho_Chi_Minh') AND $5::timestamptz > clock_timestamp()
		RETURNING id,title,due_at,time_zone,revision,monthly`,
		userID, id, in.Revision, in.Title, when, in.TimeZone))
	if errors.Is(err, sql.ErrNoRows) {
		var revision int64
		err = tx.QueryRowContext(r.Context(), `SELECT revision FROM reminders WHERE user_id=$1 AND id=$2`, userID, id).Scan(&revision)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			fail(w, 404, "Không tìm thấy lời nhắc.")
		case err != nil:
			fail(w, 500, "Không thể kiểm tra lời nhắc.")
		case revision != in.Revision:
			fail(w, 409, "Lời nhắc đã thay đổi. Hãy tải lại trước khi tiếp tục.")
		default:
			fail(w, 400, "Thời gian lời nhắc phải ở trong tương lai.")
		}
		return
	}
	if err != nil {
		fail(w, 500, "Không thể cập nhật lời nhắc.")
		return
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE reminder_requests SET fingerprint=NULL WHERE user_id=$1 AND reminder_id=$2`, userID, id)
	if err != nil {
		fail(w, 500, "Không thể cập nhật lời nhắc.")
		return
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		fail(w, 500, "Không thể cập nhật lời nhắc.")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "Không thể xác nhận cập nhật. Hãy tải lại.")
		return
	}
	response(w, 200, map[string]any{"reminder": item})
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
	if in.Revision < 1 {
		fail(w, 400, "Phiên bản lời nhắc không hợp lệ.")
		return
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "Không thể xóa lời nhắc.")
		return
	}
	defer tx.Rollback()
	var userID string
	if err = tx.QueryRowContext(r.Context(), "SELECT id FROM users WHERE id=$1 FOR UPDATE", s.user.ID).Scan(&userID); err != nil {
		fail(w, 500, "Không thể xóa lời nhắc.")
		return
	}
	var deletedID string
	err = tx.QueryRowContext(r.Context(), `DELETE FROM reminders WHERE user_id=$1 AND id=$2 AND revision=$3 RETURNING id`, userID, id, in.Revision).Scan(&deletedID)
	if errors.Is(err, sql.ErrNoRows) {
		_ = tx.Rollback()
		a.reminderChangeConflict(w, r, s, id)
		return
	}
	if err != nil {
		fail(w, 500, "Không thể xóa lời nhắc.")
		return
	}
	result, err := tx.ExecContext(r.Context(), `UPDATE reminder_requests SET fingerprint=NULL WHERE user_id=$1 AND reminder_id=$2`, userID, deletedID)
	if err != nil {
		fail(w, 500, "Không thể xóa lời nhắc.")
		return
	}
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		fail(w, 500, "Không thể xóa lời nhắc.")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "Không thể xác nhận lời nhắc đã xóa. Hãy tải lại.")
		return
	}
	response(w, 200, map[string]bool{"deleted": true})
}
