package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatOwnerAndDeletion(t *testing.T) {
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	const other = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	for _, uid := range []string{owner, other} {
		if _, err := db.Exec("INSERT INTO users(id,email,password_hash) VALUES($1,$2,'x')", uid, uid+"@example.invalid"); err != nil {
			t.Fatal(err)
		}
	}
	a := server{db: db}
	ctx := context.Background()
	thread, err := a.saveChat(ctx, owner, "", "Chào", aiProposal{Message: "**Chào bạn**", Action: &aiAction{Signature: "secret"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.saveChat(ctx, other, thread, "x", aiProposal{}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if _, err = a.saveChat(ctx, owner, thread, "5-1", aiProposal{Message: "4"}); err != nil {
		t.Fatal(err)
	}
	call := func(uid, method, key string, status int) string {
		r := httptest.NewRequest(method, "/api/v1/ai/chats/"+key+"?owner="+uid, nil)
		r.SetPathValue("id", key)
		w := httptest.NewRecorder()
		a.chats(w, r, session{user: user{ID: uid}})
		if w.Code != status {
			t.Fatalf("%s: %d %s", method, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call(other, "GET", thread, 404)
	call(other, "DELETE", thread, 404)
	raw := call(owner, "GET", "latest", 200)
	if !strings.Contains(raw, "**Chào bạn**") || strings.Contains(raw, "secret") || strings.Count(raw, "role") != 4 {
		t.Fatal(raw)
	}
	call(owner, "DELETE", thread, 200)
	call(owner, "GET", thread, 404)
}
