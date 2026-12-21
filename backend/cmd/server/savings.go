package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

var deleteGoalQuestion = regexp.MustCompile(`^(xóa|xoá|xoa) mục tiêu (tiết kiệm )?(.+)$`)
var savingsQuestion = regexp.MustCompile(`^(xem |cho (tôi|mình) xem )?(tiến độ |các )?(tiến độ tiết kiệm|mục tiêu tiết kiệm|tiết kiệm được bao nhiêu|đã tiết kiệm được bao nhiêu)( của (tôi|mình))?( hiện tại| đến đâu rồi)?$`)

var monthlyGoalQuestion = regexp.MustCompile(`^(mỗi tháng (mình |tôi |em )?|(mình |tôi |em )?mỗi tháng )(cần |nên )?(góp|để dành|tiết kiệm)( thêm)? bao nhiêu( tiền)? (để kịp|để đạt|cho) (tất cả |các |những )?mục tiêu( tiết kiệm)?( của mình)?$`)

const monthlyGoalTitle = "Mức góp đều mỗi tháng"
const goalCashPrompt = "Để tính thử lần góp đầu, bạn đang có tổng cộng bao nhiêu tiền mặt và tiền trong tài khoản, kể cả tiền đã để riêng?"
const goalIncomePrompt = "Tháng sau bạn dự kiến nhận bao nhiêu thu nhập sau thuế, không tính tiền vay? Nếu không có thu nhập, bạn trả lời 0 đồng nhé."
const goalIncomeRow = "Thu nhập tháng sau tính thử"
const goalCashRow = "Số dư tính thử"
const goalReserveRow = "Dự phòng tính thử"
const goalReservePrompt = "Ngoài tiền dành cho mục tiêu, bạn muốn giữ lại bao nhiêu để dự phòng tháng này? Nếu không cần, bạn trả lời 0 đồng nhé."
const goalLivingRow = "Sinh hoạt tính thử"
const goalLivingPrompt = "Để kiểm tra mức có thể góp ngay, cả tháng này bạn cần bao nhiêu cho sinh hoạt thiết yếu ngoài các khoản trong lịch trả, gồm cả phần đã chi?"

var firstContributionTrial = regexp.MustCompile(`^(?:nếu |giả sử )?tháng này (?:mình |tôi )?(?:chỉ )?(?:góp|để dành)(?: được)? (.+?) thì sao$`)

func goalTrial(question string, prior *financeCard, now time.Time) *float64 {
	if prior == nil || prior.Type != "savings" || prior.Title != monthlyGoalTitle || prior.Date != now.In(spendZone).Format(time.DateOnly) {
		return nil
	}
	if m := firstContributionTrial.FindStringSubmatch(question); m != nil {
		if n, ok := chatVND(m[1], true); ok {
			return &n
		}
	}
	return nil
}

func goalFollowup(text string, prior *financeCard, now time.Time) map[string]any {
	if prior == nil || prior.Type != "savings" || prior.Title != monthlyGoalTitle && prior.Title != "Đã dành cho mục tiêu" {
		return nil
	}
	args := map[string]any{"view": "monthly"}
	q := normalizedQuestion(text)
	if first := goalTrial(q, prior, now); first != nil {
		args["firstContribution"] = *first
	} else {
		if strings.HasSuffix(prior.Detail, goalIncomePrompt) && (q == "tháng sau không có thu nhập" || q == "không có thu nhập") {
			q = "0"
		}
		n, ok := chatVND(q, true)
		if !ok || strings.ContainsAny(text, "?？") {
			return nil
		}
		switch {
		case strings.HasSuffix(prior.Detail, goalIncomePrompt):
			args["trialIncome"] = n
		case strings.HasSuffix(prior.Detail, goalCashPrompt):
			args["trialCash"] = n
		case strings.HasSuffix(prior.Detail, goalLivingPrompt):
			args["trialEssentials"] = n
		case strings.HasSuffix(prior.Detail, goalReservePrompt):
			args["trialReserve"] = n
		default:
			return nil
		}
	}
	if prior.Title != monthlyGoalTitle {
		return args
	}
	for _, row := range prior.Rows {
		switch row.Label {
		case goalIncomeRow:
			args["trialIncome"] = row.Amount
		case goalCashRow:
			args["trialCash"] = row.Amount
		case goalReserveRow:
			args["trialReserve"] = row.Amount
		case goalLivingRow:
			args["trialEssentials"] = row.Amount
		case "Thử góp tháng này":
			if args["firstContribution"] == nil {
				args["firstContribution"] = row.Amount
			}
		}
	}
	return args
}

// Retain untouched card periods. trialGoalPlan validates the merged rows against the ledger.
func mergeSavingsTrial(previous, changes map[string]any) map[string]any {
	merged := maps.Clone(previous)
	maps.Copy(merged, changes)
	updates, _ := changes["cardMinimums"].([]any)
	if len(updates) == 0 {
		return merged
	}
	old, _ := previous["cardMinimums"].([]any)
	rows := slices.Clone(old)
	seen := map[int]bool{}
	for _, item := range updates {
		update, _ := item.(map[string]any)
		name, _ := update["card"].(string)
		i := slices.IndexFunc(old, func(raw any) bool {
			row := raw.(map[string]any)
			return row["month"] == update["month"] && spendKey(row["card"].(string)) == spendKey(name)
		})
		if i < 0 || seen[i] {
			rows = append(rows, item)
			continue
		}
		seen[i] = true
		row := maps.Clone(old[i].(map[string]any))
		maps.Copy(row, update)
		rows[i] = row
	}
	merged["cardMinimums"] = rows
	return merged
}

func monthlyGoalArgs(args map[string]any) (*float64, bool) {
	if args["view"] != "monthly" {
		return nil, false
	}
	var first *float64
	for key, v := range args {
		if key == "view" || key == "cardMinimums" {
			continue
		}
		n, ok := v.(float64)
		if !ok || n < 0 || n > 9e15 || math.Trunc(n) != n {
			return nil, false
		}
		switch key {
		case "firstContribution":
			first = &n
		case "trialCash", "trialEssentials", "trialReserve", "trialIncome":
		default:
			return nil, false
		}
	}
	return first, true
}

func trialGoalPlan(d finance.Data, now time.Time, first *float64, args map[string]any) (financeCard, bool) {
	cash, hasCash := args["trialCash"].(float64)
	living, hasLiving := args["trialEssentials"].(float64)
	reserve, hasReserve := args["trialReserve"].(float64)
	if hasCash {
		d.CashOpening = nil
		d = withTrialCash(d, now, &cash)
	}
	if hasLiving {
		d.Preferences.Essentials = living
	}
	if hasReserve {
		d.Preferences.ReservePercent = 0
		d.Preferences.Reserve = reserve
	}
	next := d
	var rows []cardRow
	if raw, supplied := args["cardMinimums"]; supplied {
		items, ok := raw.([]any)
		if !ok || len(items) == 0 || len(items) > 60 {
			return financeCard{}, false
		}
		// Substitute only next month's schedule. Current statements and cash remain intact.
		next.Debts = slices.Clone(d.Debts)
		next.CashPlans = slices.Clone(d.CashPlans)
		for _, item := range items {
			row, _ := item.(map[string]any)
			values := maps.Clone(row)
			date, dated := values["dueDate"]
			delete(values, "dueDate")
			if _, valid := trialMinimums(next, now, []any{values}, 1); !valid {
				return financeCard{}, false
			}
			month := values["month"].(string)
			due, note := month+"-01", "Chưa rõ hạn, tạm giữ từ đầu tháng"
			if dated {
				due, _ = date.(string)
				if _, err := time.Parse(time.DateOnly, due); err != nil || !strings.HasPrefix(due, month+"-") {
					return financeCard{}, false
				}
				note = "Hạn tính thử " + due[8:] + "/" + due[5:7]
			}
			card := namedDebts(next, spendKey(values["card"].(string)), true)[0]
			next.Debts = slices.DeleteFunc(next.Debts, func(v finance.Debt) bool { return v.ID == card.ID })
			n := values["amount"].(float64)
			if n > 0 {
				next.CashPlans = append(next.CashPlans, finance.CashPlan{Title: card.Name, Amount: n, DueDate: due, Direction: "out", Status: "planned"})
			}
			rows = append(rows, cardRow{"Tối thiểu tháng sau · " + card.Name, n, note + " · Chưa ghi thanh toán"})
		}
	}
	c := goalPlan(d, next, now, first, goalBudgetQuestion(d.Preferences, hasLiving, hasReserve), args)
	c.Rows = append(c.Rows, rows...)
	if income, ok := args["trialIncome"].(float64); ok {
		c.Rows = append(c.Rows, cardRow{goalIncomeRow, income, "Sau thuế, không gồm tiền vay. Chưa lưu."})
	}
	if hasCash {
		c.Rows = append(c.Rows, cardRow{goalCashRow, cash, "Gồm tiền đã để riêng. Chưa lưu."})
	}
	if hasLiving {
		c.Rows = append(c.Rows, cardRow{goalLivingRow, living, "Cả tháng, ngoài các khoản theo lịch. Chưa lưu."})
	}
	if hasReserve {
		c.Rows = append(c.Rows, cardRow{goalReserveRow, reserve, "Ngoài mục tiêu tiết kiệm. Chưa lưu."})
	}
	return c, true
}

func monthlyGoalPlan(d finance.Data, now time.Time, first *float64) financeCard {
	return goalPlan(d, d, now, first, goalBudgetQuestion(d.Preferences, false, false), nil)
}

func goalBudgetQuestion(p finance.Preferences, living, reserve bool) string {
	if !p.PlanConfigured {
		if !living && p.Essentials == 0 {
			return goalLivingPrompt
		}
		if !reserve && p.Reserve == 0 {
			return goalReservePrompt
		}
	}
	return ""
}

// Contributions arrive at the start of each month, including one today.
// Each deadline must be covered by then, not just by the final month.
func goalPlan(d, nextBook finance.Data, now time.Time, first *float64, missingBudget string, args map[string]any) financeCard {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	c := financeCard{Version: 1, Type: "savings", Currency: "VND", Date: today, Title: monthlyGoalTitle, Status: "Ưu tiên hạn gần"}
	due := map[string]float64{}
	var dates []string
	missing, late := 0, 0
	var question string
	for _, g := range d.SavingsGoals {
		left := g.Target - g.Saved
		if left <= 0 {
			continue
		}
		if g.DueDate == "" {
			missing++
			continue
		}
		if g.DueDate < today {
			late++
			continue
		}
		if due[g.DueDate] == 0 {
			dates = append(dates, g.DueDate)
		}
		due[g.DueDate] += left
	}
	slices.Sort(dates)
	if len(dates) == 0 {
		c.Detail = "Không có mục tiêu còn thiếu tiền với hạn từ hôm nay."
	} else {
		var total, monthly float64
		var peak string
		for _, date := range dates {
			end, _ := time.Parse(time.DateOnly, date)
			count := 12*(end.Year()-now.Year()) + int(end.Month()-now.Month()) + 1
			total += due[date]
			if n := math.Ceil(total / float64(count)); n > monthly {
				monthly = n
				peak = end.Format("02/01/2006")
			}
		}
		c.Amount = &monthly
		c.Rows = append(c.Rows, cardRow{"Tổng còn cần góp", total, "Đã trừ tiền dành riêng"})
		left := monthly
		for _, date := range dates {
			if left <= 0 {
				break
			}
			n := min(left, due[date])
			if len(c.Rows) <= 5 {
				c.Rows = append(c.Rows, cardRow{"Hạn " + date[8:] + "/" + date[5:7] + "/" + date[:4], n, "Theo phương án góp đều"})
			} else {
				c.More++
			}
			left -= n
		}
		c.Detail = "Góp lần đầu hôm nay, sau đó vào đầu tháng, ưu tiên hạn gần và dừng khi đủ. Mốc quyết định mức góp: " + peak + ". Chưa ghi sổ."
		room := spendingRoomWithNext(d, nextBook, now)
		var cash *float64
		switch {
		case room.Cash == nil:
			question = goalCashPrompt
		case room.Incomplete:
			question = room.question
		case room.EarlyQuestion != "":
			question = room.EarlyQuestion
		case room.StatementCheck:
			c.Detail += " Cần đối chiếu sao kê trước khi góp."
		case missingBudget != "":
			question = missingBudget
		default:
			available := *room.Left - room.StatementExtra
			c.Rows = append(c.Rows, cardRow{"Có thể dành ngay", max(0, available), "Giữ dự phòng, thiết yếu và tiền trả các khoản đã biết"})
			cash = &available
			if first == nil && available < monthly {
				n := max(0, available)
				first = &n
				c.Detail += " Để góp ngay và giữ đủ các khoản dự trù, còn thiếu " + vnd(monthly-available) + "."
			}
		}
		initial := min(monthly, total)
		nextContribution := min(monthly, total-initial)
		if first != nil {
			initial = min(*first, total)
			c.Rows = append(c.Rows, cardRow{"Thử góp tháng này", initial, "Không thay đổi mục tiêu"})
			if cash != nil && initial > max(0, *cash) {
				c.Detail += " Mức thử vượt tiền có thể dành ngay " + vnd(initial-max(0, *cash)) + "."
			}
			var required, next, miss float64
			var firstMiss string
			for _, date := range dates {
				end, _ := time.Parse(time.DateOnly, date)
				months := 12*(end.Year()-now.Year()) + int(end.Month()-now.Month())
				required += due[date]
				if months == 0 {
					if required > initial {
						if firstMiss == "" {
							firstMiss = end.Format("02/01/2006")
						}
						miss = required - initial
					}
				} else {
					next = max(next, math.Ceil((required-initial)/float64(months)))
				}
			}
			nextContribution = min(next, total-initial)
			if miss > 0 {
				nextContribution = 0
				c.Rows = append(c.Rows, cardRow{"Cần bù trong tháng này", miss, "Để kịp các hạn tháng này"})
				c.Detail += " Nếu góp " + vnd(initial) + ", không kịp hạn " + firstMiss + ". Tăng mức góp từ tháng sau sẽ quá muộn."
				if question == "" {
					question = "Bạn muốn điều chỉnh hạn nào?"
				}
			} else {
				c.Rows = append(c.Rows, cardRow{"Mỗi tháng từ tháng sau", next, "Góp đầu tháng, dừng khi đủ"})
				c.Detail += " Nếu góp " + vnd(initial) + " tháng này, từ tháng sau cần " + vnd(next) + "/tháng."
			}
		}
		if cash != nil && nextContribution > 0 {
			start := now.AddDate(0, 0, 1-now.Day()).AddDate(0, 1, 0)
			dueNext, ask := futureOutflow(paymentsThrough(nextBook, today), start, today, nil)
			if ask != "" {
				c.Detail += " Chưa thể kiểm tra khả năng góp tháng sau. " + ask
			} else {
				p := d.Preferences
				var payday string
				for _, plan := range d.CashPlans {
					if plan.Direction == "in" && plan.Status == "planned" && strings.HasPrefix(plan.DueDate, start.Format("2006-01")) && salaryTitle.MatchString(spendKey(plan.Title)) && (payday == "" || plan.DueDate < payday) {
						payday = plan.DueDate
					}
				}
				if payday > start.Format(time.DateOnly) && initial <= *cash && args["trialIncome"] != float64(0) {
					var bills float64
					for _, row := range nextMonthPayments(nextBook, now)["deadlines"].([]mcpDeadline) {
						if row.Date < payday && outflowLabels[row.Kind] != "" {
							bills += row.Amount
						}
					}
					// EarlyDue is already set aside in cash. Keep it reserved even if payday comes first.
					need := nextContribution + max(0, bills-room.EarlyDue)
					c.Rows = append(c.Rows, cardRow{"Cần giữ thêm trước ngày lương", need, "Góp ngày 01 và khoản đến hạn trước " + payday[8:] + "/" + payday[5:7] + ", trừ hóa đơn đã dự trù. Chưa gồm sinh hoạt tháng sau."})
					if gap := need - (*cash - initial); gap > 0 {
						c.Detail += " Nếu chưa có khoản thu khác, sau lần góp này bạn còn thiếu " + vnd(gap) + " trước ngày lương dự kiến " + payday[8:] + "/" + payday[5:7] + ". Kiểm tra hạn mục tiêu trước khi đổi ngày góp."
					}
				}
				income, trial := args["trialIncome"].(float64)
				if trial {
					p.SetMonthlyIncome(income)
				}
				cost := nextContribution + dueNext + p.Essentials
				required := cost + p.Reserve
				note := "Gồm mức góp, lịch trả đã biết, sinh hoạt và dự phòng như tháng này"
				if p.ReservePercent == 100 {
					c.Detail += " Giữ lại 100% thu nhập thì không thể góp từ lương tháng sau. Cần giảm tỷ lệ hoặc dùng nguồn tiền khác."
				} else {
					if p.ReservePercent > 0 {
						// The reserve grows with income. Solve for income after retaining that share.
						required = math.Ceil(cost * 100 / float64(100-p.ReservePercent))
						note = fmt.Sprintf("Gồm mức góp, lịch trả, sinh hoạt và giữ lại %d%% thu nhập", p.ReservePercent)
					}
					c.Rows = append(c.Rows, cardRow{"Thu nhập cần tháng sau", required, note})
					if trial || p.MonthlyIncome > 0 || p.PlanConfigured {
						if gap := required - p.MonthlyIncome; gap > 0 {
							c.Rows = append(c.Rows, cardRow{"Thiếu so với thu nhập tháng sau", gap, "Chưa dùng số dư chuyển sang"})
							if p.ReservePercent > 0 {
								c.Rows = append(c.Rows, cardRow{"Thiếu sau khi giữ dự phòng", cost + p.Reserve - p.MonthlyIncome, "Nếu giữ nguyên thu nhập. Không cộng với phần thu nhập cần tăng."})
							}
							c.Detail += " Thu nhập dự kiến tháng sau thấp hơn mức cần " + vnd(gap) + ". Nếu không dùng tiền tích lũy, bạn có thể lùi hạn hoặc giảm mục tiêu."
						}
					} else {
						question = goalIncomePrompt
					}
				}
			}
		}
	}
	if missing+late > 0 {
		c.Status = "Chỉ tính mục tiêu còn hạn"
		c.Detail += fmt.Sprintf(" Chưa tính %d mục tiêu quá hạn và %d mục tiêu chưa có hạn.", late, missing)
		if question == "" {
			question = "Bạn muốn đặt hạn nào?"
		}
	}
	if question != "" {
		c.Detail += " " + question
	}
	return c
}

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
	r := spendingRoom(d, now)
	missingBudget := goalBudgetQuestion(d.Preferences, false, false)
	switch {
	case r.Cash == nil:
		c.Detail = "Chưa có số dư tổng. " + goalCashPrompt
	case r.StatementCheck:
		c.Detail = "Cần đối chiếu số dư thẻ trước khi góp thêm. Sao kê tháng này còn phải trả bao nhiêu?"
	case r.EarlyQuestion != "" && !r.Incomplete:
		c.Detail = r.EarlyQuestion
	case r.Spendable == nil:
		c.Detail = "Cần kiểm tra lịch trả trước khi dành thêm tiền. " + r.question
	case missingBudget != "":
		c.Detail = missingBudget
	default:
		net := *r.Left
		note := "Sau các khoản phải trả, thiết yếu và dự phòng"
		if week[:7] != today[:7] {
			// Left already protects all seven days, even bills after the last goal.
			if r.EarlyDue > 0 {
				c.Rows = append(c.Rows, cardRow{"Phải trả đầu tháng", r.EarlyDue, "Đã trừ trước khi tính tiền có thể dành"})
			}
			note = "Đã xét lịch trả đến " + week[8:] + "/" + week[5:7] + ". Chưa trừ sinh hoạt ngoài lịch tháng tới."
		}
		if r.StatementExtra > 0 {
			note += " · Chỉ trả tối thiểu thẻ"
		}
		c.Rows = append(c.Rows, cardRow{"Có thể chi hiện tại", max(0, net), note})
		if r.StatementExtra > 0 {
			net -= r.StatementExtra
			label := "trả hết sao kê tháng này"
			if r.EarlyStatementExtra > 0 {
				label = "trả hết cả sao kê đầu tháng"
			}
			c.Rows = append(c.Rows, cardRow{"Sau khi " + label, max(0, net), "Đã trừ thêm " + vnd(r.StatementExtra)})
			c.Detail = "Nếu " + label + ", còn " + vnd(max(0, net)) + " để góp. Chỉ trả tối thiểu có thể phát sinh lãi. "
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
