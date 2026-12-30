package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"os"
	"reflect"
	"strconv"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
)

//go:embed migrations/*.sql
var migrations embed.FS

type server struct {
	sendCode   func(string, string, bool) error
	push       *pushService
	db         *sql.DB
	aiKey      string
	astraKey   string
	aiModel    string
	aiEndpoint string
	aiClient   *http.Client
	origins    map[string]bool
	production bool
}
type user struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}
type authInput struct {
	Device   string `json:"device"`
	Email    string `json:"email"`
	Password string `json:"password"`
}
type authResponse struct {
	Refresh   string `json:"refreshToken,omitempty"`
	ExpiresIn int    `json:"expiresIn,omitempty"`
	Token     string `json:"token"`
	User      user   `json:"user"`
}
type stateResponse struct {
	Defaults []categoryGroup `json:"defaults"`
	Revision int64           `json:"revision"`
	Data     finance.Data    `json:"data"`
}
type photoExpense struct {
	ID       string  `json:"id"`
	Amount   float64 `json:"amount"`
	Date     string  `json:"date"`
	Category string  `json:"category"`
}

type stateInput struct {
	PhotoExpenses []photoExpense  `json:"photoExpenses,omitempty"`
	Owner         string          `json:"owner,omitempty"`
	Revision      int64           `json:"revision"`
	Data          json.RawMessage `json:"data,omitempty"`
}

func main() {
	if err := run(""); err != nil {
		log.Fatal(err)
	}
}
func run(host string) error {
	env := getenv("APP_ENV", "development")
	production := env == "production"
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	if production && strings.Contains(strings.ToLower(dbURL), "sslmode=disable") {
		return errors.New("disable SSL is not allowed for database in production")
	}
	origins := map[string]bool{}
	for _, v := range strings.Split(os.Getenv("CORS_ORIGINS"), ",") {
		if v = strings.TrimSpace(v); v != "" {
			origins[v] = true
		}
	}
	if production && len(origins) == 0 {
		return errors.New("configure CORS_ORIGINS in production")
	}
	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(15)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		return fmt.Errorf("database connection failed: %w", err)
	}
	if err = migrate(ctx, db); err != nil {
		return err
	}
	a := &server{db: db, origins: origins, production: production}
	a.configureAI()
	a.sendCode = configuredMail()
	a.push, err = configuredPush()
	if err != nil {
		return err
	}
	if a.push != nil {
		worker, stop := context.WithCancel(context.Background())
		defer stop()
		go a.push.run(worker, db)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		response(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/auth/register", a.register)
	mux.HandleFunc("POST /api/v1/auth/apple/android", appleAndroid)
	mux.HandleFunc("POST /api/v1/auth/social", a.social)
	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/refresh", a.refreshMobile)
	mux.HandleFunc("GET /api/v1/auth/devices", a.withAuth(a.mobileDevices))
	mux.HandleFunc("DELETE /api/v1/auth/devices/{id}", a.withAuth(a.revokeMobile))
	mux.HandleFunc("GET /api/v1/auth/email-status", func(w http.ResponseWriter, r *http.Request) {
		response(w, 200, map[string]bool{"emailEnabled": a.sendCode != nil})
	})
	mux.HandleFunc("POST /api/v1/auth/verify-email", a.withAuth(func(w http.ResponseWriter, r *http.Request, s session) {
		a.emailCode(w, r, s.user)
	}))
	mux.HandleFunc("POST /api/v1/auth/reset-password", func(w http.ResponseWriter, r *http.Request) {
		a.emailCode(w, r, user{})
	})
	mux.HandleFunc("POST /api/v1/auth/password", a.withAuth(a.changePassword))
	mux.HandleFunc("POST /api/v1/auth/logout", a.withAuth(a.logout))
	mux.HandleFunc("GET /api/v1/me", a.withAuth(a.me))
	mux.HandleFunc("GET /api/v1/push/remote", a.withAuth(a.remotePush))
	mux.HandleFunc("POST /api/v1/push/remote", a.withAuth(a.remotePush))
	mux.HandleFunc("DELETE /api/v1/push/remote", a.withAuth(a.remotePush))
	mux.HandleFunc("POST /api/v1/push/devices", a.withAuth(a.registerPushDevice))
	mux.HandleFunc("DELETE /api/v1/push/devices", a.withAuth(a.registerPushDevice))
	mux.HandleFunc("DELETE /api/v1/account", a.withAuth(a.deleteAccount))
	mux.HandleFunc("GET /api/v1/state", a.withAuth(a.getState))
	mux.HandleFunc("GET /api/v1/feedback", a.agentFeedback)
	mux.HandleFunc("GET /api/v1/shared/{token}", a.sharedChat)
	mux.HandleFunc("GET /api/v1/ai/shares", a.withAuth(a.chatShares))
	mux.HandleFunc("POST /api/v1/ai/shares", a.withAuth(a.chatShares))
	mux.HandleFunc("DELETE /api/v1/ai/shares/{id}", a.withAuth(a.chatShares))
	mux.HandleFunc("GET /api/v1/ai/chats", a.withAuth(a.inCurrency(a.chats)))
	mux.HandleFunc("POST /api/v1/ai/chats", a.withAuth(a.inCurrency(a.noteChat)))
	mux.HandleFunc("GET /api/v1/ai/chats/{id}", a.withAuth(a.inCurrency(a.chats)))
	mux.HandleFunc("DELETE /api/v1/ai/chats/{id}", a.withAuth(a.chats))
	mux.HandleFunc("POST /api/v1/ai/receipt-turn", a.withAuth(a.inCurrency(a.receiptCommand)))
	mux.HandleFunc("POST /api/v1/ai/confirm", a.withAuth(a.inCurrency(a.confirmAIAction)))
	mux.HandleFunc("GET /api/v1/ai/provider", func(w http.ResponseWriter, r *http.Request) { a.showAIProvider(w, r, session{}) })
	mux.HandleFunc("POST /api/v1/ai/chat", a.withAuth(a.inCurrency(a.aiReminderProposal)))
	mux.HandleFunc("POST /api/v1/ai/reminder-proposal", a.withAuth(a.inCurrency(a.aiReminderProposal)))
	mux.HandleFunc("GET /api/v1/reminders", a.withAuth(a.listReminders))
	mux.HandleFunc("GET /api/v1/reminders/notification-snapshot", a.withAuth(a.reminderNotificationSnapshot))
	mux.HandleFunc("POST /api/v1/reminders", a.withAuth(a.createReminder))
	mux.HandleFunc("GET /api/v1/reminders/{id}", a.withAuth(a.getReminder))
	mux.HandleFunc("PUT /api/v1/reminders/{id}", a.withAuth(a.updateReminder))
	mux.HandleFunc("DELETE /api/v1/reminders/{id}", a.withAuth(a.deleteReminder))
	mux.HandleFunc("GET /api/v1/proactive", a.withAuth(a.proactiveSetting))
	mux.HandleFunc("PUT /api/v1/proactive", a.withAuth(a.proactiveSetting))
	mux.HandleFunc("GET /api/v1/journal", a.withAuth(a.inCurrency(a.getJournal)))
	mux.HandleFunc("GET /api/v1/mcp/status", a.withAuth(a.mcpOAuthStatus))
	mux.HandleFunc("POST /api/v1/mcp/revoke", a.withAuth(a.revokeMCPAccess))
	mux.HandleFunc("POST /mcp", a.mcpWithAuth(a.mcp))
	mux.HandleFunc("GET /mcp", a.mcpWithAuth(a.mcp))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", a.protectedMetadata)
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/mcp", a.protectedMetadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", a.authServerMetadata)
	mux.HandleFunc("POST /oauth/register", a.oauthRegister)
	mux.HandleFunc("GET /oauth/authorize", a.oauthAuthorize)
	mux.HandleFunc("POST /oauth/authorize", a.oauthAuthorize)
	mux.HandleFunc("POST /oauth/token", a.oauthToken)
	mux.HandleFunc("PUT /api/v1/state", a.withAuth(a.inCurrency(a.putState)))
	mux.HandleFunc("GET /api/v1/backup", a.withAuth(a.exportBackup))
	mux.HandleFunc("POST /api/v1/backup", a.withAuth(a.importBackup))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fail(w, 404, "Không tìm thấy API.") })
	addr := host + ":" + getenv("PORT", "8080")
	log.Printf("Financial Steward API listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: a.middleware(mux), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	if getenv("FINANCE_BACKFILL", "1") == "1" {
		worker, stop := context.WithCancel(context.Background())
		defer stop()
		go a.backfillBooks(worker)
	}
	if getenv("CU_PROACTIVE", "1") == "1" {
		worker, stop := context.WithCancel(context.Background())
		defer stop()
		go a.runProactive(worker)
		go a.runSteward(worker)
	}
	return srv.ListenAndServe()
}
func migrate(ctx context.Context, db *sql.DB) error {
	for _, name := range []string{"001_init.sql", "002_journal.sql", "003_mcp_oauth.sql", "004_mcp_writes.sql", "005_reminders.sql", "006_push_devices.sql", "007_ai_quota.sql", "008_push_queue.sql", "009_push_claim.sql", "010_push_attempt.sql", "011_push_outcome.sql", "012_push_receipts.sql", "013_push_receipt_outcome.sql", "014_ai_chats.sql", "015_mobile_sessions.sql", "016_social.sql", "017_monthly_reminders.sql", "018_spending.sql", "019_refunds.sql", "020_spend_paths.sql", "021_ledger.sql", "022_statement_refs.sql", "023_push_occurrences.sql", "024_remote_push.sql", "025_push_recovery.sql", "026_email_codes.sql", "027_auth_limits.sql", "028_refresh_retry.sql", "029_ai_quota_day.sql", "030_session_ids.sql", "031_chat_shares.sql", "032_chat_turn.sql", "033_proactive.sql", "034_agent.sql"} {
		sqlBytes, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		// Keep the conditional key upgrade atomic, including its PL/pgSQL block.
		if name == "023_push_occurrences.sql" {
			if _, err = db.ExecContext(ctx, string(sqlBytes)); err != nil {
				return fmt.Errorf("migration %s failed: %w", name, err)
			}
			continue
		}
		// Statements are developer-owned static SQL, not user input.
		for _, statement := range strings.Split(string(sqlBytes), ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if _, err = db.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("migration %s failed: %w", name, err)
			}
		}
	}
	return nil
}
func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
func response(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, message string) {
	response(w, status, map[string]string{"error": message})
}
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		fail(w, 400, "Dữ liệu JSON không hợp lệ.")
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		fail(w, 400, "Yêu cầu chỉ được chứa một đối tượng JSON.")
		return false
	}
	return true
}
func id() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[:4], buf[4:6], buf[6:8], buf[8:10], buf[10:]), nil
}
func token() (string, string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)
	h := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(h[:]), nil
}
func validEmail(email string) bool {
	if len(email) > 254 || email == "" || strings.ContainsAny(email, " \t\n\r") {
		return false
	}
	a, e := mail.ParseAddress(email)
	return e == nil && strings.EqualFold(a.Address, email) && strings.Count(email, "@") == 1
}
func normalizedEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
func (a *server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		origin := r.Header.Get("Origin")
		if origin != "" {
			switch {
			case origin == "https://appleid.apple.com" && r.Method == http.MethodPost && r.URL.Path == "/api/v1/auth/apple/android":
			// Browser form POST only; no credentialed CORS.
			case a.origins[origin]:
				// Only configured first-party web origins receive CORS access.
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
				w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Steward-Web,X-Steward-Owner")
				if strings.HasPrefix(r.URL.Path, "/api/v1/") && strings.HasPrefix(origin, "https://") {
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
				w.Header().Set("Access-Control-Max-Age", "600")
				w.Header().Set("Vary", "Origin")
			case r.URL.Path == "/oauth/authorize" && r.Method == http.MethodGet:
				// OAuth opens as a top-level cross-site navigation from ChatGPT.
				// No CORS headers are emitted: scripts at that origin still cannot
				// fetch the consent page or protected API data.
			case r.URL.Path == "/oauth/authorize" && r.Method == http.MethodPost && origin == oauthOrigin():
				// Browser form submissions to the authorization server itself
				// carry its Origin, not the frontend's CORS_ORIGINS value.
				// This exception applies ONLY to the OAuth consent form.
			default:
				// Log bounded categories only; never log OAuth query strings or credentials.
				route := "other"
				switch r.URL.Path {
				case "/oauth/authorize", "/oauth/token", "/oauth/register", "/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-authorization-server":
					route = r.URL.Path
				}
				originKind := "untrusted"
				switch origin {
				case "null":
					originKind = "opaque"
				case "https://chatgpt.com":
					originKind = "chatgpt"
				case oauthOrigin():
					originKind = "api"
				}
				log.Printf("CORS rejected: route=%s origin_kind=%s", route, originKind)
				fail(w, http.StatusForbidden, "Nguồn truy cập không được cho phép.")
				return
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.URL.Path != "/healthz" && r.URL.Path != "/mcp" && !strings.HasPrefix(r.URL.Path, "/api/v1/") && !strings.HasPrefix(r.URL.Path, "/.well-known/oauth-") && !strings.HasPrefix(r.URL.Path, "/oauth/") {
			fail(w, 404, "Not found")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func peerBucket(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return oauthHash("ip:" + host)
}

func (a *server) throttle(w http.ResponseWriter, r *http.Request, email string) bool {
	return a.checkAttempts(w, r, oauthHash("account:"+normalizedEmail(email)), peerBucket(r))
}

func (a *server) checkAttempts(w http.ResponseWriter, r *http.Request, account, peer string) bool {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	wait, err := reserveAuthAttempt(ctx, a.db, account, peer)
	if err != nil {
		fail(w, 503, "Chưa thể kiểm tra giới hạn đăng nhập. Hãy thử lại sau.")
		return false
	}
	if wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		fail(w, 429, "Quá nhiều lần thử. Hãy thử lại sau.")
		return false
	}
	return true
}

// Lock both counters in the same order across replicas. A rejected attempt
// rolls back both increments and never extends the original window.
func reserveAuthAttempt(ctx context.Context, db *sql.DB, account, peer string) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var wait int
	err = tx.QueryRowContext(ctx, `
		WITH counted AS (
			INSERT INTO auth_limits AS a (bucket, attempts, expires_at)
			SELECT key, 1, now()+interval '15 minutes'
			FROM (VALUES ($1::text), ($2::text)) AS keys(key) WHERE key <> ''
			ON CONFLICT (bucket) DO UPDATE SET
				attempts = CASE WHEN a.expires_at <= now() THEN 1 ELSE a.attempts+1 END,
				expires_at = CASE WHEN a.expires_at <= now() THEN excluded.expires_at ELSE a.expires_at END
			RETURNING bucket, attempts, expires_at
		)
		SELECT coalesce(max(ceil(extract(epoch FROM expires_at-now()))),0)::int
		FROM counted WHERE attempts > CASE WHEN bucket=$1 THEN 12 ELSE 1000 END`,
		account, peer).Scan(&wait)
	if err != nil || wait > 0 {
		return wait, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	// Bound cleanup work and skip rows another login is updating.
	_, _ = db.ExecContext(ctx, `DELETE FROM auth_limits WHERE bucket IN (
		SELECT bucket FROM auth_limits WHERE expires_at <= now() ORDER BY expires_at LIMIT 32 FOR UPDATE SKIP LOCKED)`)
	return 0, nil
}

func (a *server) register(w http.ResponseWriter, r *http.Request) {
	web, ok := a.webAuthMode(w, r)
	if !ok {
		return
	}
	var in authInput
	if !decode(w, r, &in) {
		return
	}
	if in.Device != "" && (web || (in.Device != "iOS" && in.Device != "Android")) {
		fail(w, 400, "Thiết bị không hợp lệ.")
		return
	}
	in.Email = normalizedEmail(in.Email)
	if !a.throttle(w, r, in.Email) {
		return
	}
	if !validEmail(in.Email) || len(in.Password) < 12 || len([]byte(in.Password)) > 72 {
		fail(w, 400, "Email không hợp lệ hoặc mật khẩu cần 12–72 byte.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, 500, "Không thể tạo tài khoản.")
		return
	}
	userID, err := id()
	if err != nil {
		fail(w, 500, "Không thể tạo tài khoản.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 500, "Lỗi cơ sở dữ liệu.")
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO users(id,email,password_hash) VALUES($1,$2,$3)", userID, in.Email, string(hash)); err != nil {
		fail(w, 409, "Email này đã được sử dụng hoặc không thể đăng ký.")
		return
	}
	initial, _ := json.Marshal(finance.Empty())
	if _, err = tx.ExecContext(ctx, "INSERT INTO financial_states(user_id,revision,data) VALUES($1,0,$2)", userID, initial); err != nil {
		fail(w, 500, "Không thể khởi tạo dữ liệu.")
		return
	}
	auth, err := createSession(ctx, tx, user{ID: userID, Email: in.Email}, web, in.Device)
	if err != nil {
		fail(w, 500, "Không thể tạo phiên đăng nhập.")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "Không thể lưu tài khoản.")
		return
	}
	a.authReply(w, 201, auth, web)
}
func (a *server) login(w http.ResponseWriter, r *http.Request) {
	web, ok := a.webAuthMode(w, r)
	if !ok {
		return
	}
	var in authInput
	if !decode(w, r, &in) {
		return
	}
	if in.Device != "" && (web || (in.Device != "iOS" && in.Device != "Android")) {
		fail(w, 400, "Thiết bị không hợp lệ.")
		return
	}
	in.Email = normalizedEmail(in.Email)
	if !a.throttle(w, r, in.Email) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var u user
	var hash string
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 503, "Không thể kiểm tra tài khoản.")
		return
	}
	defer tx.Rollback()
	// Keep password verification and session issuance on the same side of a rotation.
	err = tx.QueryRowContext(ctx, "SELECT id,email,password_hash FROM users WHERE email=$1 FOR SHARE", in.Email).Scan(&u.ID, &u.Email, &hash)
	if err != nil || len(in.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		fail(w, 401, "Email hoặc mật khẩu không chính xác.")
		return
	}
	auth, err := createSession(ctx, tx, u, web, in.Device)
	if err != nil || tx.Commit() != nil {
		fail(w, 500, "Không thể tạo phiên đăng nhập.")
		return
	}
	a.authReply(w, 200, auth, web)
}

func (a *server) changePassword(w http.ResponseWriter, r *http.Request, s session) {
	var in struct{ Password, NewPassword string }
	if !decode(w, r, &in) || !a.throttle(w, r, "password:"+s.user.ID) {
		return
	}
	if len(in.NewPassword) < 12 || len(in.NewPassword) > 72 || in.NewPassword == in.Password {
		fail(w, 400, "Mật khẩu mới cần 12–72 byte và khác mật khẩu hiện tại.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, 503, "Không thể kiểm tra tài khoản.")
		return
	}
	defer tx.Rollback()
	var hash string
	err = tx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id=$1 AND provider IS NULL FOR UPDATE", s.user.ID).Scan(&hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		fail(w, 503, "Không thể kiểm tra tài khoản.")
		return
	}
	if err != nil || len(in.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		fail(w, 403, "Mật khẩu hiện tại không chính xác.")
		return
	}
	if err = rotatePassword(ctx, tx, s.user.ID, in.NewPassword); err != nil || tx.Commit() != nil {
		fail(w, 500, "Không thể đổi mật khẩu.")
		return
	}
	if s.web {
		w.Header().Del("Set-Cookie")
		clearWebCookie(w)
	}
	response(w, 200, map[string]bool{"changed": true})
}

func rotatePassword(ctx context.Context, tx *sql.Tx, uid, password string) error {
	next, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err == nil {
		// Migration 015 deletes all sessions on a password hash change.
		_, err = tx.ExecContext(ctx, "UPDATE users SET password_hash=$2 WHERE id=$1", uid, string(next))
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, "DELETE FROM email_codes WHERE user_id=$1", uid)
	}
	if err != nil {
		return err
	}
	return revokeGrants(ctx, tx, uid)
}

type authContextKey struct{}
type session struct {
	user  user
	hash  string
	scope string
	web   bool
}

func (a *server) withAuth(next func(http.ResponseWriter, *http.Request, session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		web, ok := a.webAuthMode(w, r)
		if !ok {
			return
		}
		hash, raw, ok := sessionCredential(r, web)
		if !ok {
			fail(w, 401, "Cần đăng nhập.")
			return
		}
		requestContext := r.Context()
		if r.URL.Path == "/api/v1/ai/reminder-proposal" || r.URL.Path == "/api/v1/ai/chat" {
			var cancelRequest context.CancelFunc
			// A lookup followed by a model reply needs the same budget with or without streaming.
			if r.URL.Path == "/api/v1/ai/chat" || r.Header.Get("Accept") == "application/x-ndjson" {
				budget := 42 * time.Second
				// Older apps stop waiting after 48 seconds. Newer ones allow several lookups.
				if r.URL.Query().Get("turn") == "long" {
					budget = 100 * time.Second
				}
				_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(budget + 3*time.Second))
				requestContext, cancelRequest = context.WithTimeout(requestContext, budget)
			} else {
				requestContext, cancelRequest = context.WithTimeout(requestContext, 24*time.Second)
			}
			defer cancelRequest()
		}
		ctx, cancel := context.WithTimeout(requestContext, 8*time.Second)
		defer cancel()
		var u user
		var err error
		if web {
			// Rolling inactivity window, bounded to 90 days from original sign-in.
			// UPDATE cannot revive a deleted or expired session.
			var expiry time.Time
			err = a.db.QueryRowContext(ctx, `UPDATE sessions s
			SET device='Web',expires_at=LEAST(now()+interval '30 days',s.created_at+interval '90 days')
			FROM users u WHERE u.id=s.user_id AND s.token_hash=$1
			AND s.expires_at>now() AND s.created_at+interval '90 days'>now()
			RETURNING u.id,u.email,s.expires_at`, hash).Scan(&u.ID, &u.Email, &expiry)
			if owner := r.Header.Get("X-Steward-Owner"); err == nil && owner != "" && owner != u.ID {
				fail(w, 412, "Tài khoản đã thay đổi. Hãy tải lại trang.")
				return
			}
			if err == nil && r.URL.Path != "/api/v1/auth/logout" && r.URL.Path != "/api/v1/account" {
				setWebCookie(w, raw, expiry)
			}
		} else {
			err = a.db.QueryRowContext(ctx, bearerSessionSQL, hash).Scan(&u.ID, &u.Email, &hash)
		}
		if errors.Is(err, sql.ErrNoRows) {
			if web {
				clearWebCookie(w)
			}
			fail(w, 401, "Phiên đăng nhập hết hạn hoặc không hợp lệ.")
			return
		}
		if err != nil {
			fail(w, 503, "Tạm thời không thể kiểm tra phiên đăng nhập.")
			return
		}
		if r.URL.Path == "/api/v1/ai/reminder-proposal" || r.URL.Path == "/api/v1/ai/chat" {
			next(w, r.WithContext(requestContext), session{user: u, hash: hash, web: web})
		} else {
			next(w, r.WithContext(ctx), session{user: u, hash: hash, web: web})
		}
	}
}
func (a *server) me(w http.ResponseWriter, r *http.Request, s session) {
	var provider string
	var verified bool
	if err := a.db.QueryRowContext(r.Context(), "SELECT coalesce(provider,''),email_verified_at IS NOT NULL FROM users WHERE id=$1", s.user.ID).Scan(&provider, &verified); err != nil {
		fail(w, 500, "Không đọc được tài khoản.")
		return
	}
	response(w, 200, map[string]any{"user": s.user, "provider": provider, "emailVerified": verified, "emailEnabled": a.sendCode != nil})
}
func (a *server) logout(w http.ResponseWriter, r *http.Request, s session) {
	if _, err := a.db.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=$1", s.hash); err != nil {
		fail(w, 500, "Không thể đăng xuất.")
		return
	}
	if s.web {
		clearWebCookie(w)
	}
	response(w, 200, map[string]bool{"ok": true})
}
func (a *server) deleteAccount(w http.ResponseWriter, r *http.Request, s session) {
	var in struct {
		socialInput
		Password string `json:"password"`
	}
	if !decode(w, r, &in) || !a.throttle(w, r, "password:"+s.user.ID) {
		return
	}
	var hash, provider, subject, device string
	err := a.db.QueryRowContext(r.Context(), `SELECT u.password_hash,coalesce(u.provider,''),coalesce(u.subject,''),coalesce(nullif(s.device,'Web'),'')
		FROM users u JOIN sessions s ON s.user_id=u.id WHERE u.id=$1 AND s.token_hash=$2`, s.user.ID, s.hash).Scan(&hash, &provider, &subject, &device)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 401, "Phiên đã hết hạn. Hãy đăng nhập lại.")
		return
	}
	if err != nil {
		fail(w, 500, "Không đọc được tài khoản.")
		return
	}
	if provider != "" {
		if in.Provider != provider || in.Device != device {
			fail(w, 403, "Hãy xác thực bằng tài khoản ban đầu.")
			return
		}
		sub, _, ok := a.verifyIdentity(w, r, in.socialInput)
		if !ok {
			return
		}
		if sub != subject {
			fail(w, 403, "Tài khoản xác nhận không khớp.")
			return
		}
	} else if len(in.Password) > 72 || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		fail(w, 403, "Mật khẩu xác nhận không chính xác.")
		return
	}
	// A concurrent password rotation invalidates the previous confirmation.
	err = a.db.QueryRowContext(r.Context(), "DELETE FROM users WHERE id=$1 AND password_hash=$2 RETURNING id", s.user.ID, hash).Scan(&s.user.ID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "Tài khoản đã thay đổi. Hãy đăng nhập lại để xác nhận.")
		return
	}
	if err != nil {
		fail(w, 500, "Không thể xóa tài khoản.")
		return
	}
	if s.web {
		clearWebCookie(w)
	}
	response(w, 200, map[string]bool{"deleted": true})
}
func (a *server) getState(w http.ResponseWriter, r *http.Request, s session) {
	var raw []byte
	var rev int64
	err := a.db.QueryRowContext(r.Context(), "SELECT revision,data FROM financial_states WHERE user_id=$1", s.user.ID).Scan(&rev, &raw)
	if err != nil {
		fail(w, 500, "Không thể tải dữ liệu.")
		return
	}
	d, err := finance.Decode(raw)
	if err != nil {
		fail(w, 500, "Dữ liệu đã lưu không hợp lệ.")
		return
	}
	if view := r.URL.Query().Get("view"); view == "daily-check-in" || view == "week-check-in" || view == "savings-check-in" || view == "categories" {
		if r.URL.Query().Get("owner") != s.user.ID {
			fail(w, 409, "Tài khoản đã thay đổi.")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if view == "daily-check-in" {
			now := time.Now().In(spendZone)
			analysis := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)
			daily := map[string]any{"revision": rev, "date": now.Format(time.DateOnly), "limit": analysis["recommendedDailyLimit"]}
			if reason := dailyLimitReason(analysis); reason != "" {
				daily["reason"] = reason
			}
			response(w, 200, daily)
			return
		}
		if view == "week-check-in" {
			now := time.Now().In(spendZone)
			response(w, 200, map[string]any{"revision": rev, "date": now.Format(time.DateOnly), "prompt": weekNotice(d, now)})
			return
		}
		if view == "categories" {
			response(w, 200, map[string]any{"revision": rev, "categories": categoryCatalog(d), "personal": personalCategories(d), "defaults": defaultGroups})
			return
		}
		response(w, 200, map[string]any{"revision": rev, "notice": savingsNotice(d, time.Now())})
		return
	}
	response(w, 200, stateResponse{Revision: rev, Data: d, Defaults: defaultGroups})
}

// Schedule history is maintained by debt operations, not by whole-book sync.
func preserveDebtScheduleHistory(incoming, stored map[string]json.RawMessage) error {
	field := func(row map[string]json.RawMessage, name string) (string, json.RawMessage, error) {
		var found string
		for k := range row {
			if strings.EqualFold(k, name) {
				if found != "" {
					return "", nil, errors.New("duplicate field")
				}
				found = k
			}
		}
		return found, row[found], nil
	}
	key, raw, err := field(incoming, "debts")
	if err != nil || key == "" || string(raw) == "null" {
		return err
	}
	_, oldRaw, err := field(stored, "debts")
	if err != nil {
		return err
	}
	var rows, oldRows []map[string]json.RawMessage
	if json.Unmarshal(raw, &rows) != nil || (len(oldRaw) > 0 && json.Unmarshal(oldRaw, &oldRows) != nil) {
		return errors.New("invalid debts")
	}
	old := map[string]map[string]json.RawMessage{}
	for _, row := range oldRows {
		_, idRaw, e := field(row, "id")
		if e != nil {
			return e
		}
		var id string
		if json.Unmarshal(idRaw, &id) != nil || id == "" || old[id] != nil {
			return errors.New("invalid debt id")
		}
		old[id] = row
	}
	seen := map[string]bool{}
	for _, row := range rows {
		_, idRaw, e := field(row, "id")
		if e != nil {
			return e
		}
		var id string
		if json.Unmarshal(idRaw, &id) != nil || id == "" || seen[id] {
			return errors.New("invalid debt id")
		}
		seen[id] = true
		historyKey, supplied, e := field(row, "dueDayHistory")
		if e != nil {
			return e
		}
		_, prior, e := field(old[id], "dueDayHistory")
		if e != nil {
			return e
		}
		present := len(prior) > 0 && strings.TrimSpace(string(prior)) != "null"
		if historyKey != "" && strings.TrimSpace(string(supplied)) != "null" {
			var a, b any
			if !present || json.Unmarshal(supplied, &a) != nil || json.Unmarshal(prior, &b) != nil || !reflect.DeepEqual(a, b) {
				return errors.New("schedule history is server managed")
			}
		}
		if historyKey != "" {
			delete(row, historyKey)
		}
		if present {
			_, day, e := field(row, "dueDay")
			if e != nil {
				return e
			}
			_, oldDay, e := field(old[id], "dueDay")
			if e != nil {
				return e
			}
			var a, b any
			if json.Unmarshal(day, &a) != nil || json.Unmarshal(oldDay, &b) != nil || !reflect.DeepEqual(a, b) {
				return errors.New("schedule day is server managed")
			}
			row["dueDayHistory"] = prior
		}
	}
	merged, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	incoming[key] = merged
	return nil
}

// Statement reconciliations are append-only financial evidence managed by debt operations.
func preserveDebtReconciliations(incoming, stored map[string]json.RawMessage) error {
	var found string
	for k := range incoming {
		if strings.EqualFold(k, "debtReconciliations") {
			if found != "" {
				return errors.New("duplicate reconciliations")
			}
			found = k
		}
	}
	prior := stored["debtReconciliations"]
	if found != "" {
		var a, b any
		if len(prior) == 0 {
			prior = json.RawMessage("null")
		}
		if json.Unmarshal(incoming[found], &a) != nil || json.Unmarshal(prior, &b) != nil || !reflect.DeepEqual(a, b) {
			return errors.New("reconciliations are server managed")
		}
		delete(incoming, found)
	}
	if len(prior) > 0 {
		incoming["debtReconciliations"] = prior
	}
	return nil
}

func (a *server) putState(w http.ResponseWriter, r *http.Request, s session) {
	var in stateInput
	if !decode(w, r, &in) {
		return
	}
	if in.Owner != "" && in.Owner != s.user.ID && in.PhotoExpenses == nil {
		fail(w, 409, "Tài khoản đã thay đổi. Hãy tải lại sổ.")
		return
	}
	if in.Revision < 0 {
		fail(w, 400, "Phiên bản dữ liệu không hợp lệ.")
		return
	}
	var data finance.Data
	var err error
	if in.PhotoExpenses != nil {
		if len(in.PhotoExpenses) == 0 || in.Owner != s.user.ID || in.Data != nil {
			fail(w, 400, "Yêu cầu ghi ảnh không hợp lệ.")
			return
		}
	}
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "Không thể bắt đầu lưu dữ liệu.")
		return
	}
	defer tx.Rollback()
	var currentRevision int64
	var currentRaw []byte
	err = tx.QueryRowContext(r.Context(), "SELECT revision,data FROM financial_states WHERE user_id=$1 FOR UPDATE", s.user.ID).Scan(&currentRevision, &currentRaw)
	if err != nil {
		fail(w, 500, "Không thể đọc dữ liệu hiện tại.")
		return
	}
	if currentRevision != in.Revision {
		fail(w, 409, "Dữ liệu đã thay đổi ở thiết bị khác. Hãy tải lại trước khi tiếp tục.")
		return
	}
	previous, err := finance.Decode(currentRaw)
	if err != nil {
		fail(w, 500, "Dữ liệu đã lưu không hợp lệ.")
		return
	}
	if in.PhotoExpenses == nil {
		// Merge omitted legacy collections before validating their cross-references.
		var incoming, stored map[string]json.RawMessage
		if json.Unmarshal(in.Data, &incoming) != nil || incoming == nil || json.Unmarshal(currentRaw, &stored) != nil {
			fail(w, 400, "Dữ liệu tài chính không hợp lệ.")
			return
		}
		for _, key := range []string{"rollovers", "phuongGroups", "phuongEntries"} {
			found := ""
			for supplied := range incoming {
				if strings.EqualFold(supplied, key) {
					if found != "" {
						fail(w, 400, "Dữ liệu tài chính chứa trường trùng lặp.")
						return
					}
					found = supplied
				}
			}
			if found != "" && found != key {
				incoming[key] = incoming[found]
				delete(incoming, found)
			}
			if value, present := incoming[key]; !present || strings.TrimSpace(string(value)) == "null" {
				if existing, ok := stored[key]; ok {
					incoming[key] = existing
				}
			}
		}
		if err := preserveDebtScheduleHistory(incoming, stored); err != nil {
			fail(w, 400, "Không thể thay đổi lịch trả nợ bằng đồng bộ sổ. Hãy cập nhật lịch trả nợ.")
			return
		}
		if err := preserveDebtReconciliations(incoming, stored); err != nil {
			fail(w, 400, "Không thể thay đổi lịch sử đối soát bằng đồng bộ sổ.")
			return
		}
		merged, err := json.Marshal(incoming)
		if err != nil {
			fail(w, 400, "Dữ liệu tài chính không hợp lệ.")
			return
		}
		data, err = finance.Decode(merged)
		if err != nil {
			fail(w, 400, "Dữ liệu tài chính không hợp lệ: "+err.Error())
			return
		}
	}
	if in.PhotoExpenses != nil {
		data = previous
		today := time.Now().In(spendZone).Format(time.DateOnly)
		for _, p := range in.PhotoExpenses {
			if p.Date > today || !strings.HasPrefix(p.ID, "photo-") {
				fail(w, 400, "Ngày hoặc mã khoản chi không hợp lệ.")
				return
			}
			row := finance.Transaction{ID: p.ID, Date: p.Date, Amount: p.Amount, Category: p.Category, Type: "expense"}
			if p.Date == today {
				row.Wallet = previous.Preferences.DefaultWallet
			}
			data.Transactions = append(data.Transactions, row)
		}
		if err := data.Validate(); err != nil {
			fail(w, 400, "Danh sách khoản chi không hợp lệ.")
			return
		}
		// Photo IDs are local to each device. Match either direction, including
		// card purchases and the full debit of a shared bill, under the book lock.
		seen := cashCandidates(previous, true)
		for _, p := range in.PhotoExpenses {
			debit := movement{p.Date, -int64(p.Amount)}
			if seen[debit] > 0 || seen[movement{p.Date, int64(p.Amount)}] > 0 {
				fail(w, 409, "Có khoản cùng ngày và số tiền. Chưa ghi lô ảnh này. Hãy kiểm tra trong chat.")
				return
			}
			seen[debit]++
		}
	}
	if in.PhotoExpenses == nil {
		if err := data.CheckPaymentChanges(previous, time.Now().In(spendZone).Format(time.DateOnly)); err != nil {
			fail(w, 400, err.Error())
			return
		}
	}
	if duplicateBudget(previous.Budgets, data.Budgets) {
		fail(w, 400, "Nhóm này đã có ngân sách. Hãy sửa hạn mức hiện có.")
		return
	}
	if duplicatePeriodBudget(data.PeriodBudgets) {
		fail(w, 400, "Nhóm này đã có hạn mức ngày hoặc tuần. Hãy sửa hạn mức hiện có.")
		return
	}
	if len(previous.Receivables) > 0 && data.Receivables != nil {
		links := map[string]string{}
		for _, l := range previous.Receivables {
			if l.BillID != "" {
				links[l.ID] = l.BillID
			}
		}
		for _, l := range data.Receivables {
			if id, ok := links[l.ID]; ok && id != l.BillID {
				fail(w, 409, "Liên kết hóa đơn đã thay đổi. Hãy tải lại trước khi tiếp tục.")
				return
			}
		}
	}
	// Older clients omit unknown collections. Only an explicit [] clears them.
	data.Investments = previous.Investments
	// Only the signed category change flow may change the catalog.
	data.Preferences.Categories = previous.Preferences.Categories
	if err := checkArchived(previous, data); err != nil {
		fail(w, 400, err.Error())
		return
	}
	// Older clients omit the currency, so only an explicit code changes it.
	if data.Preferences.Currency == "" {
		data.Preferences.Currency = previous.Preferences.Currency
	} else if data.Preferences.Currency == "VND" {
		data.Preferences.Currency = ""
	}
	if data.Preferences.Currency != previous.Preferences.Currency && previous.HasMoney() {
		fail(w, 409, "Sổ đã có số tiền nên không thể đổi loại tiền.")
		return
	}
	if data.Preferences.ExpenseAliases == nil && previous.Preferences.ExpenseAliases != nil || data.SavingsGoals == nil || data.PeriodBudgets == nil || data.Receivables == nil || data.Transfers == nil || data.WalletOpenings == nil || data.CashPlans == nil || data.Preferences.DefaultWallet == "" && previous.Preferences.DefaultWallet != "" {
		if data.Preferences.ExpenseAliases == nil {
			data.Preferences.ExpenseAliases = previous.Preferences.ExpenseAliases
		}
		if data.PeriodBudgets == nil {
			data.PeriodBudgets = previous.PeriodBudgets
		}
		if data.SavingsGoals == nil {
			data.SavingsGoals = previous.SavingsGoals
		}
		if data.Preferences.DefaultWallet == "" {
			// Clear via clearDefaultWallet; older clients omit this field.
			data.Preferences.DefaultWallet = previous.Preferences.DefaultWallet
		}
		if data.WalletOpenings == nil {
			data.WalletOpenings = previous.WalletOpenings
		}
		if data.Receivables == nil {
			data.Receivables = previous.Receivables
		}
		if data.Transfers == nil {
			data.Transfers = previous.Transfers
		}
		if data.CashPlans == nil {
			data.CashPlans = previous.CashPlans
		}
		if err := data.Validate(); err != nil {
			fail(w, 400, "Dữ liệu không khớp sổ hiện tại.")
			return
		}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		fail(w, 500, "Không thể lưu dữ liệu.")
		return
	}
	revision := currentRevision + 1
	if _, err = tx.ExecContext(r.Context(), "UPDATE financial_states SET data=$1,revision=$2,updated_at=now() WHERE user_id=$3", raw, revision, s.user.ID); err != nil {
		fail(w, 500, "Không thể cập nhật dữ liệu.")
		return
	}
	if err = syncLedger(r.Context(), tx, s.user.ID, revision, previous, data, "state", nil); err != nil {
		fail(w, 500, "Không thể ghi bút toán. Chưa lưu thay đổi.")
		return
	}
	var receiptRows []finance.Transaction
	if in.PhotoExpenses != nil {
		receiptRows = data.Transactions[len(previous.Transactions):]
	}
	alerts, err := spendAfterWrite(r.Context(), tx, s.user.ID, revision, previous, data, time.Now(), nil, receiptRows)
	if err != nil {
		fail(w, 500, "Không thể cập nhật tổng chi.")
		return
	}
	for _, change := range financeStateChanges(previous, data) {
		if _, err = tx.ExecContext(r.Context(), "INSERT INTO financial_journal (user_id,revision,event_type,action,record_id,title,amount) VALUES ($1,$2,$3,$4,$5,$6,$7)",
			s.user.ID, revision, change.Kind, change.Action, change.ID, change.Title, change.Amount); err != nil {
			fail(w, 500, "Không thể ghi nhật ký thay đổi.")
			return
		}
	}
	result := map[string]any{"revision": revision, "spendingAlerts": alerts}
	if in.PhotoExpenses != nil {
		rows := data.Transactions[len(previous.Transactions):]
		thread, turns, err := savePhotoChat(r.Context(), tx, s.user.ID, rows, revision, alerts)
		if err != nil {
			fail(w, 500, "Chưa lưu được lịch sử và khoản chi.")
			return
		}
		result["conversationId"], result["messages"], result["transactions"] = thread, turns, rows
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "Không thể hoàn tất lưu dữ liệu.")
		return
	}
	response(w, 200, result)
}
