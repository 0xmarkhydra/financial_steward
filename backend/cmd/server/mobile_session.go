package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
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
			device = "Web"
		}
		_, err = db.ExecContext(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at,device_id,device) VALUES ($1,$2,now()+interval '30 days',gen_random_uuid(),NULLIF($3,''))", hash, u.ID, device)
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
		Retry   string `json:"retryKey"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Refresh) != 43 || (in.Retry != "" && !validReminderUUID(in.Retry)) || r.Header.Get(webAuthHeader) != "" || r.Header.Get("Authorization") != "" {
		fail(w, 400, "Yêu cầu gia hạn không hợp lệ.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	nonce, _, err := token()
	if err != nil {
		fail(w, 500, "Không thể gia hạn.")
		return
	}
	// A lost response may be retried with the original per-request secret for 45s.
	// Reproduce the same pair without persisting either plaintext credential.
	pair := in.Refresh + in.Retry
	derive := func(kind string) string {
		mac := hmac.New(sha256.New, []byte(pair))
		mac.Write([]byte(kind + ":" + nonce))
		return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	}
	access, refresh := derive("access"), derive("refresh")
	var u user
	var retryHash *string
	if in.Retry != "" {
		h := oauthHash("retry:" + pair)
		retryHash = &h
	}
	err = a.db.QueryRowContext(ctx, `UPDATE sessions s SET access_hash=$2,refresh_hash=$3,
 retry_hash=$4,retry_nonce=$5,
 access_expires_at=now()+interval '15 minutes',expires_at=now()+interval '90 days'
 FROM users u WHERE u.id=s.user_id AND s.refresh_hash=$1 AND s.expires_at>now()
 RETURNING u.id,u.email`, oauthHash(in.Refresh), oauthHash(access), oauthHash(refresh), retryHash, nonce).Scan(&u.ID, &u.Email)
	if errors.Is(err, sql.ErrNoRows) && in.Retry != "" {
		err = a.db.QueryRowContext(ctx, `SELECT u.id,u.email,s.retry_nonce FROM sessions s JOIN users u ON u.id=s.user_id
			WHERE s.retry_hash=$1 AND s.expires_at>now() AND s.access_expires_at>now()+interval '15 minutes'-interval '45 seconds'`, oauthHash("retry:"+pair)).Scan(&u.ID, &u.Email, &nonce)
		if err == nil {
			access, refresh = derive("access"), derive("refresh")
		}
	}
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
	rows, err := a.db.QueryContext(r.Context(), `SELECT device_id,coalesce(device,'Phiên cũ'),created_at,expires_at,token_hash=$2 FROM sessions
 WHERE user_id=$1 AND device_id IS NOT NULL AND expires_at>now()
 AND ($3 OR refresh_hash IS NOT NULL) ORDER BY created_at DESC`, s.user.ID, s.hash, r.URL.Query().Get("all") == "1")
	if err != nil {
		fail(w, 503, "Không thể tải thiết bị.")
		return
	}
	defer rows.Close()
	devices := []map[string]any{}
	for rows.Next() {
		var device, id string
		var created, expires time.Time
		var current bool
		if err := rows.Scan(&id, &device, &created, &expires, &current); err != nil {
			fail(w, 503, "Không thể đọc thiết bị.")
			return
		}
		devices = append(devices, map[string]any{"id": id, "device": device, "createdAt": created, "expiresAt": expires, "current": current})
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
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM sessions WHERE user_id=$1 AND device_id=$2 AND token_hash<>$3 AND expires_at>now()`, s.user.ID, device, s.hash)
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
