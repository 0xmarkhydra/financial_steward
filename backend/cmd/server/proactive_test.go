package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestProactiveMessage(t *testing.T) {
	morning := time.Date(2026, 12, 21, 9, 0, 0, 0, spendZone)
	evening := time.Date(2026, 12, 21, 20, 0, 0, 0, spendZone)
	for _, c := range []struct {
		at   time.Time
		want string
	}{{morning, "morning"}, {evening, "evening"}, {morning.Add(-2 * time.Hour), ""}, {evening.Add(2 * time.Hour), ""}, {morning.Add(5 * time.Hour), ""}} {
		if got := proactiveSlot(c.at); got != c.want {
			t.Error(c.at, got)
		}
	}
	empty := finance.Empty()
	if got := proactiveMessage(empty, morning, "morning", true); got != "" {
		t.Error("nothing to say in the morning:", got)
	}
	if got := proactiveMessage(empty, evening, "evening", false); got != "" {
		t.Error("inactive user must be left alone:", got)
	}
	if got := proactiveMessage(empty, evening, "evening", true); !strings.Contains(got, "chưa có khoản chi") {
		t.Error(got)
	}
	d := finance.Empty()
	d.CashPlans = []finance.CashPlan{{ID: "p", Title: "Tiền nhà", Amount: 3e6, Direction: "out", DueDate: "2026-12-22", Status: "planned"}}
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 100000}}
	d.Transactions = []finance.Transaction{{ID: "a", Date: "2026-12-21", Type: "expense", Amount: 120000, Category: "Ăn uống > Ăn trưa"}, {ID: "b", Date: "2026-12-21", Type: "expense", Amount: 30000, Category: "Đi lại"}}
	for _, c := range []struct {
		slot string
		at   time.Time
		want []string
	}{
		{"morning", morning, []string{"3.000.000", "Tiền nhà", "22/12", "vượt ngân sách tháng " + vnd(20000)}},
		{"evening", evening, []string{vnd(150000), "nhiều nhất là Ăn uống " + vnd(120000), "Ngày mai cần trả", "Tiền nhà"}},
	} {
		got := proactiveMessage(d, c.at, c.slot, true)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: missing %q in %s", c.slot, want, got)
			}
		}
	}
}

func TestProactiveDelivery(t *testing.T) {
	base, url := reminderTestServer(t)
	account := func(email string) (string, string) {
		_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"`+email+`","password":"test-only-password-123!"}`)
		var token string
		var owner user
		if json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
			t.Fatal("register")
		}
		return token, owner.ID
	}
	token, owner := account("first@example.invalid")
	quiet, quietOwner := account("quiet@example.invalid")
	if code, body := reminderRequest(t, base, "PUT", "/api/v1/proactive", quiet, `{"enabled":false}`); code != 200 || string(body["enabled"]) != "false" {
		t.Fatal(code, body)
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Clear anything the server's own worker sent while this test started.
	if _, err := db.Exec("DELETE FROM proactive_messages"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM ai_chats"); err != nil {
		t.Fatal(err)
	}
	a := &server{db: db}
	now := time.Now().In(spendZone)
	// Future day: the live worker never claims the same slot.
	at := time.Date(now.Year(), now.Month(), now.Day()+2, 20, 0, 0, 0, spendZone)
	for i, want := range []int{1, 0} {
		if n, err := a.sendProactive(context.Background(), at); err != nil || n != want {
			t.Fatal(i, n, err)
		}
	}
	_, chat := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+owner, token, "")
	var messages []map[string]any
	if json.Unmarshal(chat["messages"], &messages) != nil || len(messages) != 2 || messages[0]["deviceEvent"] != true || messages[1]["role"] != "assistant" || messages[1]["proactive"] == nil {
		t.Fatalf("%s", chat["messages"])
	}
	_, none := reminderRequest(t, base, "GET", "/api/v1/ai/chats/latest?owner="+quietOwner, quiet, "")
	if none["messages"] != nil {
		t.Fatal("opted-out user received a message")
	}
}

func TestChatImagesAcceptJPEGBatch(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 80)), nil); err != nil {
		t.Fatal(err)
	}
	batch := make([][]byte, maxChatImages)
	for i := range batch {
		batch[i] = b.Bytes()
	}
	if !validChatImages(batch) || validChatImages(append(batch, b.Bytes())) || validChatImages([][]byte{[]byte("GIF89a")}) {
		t.Fatal("image limits")
	}
}
