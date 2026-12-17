package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"time"
)

// Keep the session key stable across rotations for push devices and signed AI proposals.
const bearerSessionSQL = `SELECT u.id,u.email,s.token_hash FROM sessions s JOIN users u ON u.id=s.user_id
 WHERE s.expires_at>now() AND ((s.access_hash IS NULL AND s.token_hash=$1)
 OR (s.access_hash=$1 AND s.access_expires_at>now()))`

func createSession(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, u user, web bool, device string) (authResponse, error) {
	raw, hash, err := token()
	if err != nil {
		return authResponse{}, err
	}
	auth := authResponse{Token: raw, User: u}
	if device == "" {
		if web {
			hash = webTokenHash(raw)
		}
		_, err = db.ExecContext(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES ($1,$2,now()+interval '30 days')", hash, u.ID)
		return auth, err
	}
	deviceID, err := id()
	if err != nil {
		return authResponse{}, err
	}
	refresh, rh, err := token()
	if err != nil {
		return authResponse{}, err
	}
	auth.Refresh = refresh
	auth.ExpiresIn = 900
	_, err = db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at,access_hash,access_expires_at,refresh_hash,device,device_id)
 VALUES ($1,$2,now()+interval '90 days',$3,now()+interval '15 minutes',$4,$5,$6)`, "mobile:"+deviceID, u.ID, hash, rh, device, deviceID)
	return auth, err
}

func (a *server) refreshMobile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Refresh string `json:"refreshToken"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Refresh) != 43 || r.Header.Get(webAuthHeader) != "" || r.Header.Get("Authorization") != "" {
		fail(w, 400, "Yêu cầu gia hạn không hợp lệ.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	old := sha256.Sum256([]byte(in.Refresh))
	access, ah, err := token()
	if err != nil {
		fail(w, 500, "Không thể gia hạn.")
		return
	}
	refresh, rh, err := token()
	if err != nil {
		fail(w, 500, "Không thể gia hạn.")
		return
	}
	var u user
	err = a.db.QueryRowContext(ctx, `UPDATE sessions s SET access_hash=$2,refresh_hash=$3,
 access_expires_at=now()+interval '15 minutes',expires_at=now()+interval '90 days'
 FROM users u WHERE u.id=s.user_id AND s.refresh_hash=$1 AND s.expires_at>now()
 RETURNING u.id,u.email`, hex.EncodeToString(old[:]), ah, rh).Scan(&u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 401, "Phiên đăng nhập đã hết hạn.")
		return
	}
	if err != nil {
		fail(w, 503, "Không thể gia hạn phiên.")
		return
	}
	response(w, 200, authResponse{Token: access, Refresh: refresh, ExpiresIn: 900, User: u})
}

func (a *server) mobileDevices(w http.ResponseWriter, r *http.Request, s session) {
	rows, err := a.db.QueryContext(r.Context(), `SELECT device_id,device,created_at,token_hash=$2 FROM sessions
 WHERE user_id=$1 AND device_id IS NOT NULL AND expires_at>now() ORDER BY created_at DESC`, s.user.ID, s.hash)
	if err != nil {
		fail(w, 503, "Không thể tải thiết bị.")
		return
	}
	defer rows.Close()
	devices := []map[string]any{}
	for rows.Next() {
		var device, id string
		var created time.Time
		var current bool
		if err := rows.Scan(&id, &device, &created, &current); err != nil {
			fail(w, 503, "Không thể đọc thiết bị.")
			return
		}
		devices = append(devices, map[string]any{"id": id, "device": device, "createdAt": created, "current": current})
	}
	if rows.Err() != nil {
		fail(w, 503, "Không thể tải thiết bị.")
		return
	}
	response(w, 200, map[string]any{"devices": devices})
}

func (a *server) revokeMobile(w http.ResponseWriter, r *http.Request, s session) {
	device := r.PathValue("id")
	if !validReminderUUID(device) {
		fail(w, 400, "Mã thiết bị không hợp lệ.")
		return
	}
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=$1 AND device_id=$2 AND token_hash<>$3`, s.user.ID, device, s.hash)
	if err != nil {
		fail(w, 503, "Không thể đăng xuất thiết bị.")
		return
	}
	if count, _ := result.RowsAffected(); count != 1 {
		fail(w, 404, "Không tìm thấy phiên khác.")
		return
	}
	response(w, 200, map[string]bool{"ok": true})
}
