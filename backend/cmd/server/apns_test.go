package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAPNSClientRefusesHTTP1BeforeSending(t *testing.T) {
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	client := newAPNSClient(roots)
	defer client.CloseIdleConnections()
	if response, err := client.Post(server.URL, "application/json", strings.NewReader("test")); err == nil {
		response.Body.Close()
		t.Fatal("HTTP/1 connection accepted")
	}
	if requests != 0 {
		t.Fatal("HTTP request reached HTTP/1 server")
	}
}

func TestAPNSClientUsesHTTP2(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Error("request was not HTTP/2")
		}
		w.WriteHeader(http.StatusOK)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	client := newAPNSClient(roots)
	defer client.CloseIdleConnections()
	response, err := client.Post(server.URL, "application/json", strings.NewReader("test"))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ProtoMajor != 2 {
		t.Fatal("HTTP/2 request failed")
	}
}

func TestAPNSClientRejectsUntrustedCertificate(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("request reached untrusted server")
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	client := newAPNSClient(x509.NewCertPool())
	defer client.CloseIdleConnections()
	if response, err := client.Get(server.URL); err == nil {
		response.Body.Close()
		t.Fatal("untrusted certificate accepted")
	}
}

func TestAPNSProviderCacheReusesAndRefreshesToken(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cache := &apnsTokenCache{key: key, keyID: "ABC123DEFG", teamID: "DEF123GHIJ"}
	now := time.Unix(1437179036, 0)
	first, err := cache.token(now)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := cache.token(now.Add(30 * time.Minute))
			if err != nil || got != first {
				t.Error("token was not reused")
			}
		}()
	}
	wg.Wait()
	refreshed, err := cache.token(now.Add(50 * time.Minute))
	if err != nil || refreshed == first {
		t.Fatal("token was not refreshed")
	}
	if _, err := cache.token(now); err == nil {
		t.Fatal("clock rollback must not reuse a future token")
	}
}

func TestAPNSProviderTokenUsesES256(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	token, err := apnsProviderToken(key, "ABC123DEFG", "DEF123GHIJ", time.Unix(1437179036, 0))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatal("invalid JWT")
	}
	decode := base64.RawURLEncoding.DecodeString
	headerBytes, err := decode(parts[0])
	if err != nil {
		t.Fatal(err)
	}
	claimsBytes, err := decode(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	sig, err := decode(parts[2])
	if err != nil || len(sig) != 64 {
		t.Fatal("invalid ES256 signature encoding")
	}
	var header, claims map[string]any
	if json.Unmarshal(headerBytes, &header) != nil || json.Unmarshal(claimsBytes, &claims) != nil {
		t.Fatal("invalid claims")
	}
	if header["alg"] != "ES256" || header["kid"] != "ABC123DEFG" || claims["iss"] != "DEF123GHIJ" || claims["iat"] != float64(1437179036) {
		t.Fatal("incorrect token fields")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&key.PublicKey, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("invalid signature")
	}
}

func TestAPNSProviderTokenRejectsInvalidConfiguration(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apnsProviderToken(key, "ABC123DEFG", "DEF123GHIJ", time.Now()); err == nil {
		t.Fatal("accepted wrong curve")
	}
	if _, err := apnsProviderToken(nil, "ABC123DEFG", "DEF123GHIJ", time.Now()); err == nil {
		t.Fatal("accepted missing key")
	}
	key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apnsProviderToken(key, "bad", "DEF123GHIJ", time.Now()); err == nil {
		t.Fatal("accepted malformed key ID")
	}
}

func TestAPNSRequestUsesGenericPayloadAndCorrectEnvironment(t *testing.T) {
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://api.sandbox.push.apple.com/3/device/aabb" || r.Header.Get("Authorization") != "bearer test-provider-token" || r.Header.Get("apns-topic") != "cloud.financialsteward.app" || r.Header.Get("apns-push-type") != "alert" || r.Header.Get("apns-expiration") != "0" {
			t.Error("unexpected APNs request")
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != `{"aps":{"alert":"Bạn có lời nhắc đến hạn.","sound":"default"}}` {
			t.Errorf("unexpected payload %s", body)
		}
		return &http.Response{StatusCode: 200, ProtoMajor: 2, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	status, err := sendAPNS(context.Background(), client, "sandbox", "aabb", "test-provider-token")
	if err != nil || status != 200 {
		t.Fatalf("status=%d err=%v", status, err)
	}
}

func TestAPNSDoesNotAcceptHTTP1Response(t *testing.T) {
	client := &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if status, err := sendAPNS(context.Background(), client, "sandbox", "aabb", "test-provider-token"); err == nil || status != 0 {
		t.Fatalf("HTTP/1 accepted: status=%d err=%v", status, err)
	}
}

func TestAPNSRejectsInvalidDestinationBeforeSending(t *testing.T) {
	called := false
	client := &http.Client{Transport: testRoundTrip(func(*http.Request) (*http.Response, error) { called = true; return nil, nil })}
	for _, pair := range [][2]string{{"other", "aabb"}, {"production", "aa/../bb"}, {"production", ""}} {
		if _, err := sendAPNS(context.Background(), client, pair[0], pair[1], "token"); err == nil {
			t.Fatal("invalid destination accepted")
		}
	}
	if called {
		t.Fatal("invalid destination sent")
	}
}

func TestAPNSDoesNotFollowRedirect(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.push.apple.com" {
			t.Error("unexpected host")
		}
		return &http.Response{StatusCode: 307, ProtoMajor: 2, Header: http.Header{"Location": []string{"https://elsewhere.example/"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}
	status, err := sendAPNS(context.Background(), client, "production", "aabb", "test-provider-token")
	if err != nil || status != 307 || calls != 1 {
		t.Fatalf("status=%d calls=%d err=%v", status, calls, err)
	}
}
