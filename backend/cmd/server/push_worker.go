package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type pushService struct {
	environment string
	client      *http.Client
	signer      apnsTokenCache
}

func configuredPush() (*pushService, error) {
	env := os.Getenv("CU_APNS_ENVIRONMENT")
	if env == "" {
		return nil, nil
	}
	if env != "sandbox" && env != "production" {
		return nil, errors.New("invalid CU_APNS_ENVIRONMENT")
	}
	block, rest := pem.Decode([]byte(os.Getenv("CU_APNS_PRIVATE_KEY")))
	if block == nil || block.Type != "PRIVATE KEY" || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, errors.New("invalid APNs private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := parsed.(*ecdsa.PrivateKey)
	if err != nil || !ok {
		return nil, errors.New("invalid APNs signing key")
	}
	p := &pushService{environment: env, client: newAPNSClient(nil), signer: apnsTokenCache{
		key: key, keyID: os.Getenv("CU_APNS_KEY_ID"), teamID: os.Getenv("CU_APNS_TEAM_ID")}}
	if _, err := p.signer.token(time.Now()); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *pushService) run(ctx context.Context, db *sql.DB) {
	defer p.client.CloseIdleConnections()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			batch, cancel := context.WithTimeout(ctx, 25*time.Second)
			err := p.drain(batch, db)
			cancel()
			if err != nil && ctx.Err() == nil {
				log.Print("APNs: reminder dispatch failed")
			}
		}
	}
}

// One sender per replica. Never start a second send for an ambiguous result.
func (p *pushService) drain(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `DELETE FROM push_challenges WHERE issued_at < now()-interval '5 minutes'`); err != nil {
		return err
	}
	if err := enqueueDuePushes(ctx, db, p.environment); err != nil {
		return err
	}
	if err := p.pushNotes(ctx, db); err != nil {
		return err
	}
	for i := 0; i < 100; i++ {
		if until, ok := ctx.Deadline(); ok && time.Until(until) < 12*time.Second {
			return ctx.Err()
		}
		claim, err := claimDuePush(ctx, db, p.environment)
		if err != nil || claim == nil {
			return err
		}
		auth, err := p.signer.token(time.Now())
		if err != nil {
			return err
		}
		if err := sendClaim(ctx, db, p.client, auth, claim); err != nil {
			return err
		}
	}
	return nil
}

// pushNotes tells the owner that Cú wrote. The lock screen shows no amounts.
// A note is claimed before sending, so it is announced at most once.
func (p *pushService) pushNotes(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, `WITH fresh AS (
			UPDATE agent_notes SET pushed_at=now() WHERE id IN (
				SELECT id FROM agent_notes WHERE pushed_at IS NULL AND created_at>now()-interval '10 minutes'
				ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 5)
			RETURNING user_id)
		SELECT DISTINCT d.token FROM fresh f JOIN users u ON u.id=f.user_id AND u.proactive
		JOIN push_devices d ON d.user_id=f.user_id AND d.remote_since IS NOT NULL AND d.environment=$1
		JOIN sessions s ON s.token_hash=d.session_hash AND s.user_id=d.user_id AND s.expires_at>now()`, p.environment)
	if err != nil {
		return err
	}
	var devices []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return err
		}
		devices = append(devices, d)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil || len(devices) == 0 {
		return err
	}
	auth, err := p.signer.token(time.Now())
	if err != nil {
		return err
	}
	for _, d := range devices {
		if _, err := postAPNS(ctx, p.client, p.environment, d, auth, "", "Cú vừa soát sổ và có tin cho bạn."); err != nil {
			log.Print("APNs: note not delivered")
		}
	}
	return nil
}

func (a *server) remotePush(w http.ResponseWriter, r *http.Request, s session) {
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 503, "Chưa kết nối được máy chủ.")
		return
	}
	defer tx.Rollback()
	var valid int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM sessions WHERE token_hash=$1 AND user_id=$2 AND device='iOS'
   AND expires_at>now() AND access_expires_at>now() FOR UPDATE`, s.hash, s.user.ID).Scan(&valid)
	if err != nil {
		fail(w, 403, "Cần phiên iPhone đang đăng nhập.")
		return
	}
	if r.Method == http.MethodGet {
		var enabled bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM push_devices WHERE session_hash=$1 AND user_id=$2 AND remote_since IS NOT NULL)`, s.hash, s.user.ID).Scan(&enabled); err != nil {
			fail(w, 503, "Không thể kiểm tra đăng ký.")
			return
		}
		response(w, 200, map[string]bool{"enabled": enabled, "available": a.push != nil})
		return
	}
	if r.Method == http.MethodDelete {
		_, err := tx.ExecContext(ctx, `WITH pending AS (UPDATE push_challenges SET proof_hash='' WHERE session_hash=$1),
    revoked AS (DELETE FROM push_recovery WHERE session_hash=$1)
    DELETE FROM push_devices WHERE session_hash=$1 AND user_id=$2 AND remote_since IS NOT NULL`, s.hash, s.user.ID)
		if err != nil || tx.Commit() != nil {
			fail(w, 503, "Chưa tắt được thông báo từ máy chủ.")
			return
		}
		response(w, 200, map[string]bool{"enabled": false})
		return
	}
	if a.push == nil {
		fail(w, 503, "Chưa bật thông báo từ máy chủ.")
		return
	}
	var in struct {
		Token         string `json:"token"`
		Environment   string `json:"environment"`
		Proof         string `json:"proof"`
		LocalDisabled bool   `json:"localDisabled"`
		Renew         bool   `json:"renew"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Token = strings.ToLower(in.Token)
	if _, err := hex.DecodeString(in.Token); err != nil || len(in.Token) < 32 || len(in.Token) > 512 || in.Environment != a.push.environment {
		fail(w, 400, "Thiết bị không hợp lệ.")
		return
	}
	if in.Renew {
		var current, allowed bool
		err = tx.QueryRowContext(ctx, `SELECT
			EXISTS(SELECT 1 FROM push_devices WHERE session_hash=$1 AND remote_since IS NOT NULL AND token=$2 AND environment=$3),
			EXISTS(SELECT 1 FROM push_devices WHERE session_hash=$1 AND remote_since IS NOT NULL)
			OR EXISTS(SELECT 1 FROM push_recovery WHERE session_hash=$1)`, s.hash, in.Token, in.Environment).Scan(&current, &allowed)
		if err != nil {
			fail(w, 503, "Chưa kiểm tra được thiết bị.")
			return
		}
		if !allowed {
			fail(w, 409, "Thông báo đã ngắt. Hãy chọn lại nguồn nhắc trên iPhone.")
			return
		}
		if current && in.Proof == "" {
			response(w, 200, map[string]bool{"enabled": true})
			return
		}
	}
	if in.Proof == "" {
		proof, hash, err := token()
		if err != nil {
			fail(w, 503, "Chưa thể xác minh.")
			return
		}
		// Serialize per destination as well as per session to bound silent requests.
		if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, in.Token); err != nil {
			fail(w, 503, "Thử lại sau.")
			return
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO push_challenges(session_hash,token,environment,proof_hash)
   SELECT $1,$2,$3,$4 WHERE NOT EXISTS (SELECT 1 FROM push_challenges WHERE
    (session_hash=$1 OR (token=$2 AND environment=$3)) AND issued_at>now()-interval '1 minute')
    ON CONFLICT(session_hash) DO UPDATE SET token=$2,environment=$3,proof_hash=$4,issued_at=clock_timestamp()`, s.hash, in.Token, in.Environment, hash)
		if err != nil {
			fail(w, 503, "Thử lại sau.")
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			fail(w, 429, "Hãy thử lại sau một phút.")
			return
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM push_challenges WHERE token=$1 AND environment=$2 AND session_hash<>$3`, in.Token, in.Environment, s.hash); err != nil || tx.Commit() != nil {
			fail(w, 503, "Thử lại sau.")
			return
		}
		auth, err := a.push.signer.token(time.Now())
		if err != nil {
			fail(w, 503, "Chưa thể xác minh.")
			return
		}
		status, err := postAPNS(ctx, a.push.client, in.Environment, in.Token, auth, proof, "")
		if err != nil || status != 200 {
			fail(w, 502, "Chưa gửi được yêu cầu xác minh.")
			return
		}
		response(w, 202, map[string]bool{"pending": true})
		return
	}
	if !in.LocalDisabled || len(in.Proof) != 43 {
		fail(w, 400, "Cần xác minh và tắt lịch cục bộ trước.")
		return
	}
	err = tx.QueryRowContext(ctx, `UPDATE push_challenges SET proof_hash='' WHERE session_hash=$1 AND token=$2 AND environment=$3
    AND issued_at>clock_timestamp()-interval '5 minutes'
    AND proof_hash=encode(sha256(convert_to($4::text,'UTF8')),'hex') RETURNING 1`, s.hash, in.Token, in.Environment, in.Proof).Scan(&valid)
	if err != nil {
		fail(w, 409, "Xác minh không hợp lệ hoặc đã hết hạn.")
		return
	}
	_, err = tx.ExecContext(ctx, `WITH restored AS (DELETE FROM push_recovery WHERE session_hash=$1)
		DELETE FROM push_devices WHERE session_hash=$1 OR (token=$2 AND environment=$3)`, s.hash, in.Token, in.Environment)
	if err == nil {
		_, err = tx.ExecContext(ctx, `INSERT INTO push_devices(session_hash,token,environment,user_id,remote_since)
   VALUES($1,$2,$3,$4,clock_timestamp())`, s.hash, in.Token, in.Environment, s.user.ID)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "Chưa thể bật thông báo từ máy chủ.")
		return
	}
	response(w, 200, map[string]bool{"enabled": true})
}
