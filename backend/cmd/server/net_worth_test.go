package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
)

func TestDebtOverviewCutoff(t *testing.T) {
	d := finance.Data{Debts: []finance.Debt{
		{ID: "a", Name: "Lan", Balance: 0, APR: 12},
		{Name: "Thẻ A", Kind: "card", Balance: 500, APR: 12},
		{Name: "Đã trả", APR: 45},
		{Name: "Chưa vay", CreatedAt: "2026-12-03", Balance: 800, APR: 55},
		{Name: "Góp", Original: 1000, Balance: 700, InterestExpected: 30},
		{Name: "Hà", Balance: 600},
	}, Payments: []finance.Payment{{DebtID: "a", Date: "2026-12-02", Principal: 300}}}
	r := debtOverview(d, "2026-12-01")
	if *r.report.Amount != 2100 || len(r.report.Rows) != 4 || !strings.Contains(r.Message, "Lan, Thẻ A (12%/năm)") || !strings.Contains(r.Message, "1 khoản chỉ có lãi ước tính") || !strings.Contains(r.Message, "1 khoản chưa rõ") {
		t.Fatal(r.Message)
	}
}
