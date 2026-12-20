package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

var deleteGoalQuestion = regexp.MustCompile(`^(xóa|xoá|xoa) mục tiêu (tiết kiệm )?(.+)$`)
var savingsQuestion = regexp.MustCompile(`^(xem |cho (tôi|mình) xem )?(tiến độ |các )?(tiến độ tiết kiệm|mục tiêu tiết kiệm|tiết kiệm được bao nhiêu|đã tiết kiệm được bao nhiêu)( của (tôi|mình))?( hiện tại| đến đâu rồi)?$`)

func changeGoal(d *finance.Data, args map[string]any, id, today string) (finance.SavingsGoal, error) {
	name, _ := args["name"].(string)
	op, _ := args["operation"].(string)
	target, _ := args["target"].(float64)
	amount, _ := args["amount"].(float64)
	date, _ := args["dueDate"].(string)
	name = strings.Join(strings.Fields(name), " ")
	g := finance.SavingsGoal{ID: id, Name: name}
	index := slices.IndexFunc(d.SavingsGoals, func(row finance.SavingsGoal) bool { return strings.EqualFold(row.Name, name) })
	if op == "create" {
		if index >= 0 {
			return g, fmt.Errorf("Đã có mục tiêu %s. Bạn muốn góp thêm hay sửa mục tiêu này?", name)
		}
	} else {
		if index < 0 {
			return g, fmt.Errorf("Chưa tìm thấy mục tiêu %s. Bạn muốn xem danh sách mục tiêu không?", name)
		}
		g = d.SavingsGoals[index]
	}
	if date != "" && date < today {
		return g, fmt.Errorf("Hạn mới đã qua. Bạn muốn đặt hạn ngày nào?")
	}
	if op != "delete" && args["confirmed"] != nil {
		return g, fmt.Errorf("Chỉ dùng xác nhận khi xóa mục tiêu.")
	}
	switch op {
	case "create", "edit":
		if target <= 0 && (args["target"] != nil || op == "create") {
			return g, fmt.Errorf("Bạn muốn tiết kiệm tổng cộng bao nhiêu?")
		}
		if op == "edit" && args["amount"] != nil {
			return g, fmt.Errorf("Bạn muốn góp thêm hay rút bớt bao nhiêu?")
		}
		if op == "edit" && target == 0 && date == "" {
			return g, fmt.Errorf("Bạn muốn đổi số tiền mục tiêu hay ngày cần đạt?")
		}
		if target > 0 {
			g.Target = target
		}
		if date != "" {
			g.DueDate = date
		}
		if op == "create" {
			g.Saved = amount
		}
	case "add", "withdraw":
		if amount <= 0 || date != "" || args["target"] != nil {
			return g, fmt.Errorf("Bạn muốn thay đổi bao nhiêu tiền trong mục tiêu này?")
		}
		if op == "withdraw" {
			if amount > g.Saved {
				return g, fmt.Errorf("Mục tiêu %s chỉ có %s. Bạn muốn rút bao nhiêu?", g.Name, vnd(g.Saved))
			}
			amount = -amount
		}
		g.Saved += amount
	case "delete":
		if args["confirmed"] != true || args["amount"] != nil || date != "" || args["target"] != nil {
			return g, fmt.Errorf("Cần xác nhận xóa riêng mục tiêu %s.", name)
		}
	default:
		return g, fmt.Errorf("Bạn muốn thay đổi mục tiêu thế nào?")
	}
	next := *d
	next.SavingsGoals = slices.Clone(d.SavingsGoals)
	if index < 0 {
		next.SavingsGoals = append(next.SavingsGoals, g)
	} else if op == "delete" {
		next.SavingsGoals = slices.Delete(next.SavingsGoals, index, index+1)
	} else {
		next.SavingsGoals[index] = g
	}
	if err := next.Validate(); err != nil {
		return g, fmt.Errorf("Kiểm tra tên, hạn và số tiền của mục tiêu.")
	}
	d.SavingsGoals = next.SavingsGoals
	return g, nil
}

func goalProgress(g finance.SavingsGoal, today string) string {
	left := g.Target - g.Saved
	text := "Đã dành " + vnd(g.Saved) + " / " + vnd(g.Target)
	if left <= 0 {
		return text + " · Đã đạt"
	}
	text += fmt.Sprintf(" · %.0f%% · Còn thiếu %s", math.Floor(100*g.Saved/g.Target), vnd(left))
	if g.DueDate != "" {
		end, _ := time.Parse(time.DateOnly, g.DueDate)
		start, _ := time.Parse(time.DateOnly, today)
		days := 1 + (end.Unix()-start.Unix())/86400
		text += " · Hạn " + end.Format("02/01/2006")
		if days <= 0 {
			return text + " · Quá hạn"
		}
		text += " · " + vnd(math.Ceil(left/float64(days))) + "/ngày"
	}
	return text
}

func savingsCard(goals []finance.SavingsGoal, today string) financeCard {
	var saved float64
	c := financeCard{Version: 1, Type: "savings", Currency: "VND", Title: "Đã dành cho mục tiêu", Status: "Tiết kiệm", Date: today, Detail: "Tiền dành riêng vẫn thuộc số dư và không tính vào số có thể chi. Mức mỗi ngày tính cả hôm nay và ngày đến hạn."}
	for _, g := range goals {
		saved += g.Saved
		c.Rows = append(c.Rows, cardRow{g.Name, g.Saved, "Mục tiêu " + strings.TrimPrefix(goalProgress(g, today), "Đã dành "+vnd(g.Saved)+" / ")})
	}
	if len(goals) == 0 {
		c.Detail = "Chưa có mục tiêu. Thử nhắn “Tạo mục tiêu du lịch 10 triệu”."
	}
	c.Amount = &saved
	return c
}

// A snapshot of what is affordable now, not a forecast of future income.
func savingsNotice(d finance.Data, now time.Time) *financeCard {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	week := now.AddDate(0, 0, 7).Format(time.DateOnly)
	var upcoming, overdue []finance.SavingsGoal
	for _, g := range d.SavingsGoals {
		if g.Saved >= g.Target || g.DueDate == "" || g.DueDate > week {
			continue
		}
		if g.DueDate < today {
			overdue = append(overdue, g)
		} else {
			upcoming = append(upcoming, g)
		}
	}
	c := financeCard{Version: 1, Type: "savings", Currency: "VND", Date: today}
	if len(upcoming) == 0 {
		if len(overdue) == 0 {
			return nil
		}
		g := slices.MaxFunc(overdue, func(a, b finance.SavingsGoal) int { return strings.Compare(a.DueDate, b.DueDate) })
		if g.DueDate < now.AddDate(0, 0, -1).Format(time.DateOnly) && now.Weekday() != time.Sunday {
			return nil
		}
		c.Status = "Đã quá hạn"
		c.Title = g.Name
		c.Rows = []cardRow{{"Còn thiếu", g.Target - g.Saved, ""}}
		c.Detail = "Bạn đã dành thêm tiền hay muốn đổi ngày hoàn thành?"
		return &c
	}
	slices.SortStableFunc(upcoming, func(a, b finance.SavingsGoal) int { return strings.Compare(a.DueDate, b.DueDate) })
	first := upcoming[0]
	due, _ := time.Parse(time.DateOnly, first.DueDate)
	c.Status = "Sắp đến hạn · " + due.Format("02/01")
	if first.DueDate == today {
		c.Status = "Đến hạn hôm nay"
	}
	c.Title = first.Name
	left := first.Target - first.Saved
	c.Rows = []cardRow{{"Còn thiếu", left, ""}}
	total := left
	for _, g := range upcoming[1:] {
		total += g.Target - g.Saved
	}
	if len(upcoming) > 1 {
		c.Title = fmt.Sprintf("%d mục tiêu · Gần nhất: %s", len(upcoming), first.Name)
		c.Rows = append(c.Rows, cardRow{fmt.Sprintf("Cả %d mục tiêu trong 7 ngày tới", len(upcoming)), total, "Đã gồm khoản trên"})
	}
	r := calculateRoom(d, now)
	switch {
	case r.Cash == nil:
		c.Detail = "Chưa có số dư tổng để tính phần có thể dành thêm. Bạn muốn cập nhật số dư không?"
	case r.StatementCheck:
		c.Detail = "Cần đối chiếu số dư thẻ trước khi góp thêm. Sao kê tháng này còn phải trả bao nhiêu?"
	case r.Spendable == nil:
		c.Detail = "Cần kiểm tra lịch trả trước khi dành thêm tiền. " + r.question
	default:
		net := *r.Left
		through := upcoming[len(upcoming)-1].DueDate
		note := "Sau các khoản phải trả, thiết yếu và dự phòng"
		if through[:7] != today[:7] {
			// The monthly cash room stops before these deadlines. Never count expected income.
			lastDue, _ := time.Parse(time.DateOnly, through)
			var dueNext float64
			for _, row := range paymentSchedule(d, now, false) {
				if row.Date < through[:7]+"-01" || row.Date > through {
					continue
				}
				if question := checkPaymentMarkers([]mcpDeadline{row}); question != "" {
					c.Detail = "Cần kiểm tra lịch đầu tháng trước khi dành thêm tiền. " + question
					return &c
				}
				if outflowLabels[row.Kind] != "" {
					dueNext += row.Amount
				}
			}
			for _, debt := range d.Debts {
				if debt.Kind == "card" && debt.Balance > 0 && debt.DueDay <= lastDue.Day() {
					if _, ok := finance.CardStatementFor(debt, through[:7]); !ok {
						c.Detail = "Cần kiểm tra sao kê đầu tháng. Khoản tối thiểu và ngày đến hạn của thẻ là bao nhiêu?"
						return &c
					}
				}
			}
			if dueNext > 0 {
				c.Rows = append(c.Rows, cardRow{"Phải trả đầu tháng", dueNext, "Đã trừ trước khi tính tiền có thể dành"})
				net -= dueNext
			}
			note = "Đã xét lịch trả đến " + through[8:] + "/" + through[5:7] + ". Chưa trừ sinh hoạt ngoài lịch tháng tới."
		}
		if r.StatementExtra > 0 {
			note += " · Chỉ trả tối thiểu thẻ"
		}
		c.Rows = append(c.Rows, cardRow{"Có thể chi hiện tại", max(0, net), note})
		if r.StatementExtra > 0 {
			net -= r.StatementExtra
			c.Rows = append(c.Rows, cardRow{"Sau khi trả hết sao kê tháng này", max(0, net), "Đã trừ thêm " + vnd(r.StatementExtra)})
			c.Detail = "Nếu trả hết sao kê tháng này, còn " + vnd(max(0, net)) + " để góp. Chỉ trả tối thiểu có thể phát sinh lãi. "
		}
		available := max(0, net)
		if total > available {
			if net < 0 {
				c.Detail += "Trước khi góp, đã thiếu " + vnd(-net) + " cho các khoản dự trù. "
			}
			c.Detail += "Tính cả mục tiêu, còn thiếu " + vnd(total-net) + ". "
			// Group equal deadlines: order in the book is not a user preference.
			var needed float64
			for i, g := range upcoming {
				needed += g.Target - g.Saved
				if needed <= available || i+1 < len(upcoming) && upcoming[i+1].DueDate == g.DueDate {
					continue
				}
				date := g.DueDate[8:] + "/" + g.DueDate[5:7]
				c.Status = "Có nguy cơ trễ · " + date
				if len(upcoming) > 1 {
					c.Detail += "Nếu ưu tiên hạn gần, "
					if i > 0 && upcoming[i-1].DueDate == g.DueDate {
						c.Detail += "chưa đủ tiền cho tất cả mục tiêu cùng hạn " + date + ". Bạn muốn ưu tiên mục tiêu nào?"
					} else {
						c.Detail += g.Name + " là mục tiêu đầu tiên thiếu tiền (" + vnd(needed-available) + "). Bạn muốn đổi thứ tự ưu tiên không?"
					}
				} else {
					c.Detail += "Bạn muốn giảm số tiền hay dời hạn?"
				}
				break
			}
		} else {
			c.Detail += "Bạn đã dành thêm cho " + first.Name + " chưa?"
		}
	}
	return &c
}

func savingsReport(d finance.Data, now time.Time) financeCard {
	c := savingsCard(d.SavingsGoals, now.In(spendZone).Format(time.DateOnly))
	if n := savingsNotice(d, now); n != nil {
		c.Detail += "\n" + n.Status + " · " + n.Title + ". " + n.Detail
	}
	return c
}
