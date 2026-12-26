package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func weekBook(cash float64) (finance.Data, time.Time) {
	d := finance.Empty()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, spendZone) // Thursday
	d.CashOpening = &finance.CashOpening{Date: "2026-11-01", Amount: cash}
	d.PeriodBudgets = []finance.PeriodBudget{{Category: "Ăn uống", Period: "week", Limit: 1400000}}
	add := func(id, date, category string, amount float64) {
		d.Transactions = append(d.Transactions, finance.Transaction{ID: id, Date: date, Category: category, Type: "expense", Amount: amount})
	}
	add("sunday-before", "2026-12-20", "Đi chợ", 300000)
	add("treat", "2026-12-19", "Ăn ngoài", 800000)
	add("early", "2026-12-15", "Đi chợ", 250000)
	add("older", "2026-12-12", "Đi chợ", 300000)
	add("monday", "2026-12-21", "Đi chợ", 600000)
	add("today", "2026-12-24", "Cà phê", 400000)
	d.Transactions = append(d.Transactions, finance.Transaction{ID: "back", RefundOf: "monday", Date: "2026-12-22", Category: "Đi chợ", Type: "income", Amount: 100000})
	return d, now
}

func TestWeeklyBudgetSummary(t *testing.T) {
	d, now := weekBook(50e6)
	text, card := periodBudgetCard(d, d.PeriodBudgets, "", "week", now)
	for _, want := range []string{"đã chi 900.000 ₫, còn 500.000 ₫", "cần 300.000 ₫ cho 3 ngày còn lại", "trung bình 2 tuần", "dành 200.000 ₫ để đi ăn ngoài cuối tuần"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q missing in %s", want, text)
		}
	}
	if card.From != "2026-12-21" || card.Rows[0].Amount != 500000 {
		t.Fatal(card)
	}
	// Never encourage a treat with money that is not there.
	d, now = weekBook(2350000 + 380000)
	d.Budgets = nil
	s := periodBudgetStatuses(d, d.PeriodBudgets, now)[0]
	if s.Spare == nil || *s.Spare != 0 && *s.Spare >= 200000 || s.Bound != "số tiền có thể chi" {
		t.Fatalf("%+v", s)
	}
	d, now = weekBook(50e6)
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 2900000}}
	s = periodBudgetStatuses(d, d.PeriodBudgets, now)[0]
	if *s.Spare != 50000 || s.Bound != "ngân sách tháng Ăn uống" {
		t.Fatalf("%v %+v", *s.Spare, s)
	}
	d, now = weekBook(50e6)
	d.CashOpening = nil
	if text, _ = periodBudgetCard(d, d.PeriodBudgets, "", "week", now); strings.Contains(text, "có thể dành") || !strings.Contains(text, "chưa đối chiếu") {
		t.Fatal(text)
	}
	d, now = weekBook(50e6)
	d.Transactions = d.Transactions[4:]
	if text, _ = periodBudgetCard(d, d.PeriodBudgets, "", "week", now); strings.Contains(text, "Dự kiến cần") || !strings.Contains(text, "166.666 ₫/ngày") {
		t.Fatal(text)
	}
	d, now = weekBook(50e6)
	d.PeriodBudgets[0].Limit = 1000000
	if text, _ = periodBudgetCard(d, d.PeriodBudgets, "", "week", now); !strings.Contains(text, "có thể vượt 200.000 ₫") || strings.Contains(text, "dành") {
		t.Fatal(text)
	}
	d.PeriodBudgets[0].Limit = 800000
	if text, _ = periodBudgetCard(d, d.PeriodBudgets, "", "week", now); !strings.Contains(text, "vượt 100.000 ₫ so với hạn mức") || strings.Contains(text, "Dự kiến") {
		t.Fatal(text)
	}
	d.PeriodBudgets[0].Period = "day"
	if text, _ = periodBudgetCard(d, d.PeriodBudgets, "", "day", now); !strings.Contains(text, "Hôm nay, Ăn uống đã chi 400.000 ₫, còn 400.000 ₫") {
		t.Fatal(text)
	}
}

func TestPeriodBudgetWriteKeepsMonthly(t *testing.T) {
	d := finance.Empty()
	d.Budgets = []finance.Budget{{Category: "Ăn uống", Limit: 5e6}}
	set := func(args map[string]any) error {
		args["requestKey"] = "period-budget"
		_, err := applyMCPWrite(&d, "set_budget", args, "id", "2026-12-24")
		return err
	}
	row := func(label string, amount float64) any { return map[string]any{"category": label, "amount": amount} }
	if err := set(map[string]any{"category": "Ăn uống", "amount": 1.4e6, "period": "week"}); err != nil {
		t.Fatal(err)
	}
	if err := set(map[string]any{"period": "day", "budgets": []any{row("Cafe", 50000), row("Taxi", 100000)}}); err != nil {
		t.Fatal(err)
	}
	if err := set(map[string]any{"category": "Cà phê", "amount": 60000.0, "period": "day"}); err != nil {
		t.Fatal(err)
	}
	if len(d.PeriodBudgets) != 3 || d.PeriodBudgets[1].Limit != 60000 || len(d.Budgets) != 1 || d.Budgets[0].Limit != 5e6 {
		t.Fatal(d.PeriodBudgets, d.Budgets)
	}
	if set(map[string]any{"category": "Taxi", "amount": 1000.0, "period": "year"}) == nil {
		t.Fatal("invalid period accepted")
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := changeCategory(&d, map[string]any{"operation": "rename", "kind": "expense", "fromCategory": "Taxi", "toCategory": "Xe công nghệ", "confirmed": true}, "x"); err != nil || d.PeriodBudgets[2].Category != "Xe công nghệ" {
		t.Fatal(err, d.PeriodBudgets)
	}
}

func TestPeriodBudgetQuestions(t *testing.T) {
	for text, want := range map[string]spendCommand{
		"Ngân sách ăn uống tuần này còn bao nhiêu?": {op: "budgets", period: "week", key: "ăn uống"},
		"Tuần này ăn uống còn bao nhiêu?":           {op: "budgets", period: "week", key: "ăn uống"},
		"Ngân sách tuần này còn bao nhiêu?":         {op: "budgets", period: "week"},
		"Xem ngân sách tuần":                        {op: "budgets", period: "week"},
		"Hôm nay cà phê còn được chi bao nhiêu?":    {op: "budgets", period: "day", key: "cà phê"},
		"Ngân sách ăn uống hôm nay còn bao nhiêu?":  {op: "budgets", period: "day", key: "ăn uống"},
		"Tuần này ăn uống hết bao nhiêu?":           {op: "query", period: "week", key: "ăn uống"},
	} {
		if got, ok := parseSpend(text); !ok || got != want {
			t.Errorf("%s: %+v %v", text, got, ok)
		}
	}
	for _, text := range []string{"Ngân sách tuần trước còn bao nhiêu?", "Hôm nay còn bao nhiêu tiền?", "Tuần này nợ còn bao nhiêu?"} {
		if got, ok := parseSpend(text); ok {
			t.Error(text, got)
		}
	}
}
