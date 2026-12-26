package main

import (
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestZeroPrincipalInstallmentNeedsReconciliationWithoutCountingAsDue(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Vay", Kind: "loan", Original: 1000, Balance: 0, Installments: []finance.Installment{{Date: "2026-12-20", Principal: 1000, Interest: 100, Fee: 20}}}}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2026-12-01", Period: "2026-12", Principal: 1000}}
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	rows := scheduleAsOf(d, now, false, "2026-12-10")
	if len(rows) != 1 || rows[0].Kind != "installment_reconciliation" || rows[0].Amount != 120 {
		t.Fatalf("want unconfirmed interest and fee as reconciliation, got %#v", rows)
	}
	if got := upcomingOutflows(rows)["2026-12"]; got != 0 {
		t.Fatalf("unconfirmed amount counted as spending: %v", got)
	}
	if got := checkPaymentMarkers(rows); !strings.Contains(got, "lãi") || !strings.Contains(got, "phí") {
		t.Fatalf("expected a reconciliation question, got %q", got)
	}
	if got := upcomingReply(rows, 0, "30 ngày"); !strings.Contains(got, "Đối soát lãi, phí theo lịch: Vay") || !strings.Contains(got, "Không cộng vào chi") {
		t.Fatalf("expected a named, non-additive warning, got %q", got)
	}
	card := reportCard("list_upcoming_payments", map[string]any{"deadlines": rows}, d)
	if card.Status != "Cần đối soát" || card.Amount != nil || len(card.Rows) != 1 || !strings.Contains(card.Rows[0].Detail, "Không cộng vào chi") {
		t.Fatalf("card must label the unconfirmed amount, got %#v", card)
	}
	room := calculateRoom(d, now)
	if !room.Incomplete || !strings.Contains(room.question, "Vay") {
		t.Fatalf("budget advice must ask about the unconfirmed cost, got %#v", room)
	}
	d.Payments = append(d.Payments, finance.Payment{DebtID: "loan", Date: "2026-12-15", Period: "2026-12", Interest: 100, Fee: 20})
	if rows := paymentSchedule(d, now, false); len(rows) != 1 || rows[0].Amount != 120 {
		t.Fatalf("future payment cannot settle today's reconciliation: %#v", rows)
	}
	d.Payments = d.Payments[:1]
	d.Payments = append(d.Payments, finance.Payment{DebtID: "loan", Date: "2026-12-05", Period: "2026-12", Interest: 100, Fee: 20})
	if rows := scheduleAsOf(d, now, false, "2026-12-10"); len(rows) != 0 {
		t.Fatalf("fully paid installment should not require a check: %#v", rows)
	}
}

func TestPriorInstallmentUnverifiedFeesBlockBudgetConclusion(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Vay", Kind: "loan", CreatedAt: "2026-01-01", Original: 1000, Balance: 0, Installments: []finance.Installment{{Date: "2026-11-20", Principal: 1000, Interest: 100, Fee: 20}}}}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2026-11-01", Period: "2026-11", Principal: 1000}}
	room := calculateRoom(d, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if !room.Incomplete || !strings.Contains(room.question, "Vay") {
		t.Fatalf("unverified previous installment must not yield complete advice: %#v", room)
	}
	d.Payments = append(d.Payments, finance.Payment{DebtID: "loan", Date: "2026-11-20", Period: "2026-11", Interest: 100, Fee: 20})
	if room := calculateRoom(d, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)); room.Incomplete {
		t.Fatalf("fully recorded interest and fees should not block: %#v", room)
	}
}
