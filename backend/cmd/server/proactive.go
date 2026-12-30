package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"financialsteward/backend/internal/finance"
)

// Cú writes first, at most twice a day, into today's chat. The text comes from
// the book alone, so it never spends an AI turn or sends data anywhere.

const proactiveTitle = "Cú nhắn bạn"

// proactiveSlot is empty outside the two daily windows, in Vietnam time.
func proactiveSlot(now time.Time) string {
	now = now.In(spendZone)
	minute := now.Hour()*60 + now.Minute()
	switch {
	case minute >= 8*60 && minute < 11*60:
		return "morning"
	case minute >= 19*60+30 && minute < 21*60+30:
		return "evening"
	}
	return ""
}

func shortDay(date string) string { return date[8:10] + "/" + date[5:7] }

// dueLines lists what must be paid from today through the given day.
func dueLines(d finance.Data, now time.Time, from, through string) (lines []string, total float64) {
	_, rows := weekSchedule(d, now)
	rows = slices.DeleteFunc(rows, func(r mcpDeadline) bool {
		return outflowLabels[r.Kind] == "" || r.Amount <= 0 || r.Date < from || r.Date > through
	})
	slices.SortStableFunc(rows, func(a, b mcpDeadline) int { return strings.Compare(a.Date, b.Date) })
	for i, r := range rows {
		total += r.Amount
		if i == 5 {
			lines = append(lines, "- Và "+strconv.Itoa(len(rows)-5)+" khoản khác")
		}
		if i >= 5 {
			continue
		}
		name := r.Name
		if name == "" || secretChat.MatchString(name) {
			name = outflowLabels[r.Kind]
		}
		lines = append(lines, "- "+shortDay(r.Date)+" · **"+vnd(r.Amount)+"** — "+name)
	}
	return lines, total
}

// limitLines reports only category limits that need attention.
func limitLines(d finance.Data, now time.Time) (lines []string) {
	for _, s := range periodBudgetStatuses(d, d.PeriodBudgets, now) {
		if s.Used > 0 && (s.Left < 0 || s.Used >= s.Budget.Limit*.8 || s.Spare != nil && *s.Spare < 0) {
			lines = append(lines, "- "+s.sentence())
		}
	}
	month := now.In(spendZone).Format("2006-01")
	for _, b := range d.Budgets {
		var used float64
		for _, t := range d.SpendingTransactions() {
			if strings.HasPrefix(t.Date, month) && t.Date <= now.In(spendZone).Format(time.DateOnly) && categoryWithin(t.Category, budgetKey(b.Category)) {
				used += t.Spending()
			}
		}
		switch {
		case b.Limit <= 0 || used < b.Limit*.8:
		case used > b.Limit:
			lines = append(lines, "- "+b.Category+" đã vượt ngân sách tháng "+vnd(used-b.Limit)+".")
		default:
			lines = append(lines, "- "+b.Category+" còn "+vnd(b.Limit-used)+" trong ngân sách tháng.")
		}
	}
	if len(lines) > 4 {
		lines = lines[:4]
	}
	return lines
}

// proactiveMessage is empty when nothing is worth interrupting the user for.
// recent means the user opened the app or wrote something in the last days.
func proactiveMessage(d finance.Data, now time.Time, slot string, recent bool) string {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	limits := limitLines(d, now)
	if slot == "morning" {
		var parts []string
		if lines, total := dueLines(d, now, today, day(3)); len(lines) > 0 {
			parts = append(parts, "Từ nay đến "+shortDay(day(3))+" bạn cần trả **"+vnd(total)+"**:\n"+strings.Join(lines, "\n"))
			if warning := weekNotice(d, now); warning != "" {
				parts = append(parts, strings.TrimSpace(strings.TrimSuffix(warning, priorityPrompt)))
			}
		}
		if len(limits) > 0 {
			parts = append(parts, "Các nhóm chi cần để ý:\n"+strings.Join(limits, "\n"))
		}
		if len(parts) == 0 {
			return ""
		}
		return "Chào buổi sáng! " + strings.Join(parts, "\n\n") + "\n\nBạn đã trả khoản nào hoặc muốn tính lại phần chi hôm nay thì nhắn Cú nhé."
	}

	var spent float64
	groups := map[string]float64{}
	for _, t := range d.SpendingTransactions() {
		if t.Date != today || t.Spending() == 0 {
			continue
		}
		spent += t.Spending()
		name, _, _ := strings.Cut(t.Category, ">")
		groups[strings.TrimSpace(name)] += t.Spending()
	}
	due, dueTotal := dueLines(d, now, day(1), day(1))
	if len(groups) == 0 && len(due) == 0 && !recent {
		return ""
	}
	var parts []string
	if len(groups) == 0 {
		parts = append(parts, "Hôm nay sổ chưa có khoản chi nào. Nếu có, bạn nhắn ngắn như “ăn trưa 45k” hoặc gửi ảnh chuyển khoản, Cú ghi giúp.")
	} else {
		names := make([]string, 0, len(groups))
		for name := range groups {
			names = append(names, name)
		}
		slices.SortFunc(names, func(a, b string) int {
			if groups[a] != groups[b] {
				if groups[a] > groups[b] {
					return -1
				}
				return 1
			}
			return strings.Compare(a, b)
		})
		text := "Hôm nay bạn đã chi **" + vnd(spent) + "**"
		if len(names) > 1 && groups[names[0]] > 0 {
			text += ", nhiều nhất là " + names[0] + " " + vnd(groups[names[0]])
		} else {
			text += " cho " + names[0]
		}
		parts = append(parts, text+". Còn khoản nào chưa ghi thì nhắn Cú nhé.")
	}
	if len(limits) > 0 {
		parts = append(parts, strings.Join(limits, "\n"))
	}
	if len(due) > 0 {
		parts = append(parts, "Ngày mai cần trả **"+vnd(dueTotal)+"**:\n"+strings.Join(due, "\n"))
	}
	return strings.Join(parts, "\n\n")
}

// appendTodayChat adds complete turn pairs to today's latest chat.
func appendTodayChat(ctx context.Context, tx *sql.Tx, owner string, turns []map[string]any) (string, json.RawMessage, error) {
	raw, err := json.Marshal(turns)
	if err != nil {
		return "", nil, err
	}
	var thread string
	err = tx.QueryRowContext(ctx, `UPDATE ai_chats SET messages=messages || $2::jsonb,updated_at=greatest(updated_at,now())
 WHERE user_id=$1 AND id=(SELECT id FROM ai_chats WHERE user_id=$1 AND updated_at >= `+chatMidnight+`
 ORDER BY updated_at DESC,id LIMIT 1) RETURNING id`, owner, raw).Scan(&thread)
	if errors.Is(err, sql.ErrNoRows) {
		thread, err = id()
		if err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO ai_chats(id,user_id,messages,updated_at) VALUES($1,$2,$3,now())", thread, owner, raw)
		}
	}
	return thread, raw, err
}

func (a *server) runProactive(ctx context.Context) {
	tick := time.NewTicker(2 * time.Minute)
	defer tick.Stop()
	for {
		batch, cancel := context.WithTimeout(ctx, 90*time.Second)
		_, err := a.sendProactive(batch, time.Now())
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Print("Proactive messages failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// sendProactive handles one batch. The primary key lets several replicas run
// it at once without sending twice.
func (a *server) sendProactive(ctx context.Context, now time.Time) (int, error) {
	slot := proactiveSlot(now)
	if slot == "" {
		return 0, nil
	}
	day := now.In(spendZone).Format(time.DateOnly)
	rows, err := a.db.QueryContext(ctx, `SELECT u.id, f.updated_at > $3::timestamptz-interval '3 days'
		OR EXISTS(SELECT 1 FROM ai_chats c WHERE c.user_id=u.id AND c.updated_at > $3::timestamptz-interval '3 days'
			AND EXISTS(SELECT 1 FROM jsonb_array_elements(c.messages) m WHERE m->>'role'='user' AND NOT m ? 'deviceEvent'))
		FROM users u JOIN financial_states f ON f.user_id=u.id
		WHERE u.proactive AND EXISTS(SELECT 1 FROM sessions s WHERE s.user_id=u.id AND s.expires_at>now())
		AND NOT EXISTS(SELECT 1 FROM proactive_messages p WHERE p.user_id=u.id AND p.day=$1 AND p.slot=$2)
		ORDER BY u.id LIMIT 200`, day, slot, now)
	if err != nil {
		return 0, err
	}
	type target struct {
		owner  string
		recent bool
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.owner, &t.recent); err != nil {
			rows.Close()
			return 0, err
		}
		targets = append(targets, t)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return 0, err
	}
	sent := 0
	var failed error
	for _, t := range targets {
		ok, err := a.sendProactiveTo(ctx, t.owner, t.recent, day, slot, now)
		if err != nil {
			// One damaged book must not silence everyone after it.
			failed = err
			continue
		}
		if ok {
			sent++
		}
	}
	return sent, failed
}

func (a *server) sendProactiveTo(ctx context.Context, owner string, recent bool, day, slot string, now time.Time) (bool, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var raw []byte
	if err := tx.QueryRowContext(ctx, "SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&raw); err != nil {
		return false, err
	}
	message := ""
	if d, err := finance.Decode(raw); err == nil {
		message = proactiveMessage(d, now, slot, recent)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO proactive_messages(user_id,day,slot,sent) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, owner, day, slot, message != "")
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	if message != "" {
		key, err := id()
		if err != nil {
			return false, err
		}
		if _, _, err := appendTodayChat(ctx, tx, owner, []map[string]any{
			{"role": "user", "deviceEvent": true, "content": proactiveTitle},
			{"role": "assistant", "proactive": key, "content": message},
		}); err != nil {
			return false, err
		}
	}
	return message != "", tx.Commit()
}

// proactiveSetting lets the user read or change whether Cú may write first.
func (a *server) proactiveSetting(w http.ResponseWriter, r *http.Request, s session) {
	var enabled bool
	var ai string
	if r.Method == http.MethodPut {
		var in struct {
			Enabled *bool `json:"enabled"`
			// Provider allowed to read the book in the background; empty withdraws.
			AI *string `json:"ai"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Enabled == nil && in.AI == nil {
			fail(w, 400, "Thiếu lựa chọn.")
			return
		}
		if in.AI != nil && *in.AI != "" && *in.AI != a.aiProvider() {
			fail(w, 428, "Nhà cung cấp AI đã thay đổi. Vui lòng xem lại quyền chia sẻ.")
			return
		}
		if _, err := a.db.ExecContext(r.Context(), "UPDATE users SET proactive=coalesce($2,proactive),agent_ai=coalesce($3,agent_ai) WHERE id=$1", s.user.ID, in.Enabled, in.AI); err != nil {
			fail(w, 503, "Chưa lưu được lựa chọn.")
			return
		}
	}
	if err := a.db.QueryRowContext(r.Context(), "SELECT proactive,agent_ai FROM users WHERE id=$1", s.user.ID).Scan(&enabled, &ai); err != nil {
		fail(w, 503, "Chưa đọc được lựa chọn.")
		return
	}
	response(w, 200, map[string]any{"enabled": enabled, "ai": ai})
}
