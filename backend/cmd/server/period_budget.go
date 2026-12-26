package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

var budgetFrequency = map[string]string{"day": "ngày", "week": "tuần", "month": "tháng"}
var periodBudgetTerms = map[string]string{
	"day":  "Hạn mức mỗi ngày, tính lại từ 0 giờ. Không đổi ngân sách tháng.",
	"week": "Hạn mức mỗi tuần, từ thứ Hai đến Chủ nhật. Không đổi ngân sách tháng.",
}

func duplicatePeriodBudget(rows []finance.PeriodBudget) bool {
	seen := map[string]bool{}
	for _, v := range rows {
		key := v.Period + ":" + budgetKey(v.Category)
		if seen[key] {
			return true
		}
		seen[key] = true
	}
	return false
}

func setPeriodBudgets(d *finance.Data, rows []any, period string, batch bool) (any, error) {
	limits := slices.Clone(d.PeriodBudgets)
	var changes []finance.PeriodBudget
	seen := map[string]bool{}
	for _, row := range rows {
		item := row.(map[string]any)
		label, _ := item["category"].(string)
		n, _ := item["amount"].(float64)
		v := finance.PeriodBudget{Category: strings.TrimSpace(label), Period: period, Limit: n}
		key, valid := spendFilterKey(v.Category)
		if !valid || n <= 0 {
			return nil, fmt.Errorf("budget: Nhập danh mục và hạn mức %s lớn hơn 0.", budgetFrequency[period])
		}
		if seen[key] {
			return nil, fmt.Errorf("budget: Nhóm %s xuất hiện hai lần. Bạn muốn dùng hạn mức nào?", v.Category)
		}
		seen[key] = true
		i := slices.IndexFunc(limits, func(old finance.PeriodBudget) bool { return old.Period == period && budgetKey(old.Category) == key })
		if i >= 0 {
			v.Category = limits[i].Category
			limits[i] = v
		} else {
			limits = append(limits, v)
		}
		changes = append(changes, v)
	}
	if len(limits) > 40 {
		return nil, fmt.Errorf("budget: Bạn đã có tối đa 40 hạn mức ngày và tuần. Hãy xóa bớt trong mục Ngân sách.")
	}
	d.PeriodBudgets = limits
	if batch {
		return changes, nil
	}
	return changes[0], nil
}

var categoryLeft = regexp.MustCompile(`^(.+?) còn(?: lại)?(?: được)?(?: chi)? bao nhiêu(?: tiền)?$`)

func periodBudgetQuestion(q string) (spendCommand, bool) {
	for _, other := range []string{"tuần trước", "tuần sau", "hôm qua", "ngày mai", "tháng"} {
		if strings.Contains(q, other) {
			return spendCommand{}, false
		}
	}
	for _, token := range []struct{ text, period string }{
		{"tuần này", "week"}, {"hôm nay", "day"}, {"mỗi tuần", "week"}, {"mỗi ngày", "day"}, {"ngân sách tuần", "week"}, {"ngân sách ngày", "day"},
	} {
		if !strings.Contains(q, token.text) {
			continue
		}
		if !strings.Contains(q, "ngân sách") {
			rest := strings.Join(strings.Fields(strings.Replace(q, token.text, "", 1)), " ")
			m := categoryLeft.FindStringSubmatch(rest)
			if m == nil {
				return spendCommand{}, false
			}
			key, ok := spendCategory(m[1])
			return spendCommand{op: "budgets", period: token.period, key: key}, ok && key != ""
		}
		keep := ""
		if strings.HasPrefix(token.text, "ngân sách") {
			keep = "ngân sách"
		}
		rest := strings.Join(strings.Fields(strings.Replace(q, token.text, keep, 1)), " ")
		cmd, ok := monthBudgetQuestion(rest)
		cmd.period = token.period
		return cmd, ok
	}
	return spendCommand{}, false
}

// A category without its own cap is still bound by the cap of its closest group.
func periodBudgetsFor(all []finance.PeriodBudget, period, key string) []finance.PeriodBudget {
	var rows []finance.PeriodBudget
	for _, b := range all {
		if b.Period == period && (key == "" || budgetKey(b.Category) == key) {
			rows = append(rows, b)
		}
	}
	if len(rows) > 0 || key == "" {
		return rows
	}
	for _, b := range all {
		if b.Period == period && categoryWithin(key, budgetKey(b.Category)) {
			rows = append(rows, b)
		}
	}
	return rows
}

func categoryWithin(category, key string) bool {
	path := spendPath(category)
	if !strings.Contains(key, ">") {
		return slices.Contains(path, key)
	}
	return strings.HasPrefix(strings.Join(path, " > ")+" > ", key+" > ")
}

type periodBudgetStatus struct {
	Budget      finance.PeriodBudget
	Used, Left  float64
	DaysLeft    int      // days still expected to need money, including today when nothing was spent yet
	Weeks       int      // earlier weeks behind Need
	Need, Spare *float64 // nil without enough history
	Bound       string   // what lowered Spare below the category's own remainder
	CashKnown   bool
}

const needWeeks = 4

func periodBudgetStatuses(d finance.Data, budgets []finance.PeriodBudget, now time.Time) []periodBudgetStatus {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	items := d.SpendingTransactions()
	refunds := refundsThrough(items, today)
	spent := func(category, period string) float64 {
		start, end := spendRange(now, period)
		key := budgetKey(category)
		var n float64
		for _, t := range items {
			if t.Spending() != 0 && t.Date >= start && t.Date <= end && categoryWithin(t.Category, key) {
				n += t.Spending()
			}
		}
		return n
	}
	room := spendingRoom(d, now)
	cashKnown := room.Spendable != nil && !room.StatementCheck
	weekday := (int(now.Weekday()) + 6) % 7
	monday := time.Date(now.Year(), now.Month(), now.Day()-weekday, 0, 0, 0, 0, time.UTC)
	var out []periodBudgetStatus
	for _, b := range budgets {
		s := periodBudgetStatus{Budget: b, Used: spent(b.Category, b.Period), CashKnown: cashKnown}
		s.Left = b.Limit - s.Used
		if b.Period == "week" {
			key := budgetKey(b.Category)
			// Treats inside a needs group are what the spare money is for.
			own, known := categoryNeed(b.Category)
			ownFlexible := known && !own
			from := weekday + 1
			if !slices.ContainsFunc(items, func(t finance.Transaction) bool {
				return t.Date == today && t.Spending() > 0 && categoryWithin(t.Category, key)
			}) {
				from = weekday
			}
			s.DaysLeft = 7 - from
			var need [needWeeks]float64
			var recorded [needWeeks]bool
			for _, t := range items {
				if t.Spending() <= 0 || !categoryWithin(t.Category, key) {
					continue
				}
				day, err := time.Parse(time.DateOnly, t.Date)
				if err != nil {
					continue
				}
				ago := int(monday.Sub(day).Hours()/24) + 6
				if ago < 7 || ago/7 > needWeeks {
					continue
				}
				week := ago/7 - 1
				recorded[week] = true
				essential, known := categoryNeed(t.Category)
				if t.Need == "flexible" || t.Need == "" && known && !essential && !ownFlexible {
					continue
				}
				if (int(day.Weekday())+6)%7 >= from {
					need[week] += max(0, t.Amount-refunds[t.ID])
				}
			}
			var sum float64
			for i, ok := range recorded {
				if ok {
					s.Weeks++
					sum += need[i]
				}
			}
			if s.Weeks >= 2 {
				n := math.Ceil(sum/float64(s.Weeks)/10000) * 10000
				spare := s.Left - n
				limit := func(amount float64, reason string) {
					if amount < spare {
						spare, s.Bound = amount, reason
					}
				}
				if spare > 0 {
					for _, m := range d.Budgets {
						if categoryWithin(b.Category, budgetKey(m.Category)) {
							limit(m.Limit-spent(m.Category, "month")-n, "ngân sách tháng "+m.Category)
						}
					}
					for _, p := range d.PeriodBudgets {
						if p.Period == "week" && budgetKey(p.Category) != key && categoryWithin(b.Category, budgetKey(p.Category)) {
							limit(p.Limit-spent(p.Category, "week")-n, "ngân sách tuần "+p.Category)
						}
					}
					if cashKnown {
						// Living costs already held back can pay for the expected need.
						limit(room.flexibleCash()-max(0, n-room.Essentials), "số tiền có thể chi")
					}
					spare = max(0, spare)
				}
				s.Need, s.Spare = &n, &spare
			}
		}
		out = append(out, s)
	}
	return out
}

func (s periodBudgetStatus) sentence() string {
	name := s.Budget.Category
	when := map[string]string{"day": "Hôm nay", "week": "Tuần này"}[s.Budget.Period]
	text := when + ", " + name + " đã chi " + vnd(s.Used)
	if s.Left < 0 {
		return text + ", vượt " + vnd(-s.Left) + " so với hạn mức " + vnd(s.Budget.Limit) + "."
	}
	text += ", còn " + vnd(s.Left) + "."
	if s.Budget.Period == "day" || s.Left == 0 {
		return text
	}
	if s.DaysLeft == 0 {
		return text + " Hôm nay là ngày cuối tuần."
	}
	if s.Need == nil {
		return text + fmt.Sprintf(" Chia đều %d ngày còn lại: %s/ngày. Khi có ít nhất 2 tuần ghi chi, Cú sẽ dự kiến được phần cần dùng.", s.DaysLeft, vnd(math.Floor(s.Left/float64(s.DaysLeft))))
	}
	text += fmt.Sprintf(" Dự kiến cần %s cho %d ngày còn lại, theo trung bình %d tuần trước.", vnd(*s.Need), s.DaysLeft, s.Weeks)
	switch {
	case *s.Spare < 0:
		return text + " Nếu giữ nhịp này, có thể vượt " + vnd(-*s.Spare) + "."
	case *s.Spare == 0 && s.Bound != "":
		return text + " Chưa nên chi thêm vì đã chạm " + s.Bound + "."
	case *s.Spare == 0:
		return text + " Phần còn lại vừa đủ."
	}
	if !s.CashKnown {
		return text + " Theo hạn mức, còn dư " + vnd(*s.Spare) + " ngoài phần này."
	}
	use := " cho khoản muốn thêm trong nhóm này"
	if budgetKey(name) == "ăn uống" {
		use = " để đi ăn ngoài cuối tuần"
	}
	text += " Bạn có thể dành " + vnd(*s.Spare) + use + "."
	if s.Bound != "" {
		text += " Mức này đã giới hạn theo " + s.Bound + "."
	}
	return text
}

func periodBudgetCard(d finance.Data, budgets []finance.PeriodBudget, key, period string, now time.Time) (string, *financeCard) {
	start, end := spendRange(now, period)
	card := &financeCard{Version: 1, Type: "budgets", Currency: "VND", Date: end, From: start, Status: "Đã trừ hoàn tiền",
		Title: map[string]string{"day": "Ngân sách hôm nay", "week": "Ngân sách tuần này"}[period]}
	var lines []string
	spares, cashKnown := 0, true
	for _, s := range periodBudgetStatuses(d, budgets, now) {
		card.Rows = append(card.Rows, cardRow{s.Budget.Category, s.Left, "Chi ròng " + vnd(s.Used) + " / " + vnd(s.Budget.Limit)})
		lines = append(lines, s.sentence())
		cashKnown = s.CashKnown
		if s.Spare != nil && *s.Spare > 0 {
			spares++
		}
	}
	if spares > 1 {
		lines = append(lines, "Các phần có thể dành thêm dùng chung một số tiền, không cộng lại.")
	}
	switch {
	case !cashKnown:
		lines = append(lines, "Đây là hạn mức, Cú chưa đối chiếu được với số tiền có thể chi.")
	case !d.Preferences.PlanConfigured && d.Preferences.Essentials == 0:
		lines = append(lines, "Chưa trừ sinh hoạt khác vì bạn chưa khai mức sinh hoạt tháng.")
	}
	if key != "" && budgetKey(budgets[0].Category) != key {
		lines = append([]string{spendLabel(key) + " chưa có hạn mức " + budgetFrequency[period] + " riêng, đang dùng chung hạn mức nhóm."}, lines...)
	}
	card.Detail = strings.Join(lines, " ")
	return strings.Join(lines, "\n"), card
}

func periodBudgetReport(ctx context.Context, tx *sql.Tx, owner, key, period string, now time.Time) (string, *financeCard, error) {
	var raw []byte
	var revision int64
	if err := tx.QueryRowContext(ctx, "SELECT revision,data FROM financial_states WHERE user_id=$1", owner).Scan(&revision, &raw); err != nil {
		return "", nil, err
	}
	var d finance.Data
	if err := json.Unmarshal(raw, &d); err != nil {
		return "", nil, err
	}
	budgets := periodBudgetsFor(d.PeriodBudgets, period, key)
	if len(budgets) == 0 {
		unit, name := budgetFrequency[period], ""
		if key != "" {
			name = " cho " + spendLabel(key)
		}
		return "Chưa đặt hạn mức " + unit + name + ". Thử nói “Đặt ngân sách ăn uống 1,4 triệu mỗi " + unit + "”.", nil, nil
	}
	text, card := periodBudgetCard(d, budgets, key, period, now)
	card.Revision = revision
	return text, card, nil
}

// One notice per crossing, for new spending only.
func periodCrossings(ctx context.Context, tx *sql.Tx, owner string, budgets []finance.PeriodBudget, rules []spendRule, before, after finance.Data, now time.Time) ([]cardRow, error) {
	var out []cardRow
	for _, period := range []string{"day", "week"} {
		if !slices.ContainsFunc(budgets, func(b finance.PeriodBudget) bool { return b.Period == period }) {
			continue
		}
		start, end := spendRange(now, period)
		old, next := budgetSpend(before, start, end), budgetSpend(after, start, end)
		for _, b := range budgets {
			key := budgetKey(b.Category)
			delta := next[key] - old[key]
			if b.Period != period || delta <= 0 {
				continue
			}
			used, _, _, err := spendTotal(ctx, tx, owner, key, start, end)
			if err != nil {
				return nil, err
			}
			// A matching reminder already reports the overrun.
			if float64(used) > b.Limit && slices.ContainsFunc(rules, func(r spendRule) bool {
				return r.period == period && budgetKey(r.key) == key && float64(r.limit) == b.Limit
			}) {
				continue
			}
			if row, ok := capCrossing(finance.Budget{Category: b.Category, Limit: b.Limit}, budgetFrequency[period], float64(used-delta), float64(used)); ok {
				out = append(out, row)
			}
		}
	}
	return out, nil
}
