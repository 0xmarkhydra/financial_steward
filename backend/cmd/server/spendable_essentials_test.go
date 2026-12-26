package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestUnlabelledEssentialsAreNotHeldTwice(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, spendZone)
	for _, tc := range []struct {
		name, category, need, card      string
		amount, refund, room, essential float64
	}{
		{"labelled", "Khác", "essential", "", 4e6, 0, 5e6, 1e6},
		{"groceries", "Ăn uống > Đi chợ/siêu thị", "", "", 4e6, 0, 5e6, 1e6},
		{"dining parent", "Ăn uống", "", "", 4e6, 0, 5e6, 1e6},
		{"fuel", "Xăng xe", "", "", 4e6, 0, 5e6, 1e6},
		{"medicine alias", "Y tế", "", "", 4e6, 0, 5e6, 1e6},
		{"rent", "Nhà cửa > Thuê nhà", "", "", 4e6, 0, 5e6, 1e6},
		{"refund restores the reserve", "Ăn uống", "", "", 4e6, 1e6, 5e6, 2e6},
		{"above the living plan", "Ăn uống", "", "", 6e6, 0, 4e6, 0},
		{"explicit flexible wins", "Ăn uống", "flexible", "", 4e6, 0, 1e6, 5e6},
		{"coffee", "Ăn uống > Cafe", "", "", 4e6, 0, 1e6, 5e6},
		{"eating out", "Ăn uống > Ăn tiệm", "", "", 4e6, 0, 1e6, 5e6},
		{"clothes", "Trang phục > Quần áo", "", "", 4e6, 0, 1e6, 5e6},
		{"unknown", "Linh tinh", "", "", 4e6, 0, 1e6, 5e6},
		{"card has not reduced cash", "Ăn uống", "", "c", 4e6, 0, 5e6, 5e6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := finance.Empty()
			d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 10e6}
			d.Preferences.Essentials = 5e6
			d.Transactions = []finance.Transaction{{ID: "x", Date: "2026-12-10", Type: "expense", Category: tc.category, Need: tc.need, CardID: tc.card, Amount: tc.amount}}
			if tc.refund > 0 {
				d.Transactions = append(d.Transactions, finance.Transaction{ID: "r", RefundOf: "x", Date: "2026-12-11", Type: "income", Category: tc.category, Amount: tc.refund})
			}
			r := spendingRoom(d, now)
			if *r.Spendable != tc.room || r.Essentials != tc.essential {
				t.Fatalf("spendable %.0f, essentials left %.0f", *r.Spendable, r.Essentials)
			}
			if d.Transactions[0].Need != tc.need {
				t.Fatal("changed the recorded label")
			}
		})
	}
}

func TestAssumedEssentialsAreDisclosed(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, spendZone)
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 20e6}
	d.Preferences.Essentials = 5e6
	d.Transactions = []finance.Transaction{
		{ID: "a", Date: "2026-12-10", Type: "expense", Category: "Khác", Need: "essential", Amount: 2e6},
		{ID: "b", Date: "2026-12-11", Type: "expense", Category: "Ăn uống", Amount: 4e6},
	}
	// Only 3m of the 4m still fits the living plan; the rest is excess.
	r := spendingRoom(d, now)
	if r.EssentialAssumed != 3e6 || r.EssentialUsed != 6e6 || r.flexibleUsed != 0 || *r.Spendable != 14e6 {
		t.Fatalf("%+v", r)
	}
	if text := roomReply(d, now, "mình còn chi được bao nhiêu").Message; !strings.Contains(text, "Đã tính 3.000.000 ₫ chưa gắn nhãn") {
		t.Fatal(text)
	}
	if text := roomReply(d, now, "cuối tháng").Message; strings.Contains(text, "chưa gắn nhãn") {
		t.Fatal(text)
	}
}

func TestRoomWarnsWithoutLivingCosts(t *testing.T) {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, spendZone)
	const q = "mình còn chi được bao nhiêu"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-01", Amount: 10e6}
	reply := roomReply(d, now, q)
	if c := reply.report; *c.Amount != 10e6 || strings.Contains(c.Title, "Có thể chi") || c.Status != "Tạm tính · Chưa trừ sinh hoạt" || !strings.Contains(c.Detail, "chưa phải mức chi an toàn") || !strings.HasSuffix(reply.Message, monthlyLivingPrompt) {
		t.Fatal(reply.Message)
	}
	// The bare answer continues as a trial and deducts the stated living costs.
	_, living := monthlyAnswers([]aiMessage{{"user", q}, {"assistant", reply.Message}, {"user", "4 triệu"}})
	if living == nil || *living != 4e6 {
		t.Fatal(living)
	}
	trial := d
	trial.Preferences.Essentials, trial.Preferences.PlanConfigured = *living, true
	if text := monthlyReply(trial, now, finance.CurrentCash(trial, "2026-12-19")); !strings.Contains(text, "6.000.000 ₫") {
		t.Fatal(text)
	}
	if text := roomReply(d, now, "cuối tháng").Message; strings.Contains(text, "mức chi an toàn") {
		t.Fatal(text)
	}
	// A confirmed zero is an answer, not missing data.
	d.Preferences.PlanConfigured = true
	if c := roomReply(d, now, q).report; !strings.HasPrefix(c.Title, "Có thể chi") || c.Status != "Theo sổ" || strings.Contains(c.Detail, "sinh hoạt") {
		t.Fatal(c)
	}
	// Do not replace a more serious cash-shortage status.
	d.Preferences.PlanConfigured = false
	d.CashOpening.Amount = 0
	if text := roomReply(d, now, q).Message; strings.Contains(text, "mức chi an toàn") {
		t.Fatal(text)
	}
}
