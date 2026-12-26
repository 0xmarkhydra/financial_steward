package main

import (
	"cmp"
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

func budgetKey(label string) string {
	if key, ok := spendFilterKey(label); ok {
		return key
	}
	return spendKey(label)
}

// Allow unrelated edits to legacy books containing duplicate aliases.
func duplicateBudget(old, next []finance.Budget) bool {
	prior, seen := map[string]int{}, map[string]int{}
	for _, v := range old {
		prior[budgetKey(v.Category)]++
	}
	for _, v := range next {
		key := budgetKey(v.Category)
		seen[key]++
		if seen[key] > max(1, prior[key]) {
			return true
		}
	}
	return false
}

var budgetAsk = regexp.MustCompile("^(?:xem |kiểm tra )?(?:các )?ngân sách(?: (?:tháng này|tháng))?(?: (?:cho )?(.+?))? (?:còn(?: lại)? bao nhiêu|đã (?:dùng|chi) bao nhiêu|có vượt không|vượt bao nhiêu)(?: rồi)?$")

func budgetQuestion(q string) (spendCommand, bool) {
	if cmd, ok := periodBudgetQuestion(q); ok {
		return cmd, true
	}
	return monthBudgetQuestion(q)
}

func monthBudgetQuestion(q string) (spendCommand, bool) {
	q = strings.TrimPrefix(strings.TrimSuffix(q, " tháng này"), "tháng này ")
	switch q {
	case "ngân sách", "xem ngân sách", "xem các ngân sách", "ngân sách tháng", "xem ngân sách tháng", "kiểm tra ngân sách", "ngân sách theo danh mục":
		return spendCommand{op: "budgets", period: "month"}, true
	}
	m := budgetAsk.FindStringSubmatch(q)
	if m == nil {
		return spendCommand{}, false
	}
	label := strings.TrimSuffix(m[1], " tháng này")
	key, ok := spendFilterKey(label)
	if strings.Contains(label, "tháng") || strings.Contains(label, "tuần") || strings.Contains(label, "hôm ") || strings.HasPrefix(q, "ngân sách tháng trước") || strings.HasPrefix(q, "ngân sách tháng sau") {
		return spendCommand{}, false
	}
	return spendCommand{op: "budgets", period: "month", key: key}, ok || label == ""
}

func addBudgetSpend(spent map[string]int64, path []string, n int64) {
	for i, part := range path {
		spent[part] += n
		if i > 0 {
			spent[strings.Join(path[:i+1], " > ")] += n
		}
	}
}

func budgetSpend(d finance.Data, start, end string) map[string]int64 {
	totals := map[string]int64{}
	for _, row := range d.SpendingTransactions() {
		if row.Date >= start && row.Date <= end && row.Spending() != 0 {
			addBudgetSpend(totals, spendPath(row.Category), int64(row.Spending()))
		}
	}
	return totals
}

// Only affected caps, never the action payload or unrelated account details.
func suggestionBudget(before, after finance.Data, now time.Time) string {
	if len(after.Budgets) == 0 {
		return ""
	}
	start, end := spendRange(now, "month")
	old, next := budgetSpend(before, start, end), budgetSpend(after, start, end)
	var focus string
	var tightest float64
	for _, b := range after.Budgets {
		key := budgetKey(b.Category)
		if next[key] == old[key] || b.Limit <= 0 || secretChat.MatchString(b.Category) {
			continue
		}
		left := b.Limit - float64(next[key])
		if focus == "" || left < tightest {
			tightest = left
			state := "còn"
			if left < 0 {
				state = "vượt"
			}
			focus = fmt.Sprintf(" Ngân sách tháng %s sau giao dịch: %s %s trên hạn mức %s.", b.Category, state, vnd(math.Abs(left)), vnd(b.Limit))
		}
	}
	return focus
}

type budgetOverlap struct {
	Category string        `json:"category"`
	Limit    float64       `json:"limit"`
	Children float64       `json:"childLimits"`
	Excess   float64       `json:"excess"`
	Split    []budgetShare `json:"suggestedRemaining,omitempty"`
}

type budgetShare struct {
	Category string  `json:"category"`
	Amount   float64 `json:"amount"`
}

func (b budgetOverlap) notice() string {
	text := fmt.Sprintf("%s: tổng hạn mức con %s, vượt mức chung %s so với trần %s. Đây là chênh lệch hạn mức, không phải số đã chi.", b.Category, vnd(b.Children), vnd(b.Excess), vnd(b.Limit))
	if len(b.Split) == 0 {
		return text
	}
	parts := []string{}
	for _, share := range b.Split {
		if len(parts) == 3 {
			parts = append(parts, fmt.Sprintf("và %d nhóm khác", len(b.Split)-3))
			break
		}
		parts = append(parts, share.Category+" "+vnd(share.Amount))
	}
	return text + " Gợi ý chia phần còn lại theo tỷ lệ hạn mức chưa dùng: " + strings.Join(parts, ", ") + ". Chưa đổi ngân sách."
}

// Count each budget only against its closest capped ancestor.
func monthlyBudgetPlan(d finance.Data, spent map[string]int64) (*float64, []budgetOverlap) {
	if len(d.Budgets) == 0 {
		return nil, nil
	}
	paths := map[string]string{}
	index := func(label string) {
		path := spendPath(label)
		for i := 1; i < len(path); i++ {
			key := strings.Join(path[:i+1], " > ")
			if old, ok := paths[path[i]]; ok && old != key {
				key = ""
			}
			paths[path[i]] = key
		}
	}
	for _, group := range defaultGroups {
		if group.Kind == "expense" {
			for _, item := range group.Items {
				index(group.Name + " > " + item)
			}
		}
	}
	for _, c := range d.Preferences.Categories {
		if c.Kind == "expense" && c.MergedInto == "" {
			index(c.Name)
		}
	}
	seen := map[string]bool{}
	for _, t := range d.Transactions {
		if t.Type == "expense" && !seen[t.Category] && strings.Contains(t.Category, ">") {
			seen[t.Category] = true
			index(t.Category)
		}
	}
	for _, b := range d.Budgets {
		if strings.Contains(b.Category, ">") {
			index(b.Category)
		}
	}
	limits := map[string]float64{}
	labels := map[string]string{}
	for _, b := range d.Budgets {
		key := budgetKey(b.Category)
		if path, ok := paths[key]; ok {
			key = path
		} else if !strings.Contains(key, ">") {
			key = strings.Join(spendPath(key), " > ")
		}
		if _, exists := limits[key]; key == "" || exists {
			return nil, nil
		}
		limits[key] = b.Limit
		labels[key] = b.Category
	}
	var sum float64
	children := map[string][]string{}
	remaining := map[string]float64{}
	keys := make([]string, 0, len(limits))
	for key, limit := range limits {
		keys = append(keys, key)
		remaining[key] = max(0, limit-float64(spent[budgetKey(labels[key])]))
	}
	// Prefixes sort before descendants, so nested groups inherit the parent's share.
	slices.Sort(keys)
outer:
	for _, key := range keys {
		for parent := key; ; {
			i := strings.LastIndex(parent, " > ")
			if i < 0 {
				break
			}
			parent = parent[:i]
			if limits[parent] > 0 {
				children[parent] = append(children[parent], key)
				continue outer
			}
		}
		sum += limits[key]
	}
	overlaps := []budgetOverlap{}
	for _, key := range keys {
		group := children[key]
		if len(group) == 0 {
			continue
		}
		var total, unused float64
		private := false
		for _, child := range group {
			total += limits[child]
			unused += remaining[child]
			private = private || secretChat.MatchString(labels[child])
		}
		b := budgetOverlap{Category: labels[key], Limit: limits[key], Children: total, Excess: total - limits[key]}
		if spent != nil {
			left := remaining[key]
			for _, child := range group {
				if unused > remaining[key] {
					remaining[child] = min(left, math.Floor(remaining[child]*remaining[key]/unused))
				}
				left -= remaining[child]
				if !private {
					b.Split = append(b.Split, budgetShare{labels[child], remaining[child]})
				}
			}
		}
		if b.Excess > 0 && !secretChat.MatchString(b.Category) {
			overlaps = append(overlaps, b)
		}
	}
	slices.SortFunc(overlaps, func(a, b budgetOverlap) int {
		if a.Excess != b.Excess {
			return cmp.Compare(b.Excess, a.Excess)
		}
		return strings.Compare(a.Category, b.Category)
	})
	return &sum, overlaps
}

func budgetPlanWarning(d finance.Data) string {
	if len(d.Budgets) == 0 {
		return ""
	}
	total, overlaps := monthlyBudgetPlan(d, nil)
	if total == nil {
		return "Có hạn mức trùng hoặc chưa rõ nhóm cha. Bạn muốn kiểm tra lại các nhóm không?"
	}
	warning := ""
	if len(overlaps) > 0 {
		warning = overlaps[0].notice()
	}
	income := d.Preferences.MonthlyIncome
	if income <= 0 && !d.Preferences.PlanConfigured {
		return strings.TrimSpace(warning + " Thu nhập dự kiến mỗi tháng của bạn là bao nhiêu để Cú kiểm tra kế hoạch?")
	}
	if *total <= income {
		return warning
	}
	return strings.TrimSpace(warning + " " + fmt.Sprintf("Nếu dùng hết %s hạn mức mỗi tháng, bạn sẽ vượt thu nhập dự kiến %s. Bạn muốn Cú gợi ý nhóm có thể giảm không?", vnd(*total), vnd(*total-income)))
}

// A child shares the remaining cap of each ancestor with its siblings.
func budgetDailyLimits(budgets []finance.Budget, spent map[string]int64, days int) map[string]float64 {
	left := map[string]float64{}
	for _, b := range budgets {
		k := budgetKey(b.Category)
		n := b.Limit - float64(spent[k])
		if prior, ok := left[k]; ok {
			n = min(prior, n)
		}
		left[k] = n
	}
	daily := map[string]float64{}
	for _, b := range budgets {
		key := budgetKey(b.Category)
		n := left[key]
		path := spendPath(b.Category)
		for i, part := range path {
			if cap, ok := left[part]; ok {
				n = min(n, cap)
			}
			if cap, ok := left[strings.Join(path[:i+1], " > ")]; ok {
				n = min(n, cap)
			}
		}
		daily[key] = math.Floor(max(0, n) / float64(days))
	}
	return daily
}

func matchingBudgets(all []finance.Budget, key string) ([]finance.Budget, bool) {
	budgets := all
	shared := false
	if key != "" {
		budgets = slices.DeleteFunc(slices.Clone(budgets), func(v finance.Budget) bool { return budgetKey(v.Category) != key })
		if len(budgets) == 0 && !strings.Contains(key, ">") {
			for _, b := range all {
				if strings.HasSuffix(budgetKey(b.Category), " > "+key) {
					budgets = append(budgets, b)
				}
			}
		}
		if len(budgets) == 0 {
			// Select exactly the caps that would be affected by a purchase here.
			applies := map[string]int64{}
			addBudgetSpend(applies, spendPath(key), 1)
			for _, b := range all {
				if applies[budgetKey(b.Category)] != 0 {
					budgets = append(budgets, b)
				}
			}
			shared = len(budgets) > 0
		}
	}
	return budgets, shared
}

func budgetReport(ctx context.Context, tx *sql.Tx, owner, key string, page int, now time.Time) (string, *financeCard, error) {
	var raw []byte
	var revision int64
	if err := tx.QueryRowContext(ctx, "SELECT revision, CASE WHEN $2 THEN data ELSE jsonb_build_object('budgets',data->'budgets','periodBudgets',data->'periodBudgets') END FROM financial_states WHERE user_id=$1", owner, key == "").Scan(&revision, &raw); err != nil {
		return "", nil, err
	}
	var d finance.Data
	if err := json.Unmarshal(raw, &d); err != nil {
		return "", nil, err
	}
	all := d.Budgets
	budgets, shared := matchingBudgets(all, key)
	if len(budgets) == 0 {
		// Without a monthly cap, "còn bao nhiêu" can only mean the shorter cap.
		for _, period := range []string{"week", "day"} {
			if len(periodBudgetsFor(d.PeriodBudgets, period, key)) > 0 {
				return periodBudgetReport(ctx, tx, owner, key, period, now)
			}
		}
		if key != "" {
			return "Chưa đặt ngân sách riêng cho " + spendLabel(key) + ".", nil, nil
		}
		return "Chưa có ngân sách tháng. Thử nói “Đặt ngân sách ăn uống 3 triệu mỗi tháng”.", nil, nil
	}
	start, end := spendRange(now, "month")
	// A bare name matches any level, a branch only a complete prefix.
	rows, err := tx.QueryContext(ctx, "SELECT to_json(path),sum(CASE WHEN is_refund THEN -amount ELSE amount END) FROM spend_items WHERE user_id=$1 AND spent_on BETWEEN $2 AND $3 GROUP BY path", owner, start, end)
	if err != nil {
		return "", nil, err
	}
	defer rows.Close()
	spent := map[string]int64{}
	for rows.Next() {
		var path []string
		var n int64
		if err := rows.Scan(&raw, &n); err != nil {
			return "", nil, err
		}
		if err := json.Unmarshal(raw, &path); err != nil {
			return "", nil, err
		}
		addBudgetSpend(spent, path, n)
	}
	if err := rows.Err(); err != nil {
		return "", nil, err
	}
	local := now.In(spendZone)
	days := time.Date(local.Year(), local.Month()+1, 0, 0, 0, 0, 0, spendZone).Day() - local.Day() + 1
	caps := budgetDailyLimits(all, spent, 1)
	card := &financeCard{Version: 1, Type: "budgets", Title: "Ngân sách tháng này", Status: "Còn lại theo nhóm · Đã trừ hoàn tiền", Date: end, Currency: "VND"}
	for _, v := range budgets {
		k := budgetKey(v.Category)
		used := float64(spent[k])
		left := v.Limit - used
		detail := "Chi ròng " + vnd(used) + " / " + vnd(v.Limit)
		if caps[k] < left {
			detail += " · Riêng nhóm còn " + vnd(left) + " nhưng bị giới hạn bởi ngân sách chung"
			left = caps[k]
		}
		detail += " · " + vnd(math.Floor(caps[k]/float64(days))) + "/ngày"
		card.Rows = append(card.Rows, cardRow{v.Category, left, detail})
	}
	slices.SortStableFunc(card.Rows, func(a, b cardRow) int { return cmp.Compare(a.Amount, b.Amount) })
	card.Revision = revision
	page = max(1, page)
	offset, count := (page-1)*10, len(card.Rows)
	if offset >= count {
		return "Không còn nhóm ngân sách ở trang này.", nil, nil
	}
	first := card.Rows[0].Amount
	card.Rows = card.Rows[offset:min(count, offset+10)]
	card.More = count - offset - len(card.Rows)
	if card.More > 0 {
		card.SpendNext, card.SpendPeriod, card.From, card.Category = page+1, "month", start, key
	}
	if count > 10 {
		card.Status += fmt.Sprintf(" · Trang %d/%d", page, (count+9)/10)
	}
	lines := []string{"Ngân sách tháng này · Chia đều từ hôm nay theo hạn mức, không cộng dồn các nhóm. Đây không phải số dư."}
	if key == "" {
		if _, overlaps := monthlyBudgetPlan(d, spent); len(overlaps) > 0 {
			card.Detail = overlaps[0].notice()
			lines = append(lines, card.Detail)
		}
	}
	if shared {
		card.Detail = spendLabel(key) + " chưa có hạn mức riêng. Theo ngân sách dùng chung, còn tối đa " + vnd(max(0, first)) + " cho nhóm này."
		lines = append([]string{card.Detail}, lines...)
	}
	for _, r := range card.Rows {
		label, n := "Còn", r.Amount
		if n < 0 {
			label, n = "Vượt", -n
		}
		lines = append(lines, fmt.Sprintf("• %s · %s · %s %s", r.Label, r.Detail, label, vnd(n)))
	}
	for _, period := range []string{"week", "day"} {
		if len(periodBudgetsFor(d.PeriodBudgets, period, key)) > 0 {
			lines = append(lines, "Bạn cũng có hạn mức "+budgetFrequency[period]+". Nhắn “Ngân sách "+map[string]string{"week": "tuần này", "day": "hôm nay"}[period]+" còn bao nhiêu?” để xem.")
		}
	}
	if card.More > 0 {
		lines = append(lines, fmt.Sprintf("Còn %d nhóm khác. Nhắn “Xem tiếp” để xem thêm.", card.More))
	}
	return strings.Join(lines, "\n"), card, nil
}

// One notice per crossing, including a batch that skips several thresholds.
func budgetCrossing(b finance.Budget, before, after float64) (cardRow, bool) {
	return capCrossing(b, "tháng", before, after)
}

func capCrossing(b finance.Budget, unit string, before, after float64) (cardRow, bool) {
	row := cardRow{Label: b.Category, Detail: "Ngân sách " + unit + " " + vnd(b.Limit)}
	switch {
	case after > b.Limit && before <= b.Limit:
		row.Label += " · Vượt ngân sách " + unit
		row.Amount = after - b.Limit
	case after == b.Limit && before < b.Limit:
		row.Label += " · Đã dùng hết ngân sách " + unit
		row.Amount = b.Limit
	case after < b.Limit && after >= b.Limit*0.8 && before < b.Limit*0.8:
		row.Label += " · Ngân sách " + unit + " còn"
		row.Amount = b.Limit - after
	default:
		return cardRow{}, false
	}
	return row, true
}

func budgetLines(record any) []string {
	if row, ok := record.(finance.PeriodBudget); ok {
		record = []finance.PeriodBudget{row}
	}
	if rows, ok := record.([]finance.PeriodBudget); ok {
		var lines []string
		for _, row := range rows {
			lines = append(lines, row.Category+" · "+vnd(row.Limit)+"/"+budgetFrequency[row.Period])
		}
		return lines
	}
	rows, ok := record.([]finance.Budget)
	if !ok {
		rows = []finance.Budget{record.(finance.Budget)}
	}
	var lines []string
	for _, row := range rows {
		lines = append(lines, row.Category+" · "+vnd(row.Limit))
	}
	return lines
}

var pacePrompt = regexp.MustCompile(`^(.+) còn [0-9.]+ ₫ trong ngân sách\. Nếu giữ nhịp chi này, cuối tháng có thể vượt [0-9.]+ ₫\. Bạn muốn Cú gợi ý cách cân đối không\?$`)

var largestPrompt = regexp.MustCompile(`^(?:Tháng này, (.+) đã dùng [0-9.]+ ₫ trên [0-9.]+ ₫|(.+) đã vượt ngân sách tháng [0-9.]+ ₫)\. Bạn muốn xem các khoản lớn nhất không\?$`)

func largestBudgetReply(prompt, answer string) string {
	switch answer {
	case "có", "có, cho mình xem", "cho mình xem", "xem đi", "có, xem đi", "ok", "ừ":
		if m := largestPrompt.FindStringSubmatch(prompt); m != nil {
			return budgetKey(m[1] + m[2])
		}
	}
	return ""
}

func largestBudgetExpenses(d finance.Data, key string, now time.Time) aiProposal {
	if !slices.ContainsFunc(d.Budgets, func(b finance.Budget) bool { return budgetKey(b.Category) == key }) {
		return aiProposal{Message: "Hạn mức đã thay đổi. Bạn muốn xem nhóm nào?"}
	}
	start, end := spendRange(now, "month")
	items := d.SpendingTransactions()
	refunded := refundsThrough(items, end)
	var rows []cardRow
	for _, t := range items {
		if t.Type != "expense" || t.Date < start || t.Date > end || t.Amount <= refunded[t.ID] {
			continue
		}
		path := spendPath(t.Category)
		if !slices.Contains(path, key) && !strings.HasPrefix(strings.Join(path, " > ")+" > ", key+" > ") {
			continue
		}
		rows = append(rows, cardRow{t.Category, t.Amount - refunded[t.ID], t.Date[8:] + "/" + t.Date[5:7]})
	}
	slices.SortStableFunc(rows, func(a, b cardRow) int { return cmp.Compare(b.Amount, a.Amount) })
	if len(rows) == 0 {
		return aiProposal{Message: "Tháng này chưa có khoản chi nào còn lại sau hoàn tiền trong nhóm này."}
	}
	card := financeCard{Version: 1, Type: "spending", Currency: "VND", Date: end, From: start, Category: key, Title: "Khoản chi lớn nhất tháng này · " + spendLabel(key), Status: "Đã trừ tiền hoàn", Rows: rows[:min(5, len(rows))], More: max(0, len(rows)-5), Detail: "Từng khoản đã trừ tiền hoàn, không gộp theo danh mục."}
	return reportReply(card)
}
