package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
	"golang.org/x/text/unicode/norm"
)

// Keep the original category searchable alongside a small, explicit set of parent groups.
// No inference from private notes or merchants.
func spendKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(norm.NFC.String(s)), " "))
}

var categoryAliases = map[string]string{
	"ăn tại nhà": "ăn nhà", "cafe": "cà phê", "cafe sữa": "cà phê sữa",
	"ca cao": "cacao", "xăng xe": "xăng", "học tập": "giáo dục",
	"nhà cửa": "nhà ở", "vui chơi giải trí": "giải trí",
	"y tế": "sức khỏe", "sức khoẻ": "sức khỏe",
}

func categoryKey(label string) string {
	key := spendKey(label)
	if canonical, ok := categoryAliases[key]; ok {
		return canonical
	}
	return key
}

// Parent links describe labels only. A drink alone never implies dining out.
var spendParents = map[string]string{
	"ăn ngoài": "ăn uống", "ăn nhà": "ăn uống", "đồ ăn": "ăn uống", "ăn sáng": "ăn uống", "ăn trưa": "ăn uống", "ăn tối": "ăn uống", "ăn vặt": "ăn uống",
	"đồ uống": "ăn uống", "cà phê": "đồ uống", "trà sữa": "đồ uống", "cacao": "đồ uống", "cà phê sữa": "cà phê", "cà phê đen": "cà phê", "cà phê đá": "cà phê",
	"đi chợ": "ăn nhà", "thực phẩm": "ăn nhà", "nhà hàng": "ăn ngoài",
	"xăng": "đi lại", "taxi": "đi lại", "xe buýt": "đi lại", "giao thông": "đi lại",
	"giải trí": "hưởng thụ", "du lịch": "hưởng thụ", "làm đẹp": "hưởng thụ", "mỹ phẩm": "hưởng thụ", "phim ảnh ca nhạc": "hưởng thụ",
	"thuê nhà": "nhà ở", "điện nước": "nhà ở", "tiền nhà": "nhà ở",
	"cưới": "hiếu hỉ", "đám cưới": "hiếu hỉ", "đám tang": "hiếu hỉ", "mừng cưới": "hiếu hỉ", "quà biếu": "hiếu hỉ", "mừng tuổi": "hiếu hỉ",
	"thuốc": "sức khỏe", "khám bệnh": "sức khỏe", "học phí": "giáo dục", "phần mềm": "công nghệ", "ai": "công nghệ",
}

func spendPath(category string) []string {
	var path []string
	for _, part := range strings.Split(category, ">") {
		node := categoryKey(part)
		if node == "" {
			continue
		}
		branch := []string{node}
		// Older flat labels can include a purpose after a known category.
		// Keep the original leaf searchable; explicit paths take precedence.
		if !strings.Contains(category, ">") && spendParents[node] == "" {
			for prefix := node; ; {
				i := strings.LastIndexByte(prefix, ' ')
				if i < 0 {
					break
				}
				prefix = prefix[:i]
				if key := categoryKey(prefix); spendParents[key] != "" {
					node = key
					branch = []string{node, branch[0]}
					break
				}
			}
		}
		for parent := spendParents[node]; parent != ""; parent = spendParents[parent] {
			branch = append([]string{parent}, branch...)
		}
		if len(path) > 0 && path[0] != branch[0] {
			branch = []string{node}
		}
		for _, name := range branch {
			if !slices.Contains(path, name) {
				path = append(path, name)
			}
		}
	}
	if len(path) == 0 {
		return []string{"khác"}
	}
	return path
}

type spendItem struct {
	ID, Day, Category, Parent string
	Path                      []string
	Amount                    int64
	Refund                    bool
}

// Called with the financial_states row locked. A stale revision forces a rebuild.
func syncSpendIndex(ctx context.Context, tx *sql.Tx, owner string, rev int64, old, next []finance.Transaction, rebuild bool) error {
	before := make(map[string]finance.Transaction, len(old))
	if rebuild {
		if _, err := tx.ExecContext(ctx, "DELETE FROM spend_items WHERE user_id=$1", owner); err != nil {
			return err
		}
	} else {
		for _, v := range old {
			if v.Spending() != 0 {
				before[v.ID] = v
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO spend_index(user_id,revision,path_version) VALUES($1,$2,4)
 ON CONFLICT(user_id) DO UPDATE SET revision=excluded.revision,path_version=4`, owner, rev); err != nil {
		return err
	}
	var up []spendItem
	for _, v := range next {
		if v.Spending() == 0 {
			continue
		}
		prior, ok := before[v.ID]
		delete(before, v.ID)
		if ok && prior.Spending() == v.Spending() && prior.Date == v.Date && prior.Category == v.Category {
			continue
		}
		key := spendKey(v.Category)
		path := spendPath(key)
		up = append(up, spendItem{v.ID, v.Date, key, path[0], path, int64(v.Amount), v.RefundOf != ""})
	}
	if len(before) > 0 {
		ids := make([]string, 0, len(before))
		for id := range before {
			ids = append(ids, id)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM spend_items WHERE user_id=$1 AND record_id=ANY($2::text[])", owner, ids); err != nil {
			return err
		}
	}
	if len(up) == 0 {
		return nil
	}
	payload, err := json.Marshal(up)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO spend_items(user_id,record_id,spent_on,category,group_key,path,amount,is_refund)
 SELECT $1,"ID","Day","Category","Parent","Path","Amount","Refund" FROM jsonb_to_recordset($2::jsonb)
 AS v("ID" text,"Day" date,"Category" text,"Parent" text,"Path" text[],"Amount" bigint,"Refund" boolean)
 ON CONFLICT(user_id,record_id) DO UPDATE SET spent_on=excluded.spent_on,category=excluded.category,group_key=excluded.group_key,path=excluded.path,amount=excluded.amount,is_refund=excluded.is_refund`, owner, payload)
	return err
}

func ensureSpendIndex(ctx context.Context, tx *sql.Tx, owner string) error {
	var rev int64
	var indexed sql.NullInt64
	// A join started before a concurrent writer committed can return the new
	// locked revision but the old index. Read the index after taking the lock.
	if err := tx.QueryRowContext(ctx, "SELECT revision FROM financial_states WHERE user_id=$1 FOR UPDATE", owner).Scan(&rev); err != nil {
		return err
	}
	err := tx.QueryRowContext(ctx, "SELECT (SELECT revision FROM spend_index WHERE user_id=$1 AND path_version=4)", owner).Scan(&indexed)
	if err != nil || indexed.Valid && indexed.Int64 == rev {
		return err
	}
	var raw []byte
	if err = tx.QueryRowContext(ctx, "SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&raw); err != nil {
		return err
	}
	d, err := finance.Decode(raw)
	if err != nil {
		return err
	}
	return syncSpendIndex(ctx, tx, owner, rev, nil, d.SpendingTransactions(), true)
}

var spendZone = time.FixedZone("ICT", 7*3600)

func spendRange(now time.Time, period string) (string, string) {
	end := now.In(spendZone)
	start := end
	switch period {
	case "yesterday":
		start = end.AddDate(0, 0, -1)
		end = start
	case "week", "last_week":
		start = end.AddDate(0, 0, -(int(end.Weekday())+6)%7)
		if period == "last_week" {
			end = start.AddDate(0, 0, -1)
			start = start.AddDate(0, 0, -7)
		}
	case "month", "last_month":
		start = end.AddDate(0, 0, 1-end.Day())
		if period == "last_month" {
			end = start.AddDate(0, 0, -1)
			start = start.AddDate(0, -1, 0)
		}
	}
	return start.Format(time.DateOnly), end.Format(time.DateOnly)
}

var spendPeriod = map[string]string{"day": "Hôm nay", "week": "Tuần này", "last_week": "Tuần trước", "month": "Tháng này", "yesterday": "Hôm qua", "last_month": "Tháng trước"}

func spendLabel(key string) string {
	if key == "" {
		return "Tổng chi"
	}
	r := []rune(key)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// A bare name matches any level. A qualified name must match the whole
// branch from its root, including inferred parents and aliases.
const spendFilter = ` WHERE user_id=$1 AND spent_on BETWEEN $2 AND $3 AND
 CASE WHEN $4='' THEN true WHEN $5::text[] IS NULL THEN $4=ANY(path) OR category=$4
 ELSE path[1:cardinality($5)]=$5 END`

func spendBranch(key string) []string {
	if !strings.Contains(key, ">") {
		return nil
	}
	return spendPath(key)
}

func spendTotal(ctx context.Context, tx *sql.Tx, owner, key, start, end string) (int64, int, int64, error) {
	var sum, refunded int64
	var count int
	err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(CASE WHEN is_refund THEN -amount ELSE amount END),0), count(*) FILTER (WHERE NOT is_refund), coalesce(sum(amount) FILTER (WHERE is_refund),0) FROM spend_items
 `+spendFilter, owner, start, end, categoryKey(key), spendBranch(key)).Scan(&sum, &count, &refunded)
	return sum, count, refunded, err
}

// Show the next level, counting every transaction once, including unattributed parent entries.
func spendBreakdown(ctx context.Context, tx *sql.Tx, owner, key, start, end string) ([]cardRow, int, error) {
	rows, err := tx.QueryContext(ctx, `WITH groups AS (
 SELECT CASE WHEN $4='' THEN path[1] ELSE path[coalesce(cardinality($5::text[]),array_position(path,$4))+1] END AS child,
 sum(CASE WHEN is_refund THEN -amount ELSE amount END) AS net
 FROM spend_items `+spendFilter+`
 GROUP BY 1)
 SELECT coalesce(child,''),net,count(*) OVER() FROM groups ORDER BY net DESC,child LIMIT 5`, owner, start, end, categoryKey(key), spendBranch(key))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []cardRow
	var count int
	for rows.Next() {
		var name string
		var net int64
		if err = rows.Scan(&name, &net, &count); err != nil {
			return nil, 0, err
		}
		if name == "" {
			if count == 1 {
				continue
			}
			name = "Chưa chia nhóm"
		}
		out = append(out, cardRow{Label: spendLabel(name), Amount: float64(net)})
	}
	return out, max(0, count-5), rows.Err()
}

type spendRule struct {
	period, key string
	limit       int64
	notified    string
}

func spendRules(ctx context.Context, tx *sql.Tx, owner string) ([]spendRule, error) {
	rows, err := tx.QueryContext(ctx, `SELECT period,group_key,limit_vnd,coalesce(to_char(last_alert,'YYYY-MM-DD'),'') FROM spend_rules WHERE user_id=$1 ORDER BY period,group_key`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rules []spendRule
	for rows.Next() {
		var r spendRule
		if err = rows.Scan(&r.period, &r.key, &r.limit, &r.notified); err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

// Return one notice per rule and period. A correction updates the displayed
// total immediately without re-arming an already delivered warning.
func spendAfterWrite(ctx context.Context, tx *sql.Tx, owner string, rev int64, before, after finance.Data, now time.Time, added, receipt []finance.Transaction) ([]cardRow, error) {
	var indexed int64
	err := tx.QueryRowContext(ctx, "SELECT CASE WHEN path_version=4 THEN revision ELSE -1 END FROM spend_index WHERE user_id=$1", owner).Scan(&indexed)
	if errors.Is(err, sql.ErrNoRows) {
		// The compact append path requires a current index. A missing index
		// therefore always has the complete after image available.
		indexed = -1
	} else if err != nil {
		return nil, err
	}
	budgets, short := after.Budgets, after.PeriodBudgets
	if added != nil && indexed == rev-1 {
		before, after = finance.Data{}, finance.Data{Transactions: added}
	}
	if err = syncSpendIndex(ctx, tx, owner, rev, before.SpendingTransactions(), after.SpendingTransactions(), indexed != rev-1); err != nil {
		return nil, err
	}
	rules, err := spendRules(ctx, tx, owner)
	if err != nil {
		return nil, err
	}
	var warnings []cardRow
	for _, r := range rules {
		start, end := spendRange(now, r.period)
		if r.notified == start {
			continue
		}
		total, _, _, err := spendTotal(ctx, tx, owner, r.key, start, end)
		if err != nil {
			return nil, err
		}
		if total <= r.limit {
			continue
		}
		if _, err = tx.ExecContext(ctx, "UPDATE spend_rules SET last_alert=$4 WHERE user_id=$1 AND period=$2 AND group_key=$3", owner, r.period, r.key, start); err != nil {
			return nil, err
		}
		warnings = append(warnings, cardRow{fmt.Sprintf("%s · %s vượt", spendPeriod[r.period], spendLabel(r.key)), float64(total - r.limit), "Hạn mức " + vnd(float64(r.limit))})
	}
	// Compare only newly posted purchases. Never treat an edit or import as a receipt.
	today := now.In(spendZone).Format(time.DateOnly)
	var ids []string
	for _, row := range receipt {
		if row.Date == today && row.Spending() > 0 {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) > 0 {
		var category string
		var amount, median int64
		err = tx.QueryRowContext(ctx, `WITH recent AS (
 SELECT DISTINCT ON (path) path,group_key,category,amount,spent_on FROM spend_items
 WHERE user_id=$1 AND record_id=ANY($2::text[]) AND NOT is_refund
 ORDER BY path,amount DESC,record_id
), stats AS (
 SELECT r.path,r.category,r.amount,
 percentile_disc(0.5) WITHIN GROUP (ORDER BY h.amount) AS typical,
 percentile_disc(0.9) WITHIN GROUP (ORDER BY h.amount) AS high
 FROM recent r JOIN spend_items h ON h.user_id=$1 AND h.group_key=r.group_key AND h.path=r.path
 AND h.spent_on >= r.spent_on-90 AND h.spent_on < r.spent_on AND NOT h.is_refund
 GROUP BY r.path,r.category,r.amount HAVING count(DISTINCT h.spent_on)>=5
)
SELECT category,amount,typical FROM stats WHERE amount>=3*typical AND amount>high
ORDER BY amount-typical DESC,category LIMIT 1`, owner, ids).Scan(&category, &amount, &median)
		if err == nil {
			warnings = append(warnings, cardRow{fmt.Sprintf("Kiểm tra lại %s nhé: %s, trung vị 90 ngày là", category, vnd(float64(amount))), float64(median), "So sánh từng lần chi cùng danh mục trước hoàn tiền."})
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	notices, err := periodCrossings(ctx, tx, owner, short, rules, before, after, now)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, notices...)
	if len(budgets) == 0 {
		return warnings, nil
	}
	start, end := spendRange(now, "month")
	old, next := budgetSpend(before, start, end), budgetSpend(after, start, end)
	// Compact writes only contain new rows. Resolve affected caps (including
	// parents) against the index before displaying any child's remaining room.
	affected := map[string]int64{}
	for _, b := range budgets {
		if k := budgetKey(b.Category); next[k] > old[k] {
			addBudgetSpend(affected, spendPath(b.Category), 1)
		}
	}
	if len(affected) == 0 {
		return warnings, nil
	}
	monthly := map[string]int64{}
	for _, b := range budgets {
		key := budgetKey(b.Category)
		if affected[key] == 0 && next[key] <= old[key] {
			continue
		}
		used, _, _, err := spendTotal(ctx, tx, owner, key, start, end)
		if err != nil {
			return nil, err
		}
		monthly[key] = used
	}
	caps := budgetDailyLimits(budgets, monthly, 1)
	local := now.In(spendZone)
	days := time.Date(local.Year(), local.Month()+1, 0, 0, 0, 0, 0, spendZone).Day() - local.Day() + 1
	// A child can show exactly its parent's remaining room. Emit the binding
	// cap once, regardless of budget order. Independent overages stay distinct.
	near := map[string]int{}
	for _, b := range budgets {
		key := budgetKey(b.Category)
		delta := next[key] - old[key]
		if delta <= 0 || b.Limit <= 0 {
			continue
		}
		used := monthly[key]
		// A matching rule only covers overspending, not the 80% or full-cap milestones.
		if float64(used) > b.Limit && slices.ContainsFunc(rules, func(r spendRule) bool {
			return r.period == "month" && budgetKey(r.key) == key && float64(r.limit) == b.Limit
		}) {
			continue
		}
		if notice, ok := budgetCrossing(b, float64(used-delta), float64(used)); ok {
			if float64(used) < b.Limit {
				if caps[key] < notice.Amount {
					notice.Label = b.Category + " · Theo hạn mức chung còn tối đa"
					notice.Amount = caps[key]
				}
				notice.Detail += fmt.Sprintf(" · %s/ngày trong %d ngày, kể cả hôm nay", vnd(math.Floor(notice.Amount/float64(days))), days)
				near[key] = len(warnings)
			}
			warnings = append(warnings, notice)
		}
	}
	for _, b := range budgets {
		key := budgetKey(b.Category)
		i, ok := near[key]
		if !ok || caps[key] == 0 {
			continue
		}
		path := spendPath(b.Category)
		for n := 1; n < len(path); n++ {
			parent := strings.Join(path[:n], " > ")
			if j, exists := near[parent]; exists && parent != key && caps[parent] == caps[key] {
				warnings[j].Detail += " · Chung với " + b.Category
				warnings[i].Label = ""
				break
			}
		}
	}
	return slices.DeleteFunc(warnings, func(row cardRow) bool { return row.Label == "" }), nil
}
