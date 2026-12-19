package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5/pgconn"
)

func verifier(issuer, keys, audience string) *oidc.IDTokenVerifier {
	return oidc.NewVerifier(issuer, oidc.NewRemoteKeySet(context.Background(), keys), &oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.RS256}})
}

var browserVerifiers = map[string]*oidc.IDTokenVerifier{
	"apple":  verifier("https://appleid.apple.com", "https://appleid.apple.com/auth/keys", "cloud.financialsteward.web"),
	"google": verifier("https://accounts.google.com", "https://www.googleapis.com/oauth2/v3/certs", "592917972162-tvdjgdio1iebqag3u5clpi4uuea6su27.apps.googleusercontent.com"),
}

var socialVerifiers = map[string]*oidc.IDTokenVerifier{
	"apple":  verifier("https://appleid.apple.com", "https://appleid.apple.com/auth/keys", "cloud.financialsteward.app"),
	"google": verifier("https://accounts.google.com", "https://www.googleapis.com/oauth2/v3/certs", "592917972162-68otchoq1163kskcaq9405b58lm999tq.apps.googleusercontent.com"),
}

type socialInput struct {
	Device   string `json:"device"`
	Provider string `json:"provider"`
	Token    string `json:"idToken"`
}

func (a *server) verifyIdentity(w http.ResponseWriter, r *http.Request, in socialInput) (string, string, bool) {
	v := socialVerifiers[in.Provider]
	if in.Device != "iOS" {
		v = browserVerifiers[in.Provider]
	}
	if v == nil || len(in.Token) > 16384 || strings.Count(in.Token, ".") != 2 {
		fail(w, 400, "Thông tin đăng nhập không hợp lệ.")
		return "", "", false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	token, err := v.Verify(ctx, in.Token)
	var claims struct {
		Email    string `json:"email"`
		Verified any    `json:"email_verified"`
	}
	if err != nil || token.Subject == "" || len(token.Subject) > 255 || len(token.Audience) != 1 || time.Since(token.IssuedAt) > 5*time.Minute || time.Until(token.IssuedAt) > time.Minute || token.Claims(&claims) != nil {
		fail(w, 403, "Không xác thực được tài khoản. Vui lòng đăng nhập lại.")
		return "", "", false
	}
	// Consume once, including across account deletion and server restarts.
	_, err = a.db.ExecContext(ctx, "DELETE FROM used_id_tokens WHERE expires_at<now()")
	if err == nil {
		var result sql.Result
		result, err = a.db.ExecContext(ctx, "INSERT INTO used_id_tokens VALUES($1,$2) ON CONFLICT DO NOTHING", oauthHash(in.Token[:strings.LastIndexByte(in.Token, '.')]), token.Expiry)
		if err == nil {
			n, e := result.RowsAffected()
			if e == nil && n == 1 {
				email := ""
				if claims.Verified == true || claims.Verified == "true" {
					email = normalizedEmail(claims.Email)
				}
				return token.Subject, email, true
			}
		}
	}
	fail(w, 403, "Phiên xác thực không còn hiệu lực. Vui lòng thử lại.")
	return "", "", false
}

func (a *server) social(w http.ResponseWriter, r *http.Request) {
	web, ok := a.webAuthMode(w, r)
	if !ok {
		return
	}
	var in socialInput
	if !decode(w, r, &in) {
		return
	}
	if (web && in.Device != "") || (!web && in.Device != "iOS" && in.Device != "Android") {
		fail(w, 400, "Thiết bị không hợp lệ.")
		return
	}
	// Limit verification work before trusting any claims. Only fresh, verified
	// identities count against a provider account, including across devices.
	if !a.checkAttempts(w, r, "", peerBucket(r)) {
		return
	}
	sub, email, ok := a.verifyIdentity(w, r, in)
	if !ok || !a.checkAttempts(w, r, oauthHash("social:"+in.Provider+":"+sub), "") {
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500, "Không thể đăng nhập.")
		return
	}
	defer tx.Rollback()
	var u user
	err = tx.QueryRowContext(ctx, "SELECT id,email FROM users WHERE provider=$1 AND subject=$2 FOR UPDATE", in.Provider, sub).Scan(&u.ID, &u.Email)
	if err == sql.ErrNoRows {
		if !validEmail(email) {
			fail(w, 400, "Cần email đã xác minh để tạo tài khoản.")
			return
		}
		u.ID, err = id()
		u.Email = email
		if err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO users(id,email,password_hash,provider,subject) VALUES($1,$2,'!',$3,$4)", u.ID, email, in.Provider, sub)
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23505" {
				fail(w, 409, "Email đã có tài khoản. Hãy đăng nhập bằng phương thức ban đầu.")
				return
			}
			if err == nil {
				initial, _ := json.Marshal(finance.Empty())
				_, err = tx.ExecContext(ctx, "INSERT INTO financial_states(user_id,revision,data) VALUES($1,0,$2)", u.ID, initial)
			}
		}
	}
	if err != nil {
		fail(w, 500, "Không thể mở tài khoản.")
		return
	}
	auth, err := createSession(ctx, tx, u, web, in.Device)
	if err != nil || tx.Commit() != nil {
		fail(w, 500, "Không thể tạo phiên đăng nhập.")
		return
	}
	a.authReply(w, 200, auth, web)
}

// Apple posts the Android browser result here. Only the signed token and
// correlation fields go back to the fixed package, never a supplied URL.
func appleAndroid(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	if r.Header.Get("Origin") != "https://appleid.apple.com" || r.ParseForm() != nil || len(r.PostForm.Get("state")) != 43 {
		fail(w, 400, "Phản hồi Apple không hợp lệ.")
		return
	}
	values := url.Values{}
	for _, key := range []string{"code", "id_token", "state", "error"} {
		if value := r.PostForm.Get(key); value != "" {
			values.Set(key, value)
		}
	}
	w.Header().Set("Location", "intent://callback?"+values.Encode()+"#Intent;package=cloud.financialsteward.app;scheme=signinwithapple;end")
	w.WriteHeader(http.StatusSeeOther)
}
