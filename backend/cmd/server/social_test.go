package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
)

func TestSocialLogin(t *testing.T) {
	for provider, issuer := range map[string]string{"apple": "https://appleid.apple.com", "google": "https://accounts.google.com"} {
		for _, platform := range []string{"", "Android", "iOS"} {
			t.Run(provider+"/"+platform, func(t *testing.T) { checkSocialLogin(t, provider, issuer, platform) })
		}
	}
}
func checkSocialLogin(t *testing.T, provider, issuer, platform string) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := server{db: db}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := socialVerifiers[provider]
	defer func() { socialVerifiers[provider] = old }()
	socialVerifiers[provider] = oidc.NewVerifier(issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "test"})
	oldBrowser := browserVerifiers[provider]
	defer func() { browserVerifiers[provider] = oldBrowser }()
	browserVerifiers[provider] = oidc.NewVerifier(issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "browser"})
	const origin = "https://quan-gia.codelocal.cloud"
	a.origins = map[string]bool{origin: true}
	device := "iOS"
	now := time.Now().Unix()
	proof := func(sub, aud, email, nonce string) string {
		claims, _ := json.Marshal(map[string]any{"iss": issuer, "sub": sub, "aud": aud, "email": email, "email_verified": "true", "iat": now, "exp": now + 600, "nonce": nonce})
		signed, e := signer.Sign(claims)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := signed.CompactSerialize()
		return `{"provider":"` + provider + `","device":"` + device + `","idToken":"` + raw + `"}`
	}
	var cookie *http.Cookie
	access := map[string]string{}
	login := func(sub, aud, email, nonce string, status int) string {
		req := httptest.NewRequest("POST", "/api/v1/auth/social", strings.NewReader(proof(sub, aud, email, nonce)))
		if device == "" {
			req.Header.Set("Origin", origin)
			req.Header.Set(webAuthHeader, "1")
		}
		w := httptest.NewRecorder()
		a.social(w, req)
		if w.Code != status {
			t.Fatalf("got %d want %d", w.Code, status)
		}
		if status != 200 {
			return ""
		}
		var auth authResponse
		if json.Unmarshal(w.Body.Bytes(), &auth) != nil || auth.User.ID == "" || (device != "" && auth.Refresh == "") {
			t.Fatal("missing mobile session")
		}
		if device == "" {
			cookies := w.Result().Cookies()
			if auth.Token != "" || auth.Refresh != "" || len(cookies) != 1 || !cookies[0].HttpOnly || !cookies[0].Secure {
				t.Fatal("web session must use only a secure HttpOnly cookie")
			}
			cookie = cookies[0]
		}
		access[device] = auth.Token
		return auth.User.ID
	}
	const mail = "social@example.invalid"
	login("one", "wrong", mail, "a", 403)
	uid := login("one", "test", mail, "b", 200)
	login("one", "test", mail, "b", 403)
	login("two", "test", mail, "c", 409)
	if login("one", "test", "", "d", 200) != uid {
		t.Fatal("login without repeated email lost account")
	}
	device = "Android"
	login("one", "test", "", "e", 403)
	if login("one", "browser", "", "f", 200) != uid {
		t.Fatal("Android lost identity")
	}
	device = ""
	if login("one", "browser", "", "g", 200) != uid {
		t.Fatal("browser lost identity")
	}
	remove := func(platform, body string, want int) {
		t.Helper()
		req := httptest.NewRequest("DELETE", "/api/v1/account", strings.NewReader(body))
		if platform == "" {
			req.Header.Set("Origin", origin)
			req.Header.Set(webAuthHeader, "1")
			req.Header.Set("X-Steward-Owner", uid)
			req.AddCookie(cookie)
		} else {
			req.Header.Set("Authorization", "Bearer "+access[platform])
		}
		w := httptest.NewRecorder()
		a.withAuth(a.deleteAccount)(w, req)
		if w.Code != want {
			t.Fatalf("delete: got %d want %d", w.Code, want)
		}
		if want == 200 && platform == "" {
			cookies := w.Result().Cookies()
			if len(cookies) != 1 || cookies[0].Name != webCookieName || cookies[0].MaxAge >= 0 {
				t.Fatal("deleted account retained web cookie")
			}
		}
	}
	// A valid proof for another platform must not authorize deletion.
	remove("iOS", proof("one", "browser", "", "web-proof"), 403)
	remove("Android", proof("one", "browser", "", "web-proof"), 403)
	device = "iOS"
	remove("", proof("one", "test", "", "ios-proof"), 403)
	remove("Android", proof("one", "test", "", "ios-proof"), 403)
	device = ""
	remove("", proof("two", "browser", mail, "h"), 403)
	remove("", proof("one", "browser", "", "g"), 403)
	device = platform
	audience := "browser"
	if device == "iOS" {
		audience = "test"
	}
	remove(device, proof("one", audience, "", "i"), 200)
	remove("", "{}", 401)
	remove("iOS", "{}", 401)
	remove("Android", "{}", 401)
	var remaining int
	if err := db.QueryRow("SELECT count(*) FROM sessions WHERE user_id=$1", uid).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("remaining sessions: %d, err: %v", remaining, err)
	}
	// A shared proxy must not turn one user's login limit into an outage.
	for _, nonce := range "abcdefghijkl" {
		login("shared", audience, "shared@example.invalid", string(nonce), 200)
	}
	login("shared", audience, "shared@example.invalid", "m", 429)
	login("other", audience, "other@example.invalid", "n", 200)
	if _, err := db.Exec("UPDATE auth_limits SET attempts=1000 WHERE bucket=$1", oauthHash("ip:192.0.2.1")); err != nil {
		t.Fatal(err)
	}
	login("fresh", "wrong", "fresh@example.invalid", "o", 429)
}

func TestAndroidAppleCallback(t *testing.T) {
	a := server{}
	for _, origin := range []string{"https://appleid.apple.com", "https://example.org"} {
		r := httptest.NewRequest("POST", "/api/v1/auth/apple/android", strings.NewReader("state="+strings.Repeat("x", 43)+"&code=abc&id_token=test&redirect=external"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		a.middleware(http.HandlerFunc(appleAndroid)).ServeHTTP(w, r)
		loc := w.Header().Get("Location")
		if origin == "https://appleid.apple.com" {
			if w.Code != 303 || !strings.HasSuffix(loc, "#Intent;package=cloud.financialsteward.app;scheme=signinwithapple;end") || strings.Contains(loc, "external") || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("invalid callback")
			}
		} else if w.Code != 403 || loc != "" {
			t.Fatal("accepted untrusted callback")
		}
	}
}
