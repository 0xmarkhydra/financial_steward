package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestAIFinanceSummary(t *testing.T) {
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{ID: "private-id", Type: "expense", Amount: 60000, Date: "2026-12-14", Note: "private-note", Category: "private-category"},
		{Type: "expense", Amount: 20000, Date: "2026-12-13"},
		{Type: "income", Amount: 100000, Date: "2026-12-14"},
		{Type: "expense", Amount: 500000, Date: "2026-12-15"},
		{Type: "expense", Amount: 500000, Date: "2026-11-30"},
	}
	d.Debts = []finance.Debt{{Balance: 300000, Name: "private-debt"}}
	d.Receivables = []finance.Receivable{{Amount: 50000, Receipts: []finance.LoanReceipt{{Amount: 10000}}}}
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	raw := aiFinanceSummary(d, now)
	for _, secret := range []string{"private-id", "private-note", "private-category", "private-debt"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("summary leaked %s", secret)
		}
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if got["dateVietnam"] != "2026-12-14" || got["recordedExpenseToday"] != float64(60000) ||
		got["recordedExpenseMonth"] != float64(80000) || got["recordedIncomeToday"] != float64(100000) ||
		got["recordedDebtBalance"] != float64(300000) || got["recordedReceivableBalance"] != float64(40000) {
		t.Fatalf("unexpected summary: %s", raw)
	}
}

func TestUpcomingOutflowsSplitByMonth(t *testing.T) {
	totals := upcomingOutflows([]mcpDeadline{
		{Date: "2026-12-19", Kind: "recurring_estimate", Amount: 10000000},
		{Date: "2026-12-21", Kind: "recurring_estimate", Amount: 2566000},
		{Date: "2026-12-22", Kind: "scheduled_payable", Amount: 1100000},
		{Date: "2026-12-26", Kind: "recurring_estimate", Amount: 3000000},
		{Date: "2027-01-01", Kind: "scheduled_payable", Amount: 8000000},
		{Date: "2026-12-22", Kind: "card_bank_minimum_check", Amount: 100000},
		{Date: "2026-12-22", Kind: "scheduled_receivable", Amount: 200000},
		{Date: "2026-12-22", Kind: "rollover", Amount: 300000},
	})
	if len(totals) != 2 || totals["2026-12"] != 16666000 || totals["2027-01"] != 8000000 {
		t.Fatal(totals)
	}
}

func TestUpcomingReply(t *testing.T) {
	if !upcomingQuestion.MatchString("sắp tới tôi mất bao tiền phải chi") || upcomingQuestion.MatchString("sắp tới tôi cần chi bao nhiêu cho tiền nhà") {
		t.Fatal("wrong expense scope")
	}
	got := upcomingReply([]mcpDeadline{
		{Name: "private", Date: "2026-12-19", Kind: "scheduled_payable", Amount: 2450000},
		{Date: "2027-01-02", Kind: "recurring_estimate", Amount: 300000},
		{Date: "2027-01-02", Kind: "scheduled_receivable", Amount: 500000},
	}, 1)
	for _, want := range []string{"2.750.000 ₫", "19/12", "02/01", "Đã lên lịch", "Ước tính", "thiếu sao kê"} {
		if !strings.Contains(got, want) || strings.Contains(got, "private") {
			t.Fatal(got)
		}
	}
}
