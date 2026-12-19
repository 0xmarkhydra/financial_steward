package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func configuredMail() func(string, string, bool) error {
	host, from := os.Getenv("SMTP_HOST"), os.Getenv("SMTP_FROM")
	login, password := os.Getenv("SMTP_USER"), os.Getenv("SMTP_PASSWORD")
	if host == "" || !validEmail(from) || login == "" || password == "" {
		return nil
	}
	return func(to, code string, reset bool) error {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", net.JoinHostPort(host, "465"), &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return err
		}
		defer conn.Close()
		if err = conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		c, err := smtp.NewClient(conn, host)
		if err != nil {
			return err
		}
		if err = c.Auth(smtp.PlainAuth("", login, password, host)); err != nil {
			return err
		}
		if err = c.Mail(from); err != nil {
			return err
		}
		if err = c.Rcpt(to); err != nil {
			return err
		}
		body, err := c.Data()
		if err != nil {
			return err
		}
		action := "xác minh email"
		if reset {
			action = "đặt lại mật khẩu"
		}
		subject := mime.QEncoding.Encode("utf-8", "Cú Quản Gia Thu Chi · Mã "+action)
		if _, err = fmt.Fprintf(body, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\nMã %s của bạn (hiệu lực 10 phút):\r\n\r\n%s\r\n\r\nChỉ nhập mã trong Cú. Không chia sẻ mã với bất kỳ ai. Nếu bạn không yêu cầu, hãy bỏ qua thư này.\r\n", from, to, subject, action, code); err != nil {
			return err
		}
		return body.Close()
	}
}

// An authenticated session verifies its own mailbox. Recovery can only target
// an already verified password account. Never accept the purpose from JSON.
func (a *server) emailCode(w http.ResponseWriter, r *http.Request, owner user) {
	reset := owner.ID == ""
	var in struct{ Email, Code, NewPassword string }
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if _, ok := a.webAuthMode(w, r); !ok || !decode(w, r, &in) {
		return
	}
	if a.sendCode == nil {
		fail(w, 503, "Gửi mã qua email chưa khả dụng.")
		return
	}
	email := normalizedEmail(in.Email)
	if !reset {
		email = owner.Email
	}
	if !validEmail(email) {
		fail(w, 400, "Email không hợp lệ.")
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	request := in.Code == "" && in.NewPassword == ""
	if !a.throttle(w, r, fmt.Sprintf("email:%t:%t:%s", request, reset, email)) {
		return
	}
	if !request && reset && (len(in.NewPassword) < 12 || len(in.NewPassword) > 72) {
		fail(w, 400, "Mật khẩu mới cần 12–72 byte.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	tx, err := a.db.BeginTx(ctx, nil)
	unavailable := func() { fail(w, 503, "Chưa thể xử lý mã. Hãy thử lại sau.") }
	invalid := func() { fail(w, 400, "Mã không đúng hoặc đã hết hạn.") }
	if err != nil {
		unavailable()
		return
	}
	defer tx.Rollback()
	var uid, hash string
	err = tx.QueryRowContext(ctx, `SELECT id,password_hash FROM users WHERE email=$1 AND provider IS NULL
 AND (email_verified_at IS NOT NULL)=$2 AND ($2 OR id::text=$3) FOR UPDATE`, email, reset, owner.ID).Scan(&uid, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		unavailable()
		return
	}
	if request {
		if err == nil {
			raw := make([]byte, 16)
			if _, err = rand.Read(raw); err != nil {
				unavailable()
				return
			}
			code := "cu-" + hex.EncodeToString(raw)
			result, err := tx.ExecContext(ctx, `INSERT INTO email_codes(user_id,digest) VALUES($1,$2)
     ON CONFLICT(user_id) DO UPDATE SET digest=excluded.digest,issued_at=now(),failures=0
     WHERE email_codes.issued_at <= now()-interval '1 minute'`, uid, oauthHash(fmt.Sprintf("%t:%s", reset, code)))
			if err != nil || tx.Commit() != nil {
				unavailable()
				return
			}
			if n, _ := result.RowsAffected(); n == 1 {
				go func() {
					if a.sendCode(email, code, reset) != nil {
						log.Print("email code delivery failed")
					}
				}()
			}
		}
		response(w, 202, map[string]bool{"accepted": true})
		return
	}
	if err != nil {
		invalid()
		return
	}
	var digest string
	err = tx.QueryRowContext(ctx, `SELECT digest FROM email_codes WHERE user_id=$1 AND failures<5 AND issued_at>clock_timestamp()-interval '10 minutes' FOR UPDATE`, uid).Scan(&digest)
	if errors.Is(err, sql.ErrNoRows) {
		invalid()
		return
	}
	if err != nil {
		unavailable()
		return
	}
	if subtle.ConstantTimeCompare([]byte(digest), []byte(oauthHash(fmt.Sprintf("%t:%s", reset, in.Code)))) != 1 {
		if _, err = tx.ExecContext(ctx, "UPDATE email_codes SET failures=failures+1 WHERE user_id=$1", uid); err != nil || tx.Commit() != nil {
			unavailable()
			return
		}
		invalid()
		return
	}
	if reset {
		if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.NewPassword)) == nil {
			fail(w, 400, "Chọn mật khẩu khác mật khẩu cũ.")
			return
		}
		err = rotatePassword(ctx, tx, uid, in.NewPassword)
	} else {
		if _, err = tx.ExecContext(ctx, "DELETE FROM email_codes WHERE user_id=$1", uid); err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE users SET email_verified_at=now() WHERE id=$1", uid)
		}
	}
	if err != nil || tx.Commit() != nil {
		unavailable()
		return
	}
	response(w, 200, map[string]bool{"ok": true})
}
