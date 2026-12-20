package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var recurringIntent = regexp.MustCompile(`(?:hàng|hằng|mỗi) (?:ngày|tuần|tháng|năm)|định kỳ`)

var frequencies = map[string]string{"daily": "ngày", "weekly": "tuần", "monthly": "tháng", "yearly": "năm"}

// Materialize bounded schedules once. Calendar, forecast and settlement keep
// using the same independent cash plans, never a background money movement.
func scheduleSeries(d *finance.Data, first finance.CashPlan, freq string, count int, today string) (any, error) {
	if frequencies[freq] == "" {
		return nil, fmt.Errorf("schedule: Bạn muốn lặp mỗi ngày, tuần, tháng hay năm?")
	}
	if count < 2 || count > 120 {
		return nil, fmt.Errorf("schedule: Bạn muốn lặp trong bao nhiêu kỳ, tính cả kỳ đầu (2–120 kỳ)?")
	}
	start, err := time.Parse(time.DateOnly, first.DueDate)
	if err != nil || first.DueDate < today {
		return nil, fmt.Errorf("schedule: Kỳ đầu từ hôm nay trở đi là ngày nào?")
	}
	occupied := map[string]bool{}
	for _, p := range d.CashPlans {
		if p.Status != "cancelled" && p.Direction == first.Direction && spendKey(p.Title) == spendKey(first.Title) {
			occupied[p.DueDate] = true
		}
	}
	rows := make([]finance.CashPlan, count)
	for i := range rows {
		p := first
		p.SeriesID = first.ID
		if i > 0 {
			p.ID = fmt.Sprintf("%s-%d", first.ID, i+1)
		}
		switch freq {
		case "daily", "weekly":
			step := 1
			if freq == "weekly" {
				step = 7
			}
			p.DueDate = start.AddDate(0, 0, step*i).Format(time.DateOnly)
		case "monthly", "yearly":
			step := 1
			if freq == "yearly" {
				step = 12
			}
			month := time.Date(start.Year(), start.Month()+time.Month(step*i), 1, 0, 0, 0, 0, time.UTC)
			p.DueDate = finance.DueInMonth(month, start.Day())
		}
		if occupied[p.DueDate] {
			return nil, fmt.Errorf("schedule: Đã có lịch cùng tên ngày %s. Bạn muốn kiểm tra lịch đó trước không?", p.DueDate)
		}
		rows[i] = p
	}
	next := *d
	next.CashPlans = append(d.CashPlans[:len(d.CashPlans):len(d.CashPlans)], rows...)
	if err := next.Validate(); err != nil {
		return nil, err
	}
	*d = next
	return rows, nil
}

func seriesSummary(rows []finance.CashPlan, args map[string]any) string {
	first, last := rows[0].DueDate, rows[0].DueDate
	for _, p := range rows {
		first = min(first, p.DueDate)
		last = max(last, p.DueDate)
	}
	format := func(day string) string { t, _ := time.Parse(time.DateOnly, day); return t.Format("02/01/2006") }
	parts := []string{fmt.Sprintf("%d kỳ", len(rows))}
	if freq, ok := args["frequency"].(string); ok {
		parts = append(parts, "Mỗi "+frequencies[freq])
	}
	dates := format(first)
	if last != first {
		dates += " – " + format(last)
	}
	return strings.Join(append(parts, dates, "Số dư không đổi"), " · ")
}

func remainingPlanText(p finance.CashPlan) string {
	label := "Còn phải trả "
	if p.Direction == "in" {
		label = "Còn chờ nhận "
	}
	return label + vnd(p.Amount) + " · " + p.DueDate
}
