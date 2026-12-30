package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerifiedRemotePush(t *testing.T) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	t.Setenv("CU_APNS_ENVIRONMENT", "")
	if p, err := configuredPush(); err != nil || p != nil {
		t.Fatal("default must stay off")
	}
	t.Setenv("CU_APNS_ENVIRONMENT", "sandbox")
	t.Setenv("CU_APNS_PRIVATE_KEY", "invalid")
	if _, err := configuredPush(); err == nil {
		t.Fatal("accepted bad key")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CU_APNS_PRIVATE_KEY", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
	t.Setenv("CU_APNS_KEY_ID", "1234567890")
	t.Setenv("CU_APNS_TEAM_ID", "ABCDEFGHIJ")
	p, err := configuredPush()
	if err != nil {
		t.Fatal(err)
	}
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const device = "aabbccddaabbccddaabbccddaabbccddaabbccddaabbccddaabbccddaabbccdd"
	exec := func(q string) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users(id,email,password_hash) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','remote@example.invalid','x')`)
	exec(`INSERT INTO sessions(token_hash,user_id,device,access_expires_at,expires_at)
 SELECT v,'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',d,now()+interval '10 minutes',now()+interval '1 day'
 FROM (VALUES ('one','iOS'),('two','iOS'),('android','Android'),('legacy','iOS'),('prod','iOS')) x(v,d)`)
	exec(`INSERT INTO push_devices(token,user_id,session_hash,environment,remote_since)
 VALUES('aa','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','legacy','sandbox',NULL),
 ('bb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','prod','production','-infinity')`)
	exec(`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private',now()-interval '1 minute','Asia/Ho_Chi_Minh')`)
	a := server{db: db, push: p}
	proof := ""
	sends := 0
	status, renew := 200, false
	p.client = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.sandbox.push.apple.com" || r.URL.Path != "/3/device/"+device {
			t.Fatal("wrong recipient or environment")
		}
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "private") {
			t.Fatal("leaked title")
		}
		if r.Header.Get("apns-push-type") == "background" {
			var payload struct{ CuProof string }
			if json.Unmarshal(body, &payload) != nil || len(payload.CuProof) != 43 || strings.Contains(string(body), "alert") || r.Header.Get("apns-priority") != "5" {
				t.Fatal("invalid silent challenge")
			}
			proof = payload.CuProof
		} else {
			sends++
		}
		return &http.Response{StatusCode: status, ProtoMajor: 2, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	call := func(sessionID, method, answer string, localOff bool, want int) string {
		data, _ := json.Marshal(map[string]any{"token": device, "environment": "sandbox", "proof": answer, "localDisabled": localOff, "renew": renew})
		w := httptest.NewRecorder()
		a.remotePush(w, httptest.NewRequest(method, "/api/v1/push/remote", strings.NewReader(string(data))), session{user: user{ID: owner}, hash: sessionID})
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", sessionID, method, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	call("android", "POST", "", false, 403)
	if result := call("one", "POST", "", false, 202); proof == "" || strings.Contains(result, proof) {
		t.Fatal("challenge in API response")
	}
	call("one", "POST", "", false, 429)
	call("two", "POST", proof, true, 409)
	call("one", "POST", proof, false, 400)
	call("one", "POST", strings.Repeat("x", 43), true, 409)
	call("one", "POST", proof, true, 200)
	call("one", "POST", proof, true, 409)
	if !strings.Contains(call("one", "GET", "", false, 200), `"enabled":true`) {
		t.Fatal("missing registration")
	}
	if err := p.drain(ctx, db); err != nil || sends != 0 {
		t.Fatal(err, sends)
	}
	exec(`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('cccccccc-cccc-4ccc-8ccc-cccccccccccc','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private',now(),'Asia/Ho_Chi_Minh')`)
	for i := 0; i < 2; i++ {
		if err := p.drain(ctx, db); err != nil || sends != 1 {
			t.Fatal(err, sends)
		}
	}
	renew = true
	call("one", "POST", "", false, 200)
	call("two", "POST", "", false, 409)
	status = 410
	exec(`INSERT INTO reminders(id,user_id,title,due_at,time_zone) VALUES('dddddddd-dddd-4ddd-8ddd-dddddddddddd','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private',now(),'Asia/Ho_Chi_Minh')`)
	if err := p.drain(ctx, db); err != nil || sends != 2 {
		t.Fatal(err, sends)
	}
	status = 200
	exec(`UPDATE push_challenges SET issued_at=now()-interval '2 minutes'`)
	call("one", "POST", "", false, 202)
	call("one", "POST", proof, true, 200)
	call("one", "DELETE", "", false, 200)
	call("one", "POST", "", false, 409)
	renew = false
	if !strings.Contains(call("one", "GET", "", false, 200), `"enabled":false`) {
		t.Fatal("still registered")
	}
	exec(`UPDATE push_challenges SET issued_at=now()-interval '2 minutes'`)
	call("one", "POST", "", false, 202)
	call("one", "DELETE", "", false, 200)
	call("one", "POST", proof, true, 409)
}

func TestNotesReachTheLockScreenOnce(t *testing.T) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users(id,email,password_hash,proactive) VALUES('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','on@example.invalid','x',true),('cccccccc-cccc-4ccc-8ccc-cccccccccccc','off@example.invalid','x',false)`,
		`INSERT INTO sessions(token_hash,user_id,expires_at) VALUES('on','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()+interval '1 day'),('old','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',now()-interval '1 day'),('off','cccccccc-cccc-4ccc-8ccc-cccccccccccc',now()+interval '1 day')`,
		`INSERT INTO push_devices(token,user_id,session_hash,environment,remote_since) VALUES('aa','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','on','sandbox',now()),('bb','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','old','sandbox',now()),('cc','cccccccc-cccc-4ccc-8ccc-cccccccccccc','off','sandbox',now())`,
		`INSERT INTO agent_notes(id,user_id,message,created_at) VALUES
			('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private 5.700.000',now()),
			('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb2','aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa','private old',now()-interval '1 hour'),
			('bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb3','cccccccc-cccc-4ccc-8ccc-cccccccccccc','private off',now())`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var sent []string
	p := &pushService{environment: "sandbox", signer: apnsTokenCache{key: key, keyID: "1234567890", teamID: "ABCDEFGHIJ"}}
	p.client = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		sent = append(sent, r.URL.Path+string(body))
		return &http.Response{StatusCode: 200, ProtoMajor: 2, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	for range 2 {
		if err := p.pushNotes(context.Background(), db); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "/3/device/aa{") || !strings.Contains(sent[0], "Cú vừa soát sổ") || strings.Contains(sent[0], "private") {
		t.Fatal(sent)
	}
}
