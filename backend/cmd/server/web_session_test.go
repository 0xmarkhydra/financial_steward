package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWebCookieSecurity(t *testing.T) {
	a := &server{origins: map[string]bool{"https://quan-gia.codelocal.cloud": true}}
	raw, legacy, err := token()
	if err != nil {
		t.Fatal(err)
	}
	if webTokenHash(raw) == legacy {
		t.Fatal("web hash must differ from bearer hash")
	}
	w := httptest.NewRecorder()
	a.authReply(w, 200, authResponse{Token: raw, User: user{Email: "test@example.invalid"}}, true)
	if strings.Contains(w.Body.String(), raw) {
		t.Fatal("cookie secret in response body")
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing cookie")
	}
	c := cookies[0]
	if c.Name != webCookieName || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Domain != "" || c.Path != "/" || c.MaxAge < 29*86400 {
		t.Fatalf("bad cookie attributes: %v", c.Name)
	}
	for _, tc := range []struct {
		origin, header  string
		wantWeb, wantOK bool
	}{
		{"https://quan-gia.codelocal.cloud", "1", true, true},
		{"https://evil.example", "1", false, false},
		{"", "1", false, false},
		{"https://quan-gia.codelocal.cloud", "", false, true},
	} {
		r := httptest.NewRequest("PUT", "/api/v1/state", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set(webAuthHeader, tc.header)
		r.AddCookie(c)
		rec := httptest.NewRecorder()
		web, ok := a.webAuthMode(rec, r)
		if web != tc.wantWeb || ok != tc.wantOK {
			t.Fatalf("origin %s: %v %v", tc.origin, web, ok)
		}
		if ok {
			hash, _, found := sessionCredential(r, web)
			if found != web || (found && hash != webTokenHash(raw)) {
				t.Fatal("unexpected credential mode")
			}
		}
	}
	r := httptest.NewRequest("GET", "/api/v1/state", nil)
	r.Header.Set("Origin", "https://quan-gia.codelocal.cloud")
	r.Header.Set(webAuthHeader, "1")
	r.Header.Set("Authorization", "Bearer "+raw)
	if _, ok := a.webAuthMode(httptest.NewRecorder(), r); ok {
		t.Fatal("mixed credentials accepted")
	}
	w = httptest.NewRecorder()
	clearWebCookie(w)
	if w.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("logout did not expire cookie")
	}
	w = httptest.NewRecorder()
	setWebCookie(w, raw, time.Now().Add(time.Hour))
	if w.Result().Cookies()[0].MaxAge > 3600 {
		t.Fatal("cookie exceeded expiry")
	}
}

func TestCredentialedWebCORS(t *testing.T) {
	a := &server{origins: map[string]bool{"https://quan-gia.codelocal.cloud": true}}
	h := a.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	r := httptest.NewRequest("OPTIONS", "/api/v1/me", nil)
	r.Header.Set("Origin", "https://quan-gia.codelocal.cloud")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 204 || w.Header().Get("Access-Control-Allow-Credentials") != "true" || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), webAuthHeader) {
		t.Fatal("credentialed preflight failed")
	}
	r = httptest.NewRequest("OPTIONS", "/api/v1/me", nil)
	r.Header.Set("Origin", "https://evil.example")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatal("untrusted origin accepted")
	}
}

// Runs inside the existing isolated PostgreSQL test; never touches live accounts.
func testWebSessionDatabase(t *testing.T, a *server) {
	t.Helper()
	a.origins = map[string]bool{"https://quan-gia.codelocal.cloud": true}
	const email = "browser-session@example.invalid"
	const credentials = `{"email":"browser-session@example.invalid","password":"test-only-password-123!"}`
	send := func(method, path, body string, c *http.Cookie, web bool, bearer string, handler http.HandlerFunc) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", "https://quan-gia.codelocal.cloud")
		if web {
			req.Header.Set(webAuthHeader, "1")
		}
		if c != nil {
			req.AddCookie(c)
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		w := httptest.NewRecorder()
		a.middleware(handler).ServeHTTP(w, req)
		return w
	}
	register := send("POST", "/api/v1/auth/register", credentials, nil, true, "", a.register)
	if register.Code != 201 || len(register.Result().Cookies()) != 1 {
		t.Fatalf("web registration %d", register.Code)
	}
	cookie := register.Result().Cookies()[0]
	stale := httptest.NewRequest("POST", "/api/v1/reminders", nil)
	stale.Header.Set("Origin", "https://quan-gia.codelocal.cloud")
	stale.Header.Set(webAuthHeader, "1")
	stale.Header.Set("X-Steward-Owner", "different-account")
	stale.AddCookie(cookie)
	rec := httptest.NewRecorder()
	a.withAuth(a.createReminder)(rec, stale)
	if rec.Code != 412 || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("stale tab: %d", rec.Code)
	}
	if strings.Contains(register.Body.String(), cookie.Value) {
		t.Fatal("secret returned in JSON")
	}
	// A fresh app can restore through /me and /state with the cookie alone.
	me := a.withAuth(a.me)
	state := a.withAuth(a.getState)
	if w := send("GET", "/api/v1/me", "", cookie, true, "", me); w.Code != 200 || !strings.Contains(w.Body.String(), email) {
		t.Fatalf("restore /me: %d", w.Code)
	}
	if w := send("GET", "/api/v1/state", "", cookie, true, "", state); w.Code != 200 {
		t.Fatalf("restore /state: %d", w.Code)
	}
	if w := send("GET", "/api/v1/me", "", cookie, false, "", me); w.Code != 401 {
		t.Fatal("cookie without explicit web mode accepted")
	}
	if w := send("GET", "/api/v1/me", "", nil, false, cookie.Value, me); w.Code != 401 {
		t.Fatal("web cookie accepted as bearer")
	}
	second := send("POST", "/api/v1/auth/login", credentials, nil, true, "", a.login).Result().Cookies()[0]
	devices := send("GET", "/api/v1/auth/devices?all=1", "", cookie, true, "", a.withAuth(a.mobileDevices))
	var list struct {
		Devices []struct {
			ID, Device string
			ExpiresAt  time.Time
			Current    bool
		}
	}
	if devices.Code != 200 || json.Unmarshal(devices.Body.Bytes(), &list) != nil || len(list.Devices) != 2 ||
		strings.Contains(devices.Body.String(), second.Value) || strings.Contains(devices.Body.String(), webTokenHash(second.Value)) {
		t.Fatal("expected two safe session descriptors")
	}
	for _, device := range list.Devices {
		if device.Device != "Web" || !device.ExpiresAt.After(time.Now()) || !validReminderUUID(device.ID) {
			t.Fatal("missing session metadata")
		}
		handler := a.withAuth(func(w http.ResponseWriter, r *http.Request, s session) {
			r.SetPathValue("id", device.ID)
			a.revokeMobile(w, r, s)
		})
		w := send("DELETE", "/api/v1/auth/devices/"+device.ID, "", cookie, true, "", handler)
		if device.Current && w.Code != 404 || !device.Current && w.Code != 200 {
			t.Fatalf("session revoke: %d", w.Code)
		}
	}
	if send("GET", "/api/v1/me", "", second, true, "", me).Code != 401 || send("GET", "/api/v1/me", "", cookie, true, "", me).Code != 200 {
		t.Fatal("wrong browser revoked")
	}
	if _, err := a.db.Exec("UPDATE sessions SET created_at=now()-interval '89 days',expires_at=now()+interval '1 hour' WHERE token_hash=$1", webTokenHash(cookie.Value)); err != nil {
		t.Fatal(err)
	}
	renewed := send("GET", "/api/v1/me", "", cookie, true, "", me)
	if renewed.Code != 200 || renewed.Result().Cookies()[0].MaxAge > 86400 {
		t.Fatal("absolute expiration not enforced")
	}
	if _, err := a.db.Exec("UPDATE sessions SET expires_at=now()-interval '1 second' WHERE token_hash=$1", webTokenHash(cookie.Value)); err != nil {
		t.Fatal(err)
	}
	expired := send("GET", "/api/v1/me", "", cookie, true, "", me)
	if expired.Code != 401 || expired.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("expired cookie was not rejected")
	}
	login := send("POST", "/api/v1/auth/login", credentials, nil, true, "", a.login)
	if login.Code != 200 || len(login.Result().Cookies()) != 1 {
		t.Fatalf("login %d", login.Code)
	}
	cookie = login.Result().Cookies()[0]
	loggedOut := send("POST", "/api/v1/auth/logout", "", cookie, true, "", a.withAuth(a.logout))
	if loggedOut.Code != 200 || loggedOut.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("logout failed")
	}
	if w := send("GET", "/api/v1/me", "", cookie, true, "", me); w.Code != 401 {
		t.Fatal("revoked cookie restored")
	}
	legacy := send("POST", "/api/v1/auth/login", credentials, nil, false, "", a.login)
	if legacy.Code != 200 || !strings.Contains(legacy.Body.String(), "\"token\"") || len(legacy.Result().Cookies()) != 0 {
		t.Fatal("legacy auth changed")
	}
}
