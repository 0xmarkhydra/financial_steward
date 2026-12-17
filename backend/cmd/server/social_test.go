package main

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"database/sql"
	"encoding/json"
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
	now := time.Now().Unix()
	login := func(sub, aud, email, nonce string, status int) string {
		claims, _ := json.Marshal(map[string]any{"iss": "https://appleid.apple.com", "sub": sub, "aud": aud, "email": email, "email_verified": "true", "iat": now, "exp": now + 600, "nonce": nonce})
		signed, e := signer.Sign(claims)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := signed.CompactSerialize()
		req := httptest.NewRequest("POST", "/api/v1/auth/social", strings.NewReader(`{"provider":"apple","device":"iOS","idToken":"`+raw+`"}`))
		w := httptest.NewRecorder()
		a.social(w, req)
		if w.Code != status {
			t.Fatalf("got %d want %d", w.Code, status)
		}
		if status != 200 {
			return ""
		}
		var auth authResponse
		if json.Unmarshal(w.Body.Bytes(), &auth) != nil || auth.Refresh == "" || auth.User.ID == "" {
			t.Fatal("missing mobile session")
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
}
