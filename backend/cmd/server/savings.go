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
	c := financeCard{Version: 1, Type: "savings", Currency: "VND", Title: "Đã dành cho mục tiêu", Status: "Tiết kiệm", Date: today, Detail: "Tiền vẫn thuộc số dư, đã trừ khỏi số có thể chi. Mức mỗi ngày tính cả hôm nay và ngày đến hạn."}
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
