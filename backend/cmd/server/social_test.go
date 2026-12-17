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
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := server{db: db, attempts: map[string]attempt{}}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	old := socialVerifiers["apple"]
	defer func() { socialVerifiers["apple"] = old }()
	socialVerifiers["apple"] = oidc.NewVerifier("https://appleid.apple.com", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "test"})
	oldBrowser := browserVerifiers["apple"]
	defer func() { browserVerifiers["apple"] = oldBrowser }()
	browserVerifiers["apple"] = oidc.NewVerifier("https://appleid.apple.com", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "browser"})
	const origin = "https://quan-gia.codelocal.cloud"
	a.origins = map[string]bool{origin: true}
	device := "iOS"
	now := time.Now().Unix()
	login := func(sub, aud, email, nonce string, status int) string {
		claims, _ := json.Marshal(map[string]any{"iss": "https://appleid.apple.com", "sub": sub, "aud": aud, "email": email, "email_verified": "true", "iat": now, "exp": now + 600, "nonce": nonce})
		signed, e := signer.Sign(claims)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := signed.CompactSerialize()
		req := httptest.NewRequest("POST", "/api/v1/auth/social", strings.NewReader(`{"provider":"apple","device":"`+device+`","idToken":"`+raw+`"}`))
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
		}
		return auth.User.ID
	}
	const mail = "social@example.invalid"
	login("one", "wrong", mail, "a", 403)
	uid := login("one", "test", mail, "b", 200)
	login("one", "test", mail, "b", 403)
	login("two", "test", mail, "c", 409)
	if login("one", "test", "", "d", 200) != uid {
		t.Fatal("Apple login without repeated email lost account")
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
