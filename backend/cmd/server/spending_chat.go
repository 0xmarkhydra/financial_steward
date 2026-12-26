package main

import (
	"context"
	"database/sql"
	"errors"
	"financialsteward/backend/internal/finance"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type spendCommand struct {
	op, period, key string
	amount          int64
	page            int
}

const morningPrompt = "Hôm nay bạn muốn dành tối đa bao nhiêu cho chi tiêu?"
const morningSafeTitle = "Có thể chi linh hoạt thêm hôm nay"
const morningTitle = "Còn lại theo mức dự tính hôm nay"

func dailyLimitReason(analysis map[string]any) string {
	limit := analysis["recommendedDailyLimit"].(*float64)
	if limit == nil || *limit != 0 {
		return ""
	}
	room := analysis["cashRoom"].(cashRoom)
	if gap := room.FullPlanGap; gap != nil && *gap > 0 {
		return "Số dư còn thiếu " + vnd(*gap) + " để giữ đủ các khoản dự trù, chưa tính tiền sắp về."
	}
	if room.flexibleCash() == 0 {
		return "Tiền hiện có đã dành hết cho các khoản cần giữ lại."
	}
	if net := analysis["monthlyNetAfterSpendingAndGoals"].(float64); net < 0 {
		return "Kế hoạch tháng đang thiếu " + vnd(-net) + " so với thu nhập dự kiến."
	}
	return "Phần chi linh hoạt còn lại không đủ để chia đều đến cuối tháng."
}

func compareMorningTarget(d finance.Data, now time.Time, card *financeCard) string {
	if *card.Amount > 0 {
		analysis := mcpFinanceOutputAt(d, "analyze_spending_behavior", now.In(spendZone)).(map[string]any)
		if daily := analysis["recommendedDailyLimit"].(*float64); daily != nil {
			// The ledger already includes today's purchases; only the user's target needs net spend deducted.
			allowed := min(*daily, *card.Amount)
			card.Rows = append(card.Rows, cardRow{"Còn theo mức tự chọn", *card.Amount, "Chưa xét kế hoạch tháng"})
			card.Title, card.Amount = morningSafeTitle, &allowed
			card.Detail = "Chỉ tính thử, không thay đổi nhắc chi tiêu. "
			if allowed == 0 {
				card.Detail += "Dù chưa chạm mức bạn chọn, nên hoãn khoản chưa cần thiết. " + dailyLimitReason(analysis)
			} else {
				card.Detail += "Đã giữ tiền sinh hoạt, dự phòng và các khoản theo lịch. Mức tạm tính chưa trừ hóa đơn ngoài sổ. Vẫn cần xét hạn mức từng danh mục."
			}
			if card.Rows[1].Amount < 0 {
				card.Detail += " Tiền hoàn vượt chi không làm tăng mức bạn chọn."
			}
		}
	}
	return reportReply(*card).Message
}

func morningTarget(checkIn, text string, prior *financeCard, now time.Time) (float64, bool) {
	q := normalizedQuestion(text)
	if checkIn != morningPrompt {
		if checkIn != "" || prior == nil || prior.Type != "spendable" || (prior.Title != morningTitle && prior.Title != morningSafeTitle) || prior.Date != now.In(spendZone).Format(time.DateOnly) {
			return 0, false
		}
		switch q {
		case "còn bao nhiêu theo mức đó", "mình còn bao nhiêu theo mức đó", "tính lại giúp mình":
			if len(prior.Rows) > 0 && prior.Rows[0].Label == "Mức bạn chọn" {
				return prior.Rows[0].Amount, true
			}
			return 0, false
		}
		for _, prefix := range []string{"đổi thành ", "tính thử ", "nếu là ", "sửa thành "} {
			if amount, ok := strings.CutPrefix(q, prefix); ok {
				return chatVND(strings.TrimSuffix(amount, " thì sao"), true)
			}
		}
		return 0, false
	}
	if strings.ContainsAny(text, "?？") {
		return 0, false
	}
	return chatVND(q, true)
}

var spendWhen = map[string]string{"hôm nay": "day", "nay": "day", "hôm qua": "yesterday", "tuần này": "week", "tuần trước": "last_week", "tháng này": "month", "tháng trước": "last_month", "ngày": "day", "tuần": "week", "tháng": "month"}
var spendSet = regexp.MustCompile(`^(?:(?:nếu )?(.+?) (?:quá|vượt|trên) ([1-9][0-9]{0,11}|[1-9][0-9]{0,2}(?:\.[0-9]{3}){1,4}|[0-9]{1,9},[0-9]{1,2}) *(k|nghìn|ngàn|triệu|tr|đ|đồng|₫|vnd) (?:mỗi|hàng|hằng) (ngày|tuần|tháng),? (?:thì )?nhắc(?: tôi| mình)?|nhắc(?: tôi| mình)? (?:nếu|khi) (.+?) (?:quá|vượt|trên) ([1-9][0-9]{0,11}|[1-9][0-9]{0,2}(?:\.[0-9]{3}){1,4}|[0-9]{1,9},[0-9]{1,2}) *(k|nghìn|ngàn|triệu|tr|đ|đồng|₫|vnd) (?:mỗi|hàng|hằng) (ngày|tuần|tháng))$`)
var spendStop = regexp.MustCompile(`^(?:tắt|hủy|huỷ) nhắc (.+?) (?:mỗi|hàng|hằng) (ngày|tuần|tháng)$`)

const itemQuestion = `(?:tôi |mình )?(?:đã )?(?:có những khoản gì|(?:chi tiêu|chi|tiêu|xài|thi được|chi được) (?:những )?gì|(?:có )?(?:những|các) khoản chi(?: tiêu)?(?: nào| gì)?)(?: rồi)?$`

var spendItemsWithPrefix = regexp.MustCompile(`^(?:lại là|cú ơi|cho (?:tôi|mình) xem|sao [\p{L} ]+ thế|thế|vậy|còn),? (hôm nay|hôm qua|tuần này|tuần trước|tháng này|tháng trước) ` + itemQuestion)
var spendItems = regexp.MustCompile(`^` + itemQuestion)

var spendTime = regexp.MustCompile(`^(hôm nay|nay|hôm qua|tuần này|tuần trước|tháng này|tháng trước) (.+)$|^(.+) (hôm nay|nay|hôm qua|tuần này|tuần trước|tháng này|tháng trước)$`)
var spendAsk = regexp.MustCompile(`^(?:(?:tôi|mình) )?(?:đã )?(?:(?:chi tiêu|chi|tiêu|xài) )?(.+?)? *(?:đã chi |chi |hết |tốn )?(?:bao nhiêu(?: tiền)?(?: rồi)?|hết nhiêu)(?: (?:cho |vào )?(.+))?$`)
var spendName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ,&/\-]{0,48}$`)

func spendFilterKey(s string) (string, bool) {
	s = spendKey(s)
	if !strings.Contains(s, ">") {
		return categoryKey(s), spendName.MatchString(s)
	}
	if len([]rune(s)) > 100 {
		return "", false
	}
	path := spendPath(s)
	pos := 0
	for _, part := range strings.Split(s, ">") {
		if !spendName.MatchString(strings.TrimSpace(part)) {
			return "", false
		}
		i := slices.Index(path[pos:], categoryKey(part))
		if i < 0 {
			return "", false
		}
		pos += i + 1
	}
	return strings.Join(path, " > "), true
}

var drinkPlaces = map[string]string{"ở quán": "ăn ngoài", "tại quán": "ăn ngoài", "ở nhà": "ăn nhà", "tại nhà": "ăn nhà"}

func spendCategory(text string) (string, bool) {
	s := strings.TrimSpace(text)
	switch s {
	case "", "chi", "chi tiêu", "tiêu", "tổng", "tổng chi", "tổng chi tiêu", "tất cả", "xài":
		return "", true
	}
	for _, p := range []string{"tôi chi ", "mình chi ", "chi tiêu ", "chi ", "tiêu ", "cho "} {
		if strings.HasPrefix(s, p) {
			s = strings.TrimPrefix(s, p)
			break
		}
	}
	if strings.HasPrefix(s, "danh mục ") || strings.Contains(s, ">") {
		return spendFilterKey(strings.TrimPrefix(s, "danh mục "))
	}
	for suffix, place := range drinkPlaces {
		if item, ok := strings.CutSuffix(s, " "+suffix); ok && slices.Contains(spendPath(item), "đồ uống") {
			return spendFilterKey(place + " > " + item)
		}
	}
	switch s {
	case "ăn uống", "đi lại", "nhà ở", "hiếu hỉ", "mua sắm", "giải trí", "sức khỏe", "giáo dục", "gia đình", "công nghệ", "khác", "du lịch", "học phí", "điện thoại", "quần áo", "làm đẹp", "thú cưng", "y tế":
		return categoryKey(s), true
	}
	key := categoryKey(s)
	return key, spendName.MatchString(s) && (spendParents[key] != "" || key != s)
}

// Verify a single amount independently of word order.
var amountToken = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)*(?: *(?:nghìn|ngàn|triệu|tr|tỷ|tỉ|k|đồng|đ|₫|vnd)[0-9]*)?`)

func alertCommand(args map[string]any, text string) (spendCommand, bool) {
	op, _ := args["operation"].(string)
	if op == "list" {
		return spendCommand{op: op}, len(args) == 1
	}
	p, _ := args["period"].(string)
	if p != "day" && p != "week" && p != "month" {
		return spendCommand{}, false
	}
	cmd := spendCommand{op: op, period: p}
	fields := 2
	if raw, exists := args["category"]; exists {
		name, ok := raw.(string)
		key, valid := spendFilterKey(name)
		if !ok || !valid || key == "" {
			return spendCommand{}, false
		}
		cmd.key = key
		fields++
	}
	if op == "stop" {
		// Deleting a rule still needs explicit cancellation.
		stop, ok := parseSpend(text)
		return cmd, ok && stop == cmd && len(args) == fields
	}
	n, ok := singleVND(text)
	cmd.amount = int64(n)
	return cmd, op == "set" && len(args) == fields+1 && ok && n > 0 && args["amount"] == n
}

func singleVND(text string) (float64, bool) {
	values := amountToken.FindAllString(spendKey(text), 2)
	if len(values) != 1 || foreignAmount.MatchString(text) || strings.ContainsAny(text, "-−") {
		return 0, false
	}
	return chatVND(values[0], true)
}

func parseSpend(text string) (spendCommand, bool) {
	q := normalizedQuestion(spendKey(text))
	if cmd, ok := budgetQuestion(q); ok {
		return cmd, true
	}
	if q == "xem nhắc chi tiêu" || q == "các hạn mức chi tiêu" || q == "xem hạn mức chi tiêu" {
		return spendCommand{op: "list"}, true
	}
	if !strings.ContainsAny(text, "?？") {
		if m := spendStop.FindStringSubmatch(q); m != nil {
			key, ok := spendCategory(m[1])
			if !ok {
				return spendCommand{op: "help"}, true
			}
			return spendCommand{op: "stop", period: spendWhen[m[2]], key: key}, true
		}
		if m := spendSet.FindStringSubmatch(q); m != nil {
			if m[1] == "" {
				m = m[4:]
			}
			key, ok := spendCategory(m[1])
			whole, fraction, _ := strings.Cut(m[2], ",")
			if strings.Contains(whole, ".") && (m[3] == "tr" || m[3] == "triệu" || m[3] == "k" || m[3] == "nghìn" || m[3] == "ngàn") {
				return spendCommand{op: "help"}, true
			}
			n, err := strconv.ParseInt(strings.ReplaceAll(whole, ".", "")+fraction, 10, 64)
			if err != nil {
				return spendCommand{op: "help"}, true
			}
			switch m[3] {
			case "nghìn", "ngàn", "k":
				n *= 1000
			case "triệu", "tr":
				n *= 1000000
			default:
				if fraction != "" {
					return spendCommand{op: "help"}, true
				}
			}
			for range fraction {
				n /= 10
			}
			if !ok || n <= 0 || n > 9000000000000000 {
				return spendCommand{op: "help"}, true
			}
			return spendCommand{op: "set", period: spendWhen[m[4]], key: key, amount: n}, true
		}
	}
	if strings.Contains(q, "nhắc") && (strings.Contains(q, "vượt ") || strings.Contains(q, "quá ") || strings.Contains(q, "trên ")) && (strings.Contains(q, "chi ") || strings.Contains(q, "ăn uống")) {
		return spendCommand{op: "help"}, true
	}
	if m := spendItemsWithPrefix.FindStringSubmatch(q); m != nil {
		return spendCommand{op: "items", period: spendWhen[m[1]]}, true
	}
	m := spendTime.FindStringSubmatch(q)
	if m == nil {
		return spendCommand{}, false
	}
	period, ask := m[1], m[2]
	if period == "" {
		period, ask = m[4], m[3]
	}
	if spendItems.MatchString(ask) {
		return spendCommand{op: "items", period: spendWhen[period]}, true
	}
	ask = strings.TrimSuffix(ask, " rồi")
	match := spendAsk.FindStringSubmatch(ask)
	if match == nil || (match[1] != "" && match[2] != "") {
		return spendCommand{}, false
	}
	key, ok := spendCategory(match[1] + match[2])
	if key == "" && !strings.Contains(ask, "chi") && !strings.Contains(ask, "tiêu") && !strings.Contains(ask, "xài") {
		return spendCommand{}, false
	}
	return spendCommand{op: "query", period: spendWhen[period], key: key}, ok
}

// Follow-ups may change a read filter, never replay a prior reminder command.
func spendThread(messages []aiMessage) (spendCommand, bool) {
	last := len(messages) - 1
	if c, ok := parseSpend(messages[last].Content); ok {
		return c, true
	}
	var period, key, place string
	for i := last; i >= 0; i -= 2 {
		if messages[i].Role != "user" {
			break
		}
		if i != last {
			c, ok := parseSpend(messages[i].Content)
			if ok {
				if c.op != "query" && c.op != "items" && (c.op != "budgets" || period != "" && budgetFrequency[period] == "") {
					break
				}
				if period != "" {
					c.period = period
				}
				if key != "" {
					c.key = key
				}
				if place != "" {
					path := spendPath(c.key)
					i := slices.Index(path, "đồ uống")
					if i < 0 || path[0] != "ăn uống" {
						return spendCommand{}, false
					}
					c.key = strings.Join(append([]string{"ăn uống", place}, path[i:]...), " > ")
				}
				return c, true
			}
		}
		q := normalizedQuestion(spendKey(messages[i].Content))
		name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(q, "còn "), "thế "), " thì sao")
		if p := spendWhen[name]; p != "" && name != "ngày" && name != "tuần" && name != "tháng" {
			if period == "" {
				period = p
			}
			continue
		}
		if q == name {
			break
		}
		if p := drinkPlaces[name]; p != "" {
			if place == "" && key == "" {
				place = p
			}
			continue
		}
		k, ok := spendCategory(name)
		if !ok || k == "" {
			break
		}
		if key == "" {
			key = k
		}
	}
	return spendCommand{}, false
}

func (a *server) spendReply(ctx context.Context, owner string, cmd spendCommand, now time.Time) (string, *financeCard, error) {
	if cmd.op == "help" {
		return "Chưa đổi hạn mức. Bạn có thể nói “Nhắc tôi khi chi ăn uống quá 150k mỗi ngày” hoặc “Tắt nhắc ăn uống mỗi ngày”.", nil, nil
	}
	// Totals, rules and breakdown must see the same committed revision.
	// Only rebuilds and rule changes need to serialize with financial writes.
	var tx *sql.Tx
	var err error
	if cmd.op == "items" || cmd.op == "query" || cmd.op == "trial" || cmd.op == "list" || cmd.op == "budgets" {
		tx, err = a.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			return "", nil, err
		}
		var ready bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM financial_states s
 JOIN spend_index i USING(user_id) WHERE s.user_id=$1 AND i.revision=s.revision AND i.path_version=4)`, owner).Scan(&ready)
		if err != nil || !ready {
			tx.Rollback()
			if err != nil {
				return "", nil, err
			}
			tx = nil
		}
	}
	if tx == nil {
		tx, err = a.db.BeginTx(ctx, nil)
		if err != nil {
			return "", nil, err
		}
		if err = ensureSpendIndex(ctx, tx, owner); err != nil {
			tx.Rollback()
			return "", nil, err
		}
	}
	defer tx.Rollback()
	message, card, err := cmd.execute(ctx, tx, owner, now)
	if err != nil {
		return "", nil, err
	}
	return message, card, tx.Commit()
}
func (c spendCommand) execute(ctx context.Context, tx *sql.Tx, owner string, now time.Time) (string, *financeCard, error) {
	if c.op == "budgets" {
		if c.period == "day" || c.period == "week" {
			return periodBudgetReport(ctx, tx, owner, c.key, c.period, now)
		}
		return budgetReport(ctx, tx, owner, c.key, c.page, now)
	}
	rules, err := spendRules(ctx, tx, owner)
	if err != nil {
		return "", nil, err
	}
	if c.op == "list" {
		if len(rules) == 0 {
			return "Chưa đặt nhắc chi tiêu. Thử nói “Nhắc tôi khi chi quá 200k mỗi ngày”.", nil, nil
		}
		var lines []string
		for _, r := range rules {
			start, end := spendRange(now, r.period)
			n, _, _, err := spendTotal(ctx, tx, owner, r.key, start, end)
			if err != nil {
				return "", nil, err
			}
			lines = append(lines, fmt.Sprintf("%s · %s · %s / %s", spendPeriod[r.period], spendLabel(r.key), vnd(float64(n)), vnd(float64(r.limit))))
		}
		return strings.Join(lines, "\n"), nil, nil
	}
	if _, ok := spendPeriod[c.period]; !ok {
		return "", nil, errors.New("invalid period")
	}
	var limit int64
	for _, r := range rules {
		if budgetKey(r.key) == c.key && r.period == c.period {
			c.key = r.key
			limit = r.limit
		}
	}
	label := spendLabel(c.key)
	freq := map[string]string{"day": "ngày", "week": "tuần", "month": "tháng"}[c.period]
	if c.op == "stop" {
		if limit == 0 {
			return "Chưa có nhắc " + label + " mỗi " + freq + ".", nil, nil
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM spend_rules WHERE user_id=$1 AND period=$2 AND group_key=$3", owner, c.period, c.key)
		return "Đã tắt nhắc " + label + " mỗi " + freq + ".", nil, err
	}
	start, end := spendRange(now, c.period)
	sum, count, refunded, err := spendTotal(ctx, tx, owner, c.key, start, end)
	if err != nil {
		return "", nil, err
	}
	status := fmt.Sprintf("%s · %d khoản", spendPeriod[c.period], count)
	if refunded > 0 {
		status = fmt.Sprintf("%s · %d khoản chi · Đã hoàn %s", spendPeriod[c.period], count, vnd(float64(refunded)))
		if c.key == "" {
			label = "Chi ròng"
		}
		if sum < 0 {
			status += " · Tiền hoàn vượt chi"
		}
	}
	if c.op == "trial" {
		remaining := float64(max(0, c.amount-max(0, sum)))
		card := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: end, Amount: &remaining, Title: morningTitle, Status: status,
			Rows:   []cardRow{{"Mức bạn chọn", float64(c.amount), ""}, {"Chi ròng hôm nay", float64(sum), ""}},
			Detail: "Chỉ tính thử theo mức bạn chọn, chưa kiểm tra số dư hoặc thay đổi nhắc chi tiêu."}
		if err := tx.QueryRowContext(ctx, "SELECT revision FROM financial_states WHERE user_id=$1", owner).Scan(&card.Revision); err != nil {
			return "", nil, err
		}
		if sum < 0 {
			card.Detail += " Tiền hoàn vượt chi không làm tăng mức bạn chọn."
		}
		if sum > c.amount {
			card.Rows = append(card.Rows, cardRow{"Đã vượt", float64(sum - c.amount), ""})
		}
		if limit > 0 && limit != c.amount {
			card.Rows = append(card.Rows, cardRow{"Mức nhắc mỗi ngày đang dùng", float64(limit), ""})
		}
		return reportReply(card).Message, &card, nil
	}
	if c.op == "query" && (categoryKey(c.key) == "ăn ngoài" || categoryKey(c.key) == "ăn nhà") {
		var unknown int
		err = tx.QueryRowContext(ctx, `SELECT count(*) FROM spend_items
 WHERE user_id=$1 AND spent_on BETWEEN $2 AND $3 AND NOT is_refund AND group_key='ăn uống'
 AND NOT (path && ARRAY['ăn ngoài','ăn nhà'])`, owner, start, end).Scan(&unknown)
		if err != nil {
			return "", nil, err
		}
		if unknown > 0 {
			status += fmt.Sprintf(" · Chưa tính %d khoản chưa rõ nơi ăn", unknown)
		}
	}
	if c.op == "set" {
		if limit == 0 && len(rules) >= 12 {
			return "Đã có 12 hạn mức. Hãy tắt một nhắc trước khi thêm.", nil, nil
		}
		limit = c.amount
		_, err = tx.ExecContext(ctx, `INSERT INTO spend_rules(user_id,period,group_key,limit_vnd,last_alert)
  VALUES($1,$2,$3,$4,CASE WHEN $5 THEN $6::date END)
  ON CONFLICT(user_id,period,group_key) DO UPDATE SET limit_vnd=excluded.limit_vnd,
  last_alert=CASE WHEN spend_rules.limit_vnd=excluded.limit_vnd THEN coalesce(excluded.last_alert,spend_rules.last_alert) ELSE excluded.last_alert END`, owner, c.period, c.key, limit, sum > limit, start)
		if err != nil {
			return "", nil, err
		}
		status = "Đã bật nhắc trong chat mỗi " + freq
	}
	amount := float64(sum)
	card := &financeCard{Version: 1, Type: "spending_limit", Currency: "VND", Date: end, Amount: &amount, Title: label, Status: status}
	if c.op == "items" {
		if err := tx.QueryRowContext(ctx, "SELECT revision FROM spend_index WHERE user_id=$1", owner).Scan(&card.Revision); err != nil {
			return "", nil, err
		}
		card.From, card.Category = start, c.key
		if count == 0 && refunded == 0 {
			card.Title = spendPeriod[c.period] + " chưa có khoản chi nào được lưu"
			if c.key != "" {
				card.Title += " cho " + spendLabel(c.key)
			}
			card.Detail = "Khoản đang chờ xác nhận chưa được tính vào sổ."
			return card.Title + ". " + card.Detail, card, nil
		}
		page := max(1, c.page)
		offset := (page - 1) * 8
		rows, err := tx.QueryContext(ctx, `SELECT category,amount,is_refund,to_char(spent_on,'DD/MM'),count(*) OVER()
 FROM spend_items `+spendFilter+`
 ORDER BY spent_on DESC, amount DESC, record_id LIMIT 8 OFFSET $6`, owner, start, end, categoryKey(c.key), spendBranch(c.key), offset)
		if err != nil {
			return "", nil, err
		}
		defer rows.Close()
		var n int
		for rows.Next() {
			var category, date string
			var value int64
			var refund bool
			if err = rows.Scan(&category, &value, &refund, &date, &n); err != nil {
				return "", nil, err
			}
			category = spendLabel(category)
			if secretChat.MatchString(category) {
				category = "Danh mục đã ẩn"
			}
			if refund {
				category = "Hoàn " + category
				value = -value
			}
			if start == end {
				date = ""
			}
			card.Rows = append(card.Rows, cardRow{Label: category, Amount: float64(value), Detail: date})
		}
		if err = rows.Err(); err != nil {
			return "", nil, err
		}
		if len(card.Rows) == 0 {
			card.Detail = fmt.Sprintf("Không còn khoản nào ở trang %d. Tổng chi ròng vẫn tính cho cả kỳ.", page)
		} else if page > 1 || n > len(card.Rows) {
			card.Detail = fmt.Sprintf("Trang %d/%d · Khoản %d–%d trong %d. Tổng chi ròng tính cho cả kỳ.", page, (n+7)/8, offset+1, offset+len(card.Rows), n)
			if offset+len(card.Rows) < n {
				card.SpendNext, card.SpendPeriod = page+1, c.period
				card.Detail += " Nhắn “Xem tiếp chi tiêu” để xem trang sau."
			}
		}
		return spendPeriod[c.period] + " · " + strings.TrimSpace(reportReply(*card).Message), card, nil
	}
	if c.op == "query" {
		card.From, card.Category = start, c.key
	}
	message := fmt.Sprintf("%s · %s · %s", status, label, vnd(amount))
	if limit > 0 {
		left, title := limit-sum, "Còn lại"
		if left < 0 {
			left = -left
			title = "Vượt hạn mức"
		}
		card.Rows = []cardRow{{"Hạn mức", float64(limit), ""}, {title, float64(left), ""}}
		message += " / " + vnd(float64(limit)) + " · " + title + " " + vnd(float64(left))
	}
	if c.op == "query" && limit == 0 && (count > 0 || refunded > 0) {
		card.Rows, card.More, err = spendBreakdown(ctx, tx, owner, c.key, start, end)
		if err != nil {
			return "", nil, err
		}
		if len(card.Rows) > 0 {
			card.Type = "spending"
			for _, row := range card.Rows {
				message += "\n• " + row.Label + ": " + vnd(row.Amount)
			}
			if card.More > 0 {
				message += fmt.Sprintf("\nCòn %d nhóm khác.", card.More)
			}
		}
	}
	return message, card, nil
}

func includeDueToday(d finance.Data, now time.Time, card *financeCard, msg string, offset int) string {
	local := now.In(spendZone)
	today := local.Format(time.DateOnly)
	var due []string
	count := 0
	for _, row := range paymentSchedule(d, local, true) {
		if row.Date != today || outflowLabels[row.Kind] == "" || row.Amount <= 0 {
			continue
		}
		count++
		if count <= offset || len(due) == 5 {
			continue
		}
		due = append(due, row.Name+" · "+vnd(row.Amount))
		card.DueToday = append(card.DueToday, cardRow{Label: row.Name, Amount: row.Amount})
	}
	if len(due) == 0 {
		return msg
	}
	note := "Dự kiến trả hôm nay (chưa tính vào chi):"
	if len(due) > 1 {
		note += "\n" + strings.Join(due[1:min(5, len(due))], "\n")
	}
	if count > offset+len(due) {
		card.DueNext = offset + len(due)
		note += fmt.Sprintf("\nCòn %d khoản khác.", count-card.DueNext)
	}
	note += "\n" + due[0] + dueCheckIn
	card.Detail = strings.TrimSpace(card.Detail + "\n\n" + note)
	return msg + "\n\n" + note
}
