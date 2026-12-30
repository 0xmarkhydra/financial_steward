package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"regexp"
	"sync"
	"time"
)

func newAPNSClient(roots *x509.CertPool) *http.Client {
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: &tls.Config{
		MinVersion: tls.VersionTLS12, RootCAs: roots, NextProtos: []string{"h2"},
	}}
	transport := &http.Transport{ForceAttemptHTTP2: true, DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		if conn.(*tls.Conn).ConnectionState().NegotiatedProtocol != "h2" {
			conn.Close()
			return nil, errors.New("APNs requires HTTP/2")
		}
		return conn, nil
	}}
	return &http.Client{Transport: transport, Timeout: 10 * time.Second}
}

type apnsTokenCache struct {
	mu            sync.Mutex
	key           *ecdsa.PrivateKey
	keyID, teamID string
	value         string
	issued        time.Time
}

func (c *apnsTokenCache) token(now time.Time) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.value != "" {
		if now.Before(c.issued) {
			return "", errors.New("APNs clock moved backwards")
		}
		if now.Sub(c.issued) < 50*time.Minute {
			return c.value, nil
		}
	}
	value, err := apnsProviderToken(c.key, c.keyID, c.teamID, now)
	if err != nil {
		return "", err
	}
	c.value, c.issued = value, now
	return value, nil
}

func apnsProviderToken(key *ecdsa.PrivateKey, keyID, teamID string, now time.Time) (string, error) {
	validID := regexp.MustCompile(`^[A-Za-z0-9]{10}$`)
	if key == nil || key.Curve != elliptic.P256() || key.D == nil || !validID.MatchString(keyID) || !validID.MatchString(teamID) {
		return "", errors.New("invalid APNs signing configuration")
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": keyID})
	claims, _ := json.Marshal(map[string]any{"iss": teamID, "iat": now.Unix()})
	encode := base64.RawURLEncoding.EncodeToString
	message := encode(header) + "." + encode(claims)
	digest := sha256.Sum256([]byte(message))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", errors.New("could not sign APNs token")
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return message + "." + encode(signature), nil
}

// sendAPNS reports acceptance only; delivery and retries require a durable worker.
func sendAPNS(ctx context.Context, client *http.Client, environment, token, providerToken string) (int, error) {
	return postAPNS(ctx, client, environment, token, providerToken, "", "Bạn có lời nhắc đến hạn.")
}

func postAPNS(ctx context.Context, client *http.Client, environment, token, providerToken, proof, alert string) (int, error) {
	host := ""
	switch environment {
	case "sandbox":
		host = "api.sandbox.push.apple.com"
	case "production":
		host = "api.push.apple.com"
	default:
		return 0, errors.New("invalid APNs environment")
	}
	if len(token) < 2 || len(token) > 512 || len(token)%2 != 0 || providerToken == "" {
		return 0, errors.New("invalid APNs credentials or device")
	}
	if _, err := hex.DecodeString(token); err != nil {
		return 0, errors.New("invalid APNs device")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	content := map[string]any{"aps": map[string]string{"alert": alert, "sound": "default"}}
	if proof != "" {
		content = map[string]any{"aps": map[string]int{"content-available": 1}, "cuProof": proof}
	}
	payload, err := json.Marshal(content)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+"/3/device/"+token, bytes.NewReader(payload))
	if err != nil {
		return 0, errors.New("invalid APNs request")
	}
	req.Header.Set("authorization", "bearer "+providerToken)
	req.Header.Set("apns-topic", "cloud.financialsteward.app")
	if proof != "" {
		req.Header.Set("apns-push-type", "background")
		req.Header.Set("apns-priority", "5")
	} else {
		req.Header.Set("apns-push-type", "alert")
	}
	req.Header.Set("apns-expiration", "0")
	req.Header.Set("content-type", "application/json")
	safeClient := *client
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := safeClient.Do(req)
	if err != nil {
		return 0, errors.New("APNs request failed")
	}
	defer response.Body.Close()
	// Defense in depth: an injected client may not use the HTTP/2-only transport.
	if response.ProtoMajor != 2 {
		return 0, errors.New("APNs response was not HTTP/2")
	}
	return response.StatusCode, nil
}
