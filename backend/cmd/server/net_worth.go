package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

var worthQuestion = regexp.MustCompile(`^(cú ơi,? )?(tính |xem |cho (tôi|mình) xem )?(tổng )?(tài sản (ròng|thuần)|giá trị tài sản ròng|net worth)( (hiện tại|hôm nay|bây giờ))?( của (tôi|mình|em|anh|chị))?( (hiện tại|hôm nay|bây giờ))?( (đang |là |còn )?(bao nhiêu|bao nhiêu tiền))?$`)

const askWorthCash = "Để tính tài sản ròng, bạn muốn lưu tổng số dư hiện tại của tiền mặt và các tài khoản là bao nhiêu?"

func futureAdjustments(d finance.Data, today string) map[string]float64 {
	future := map[string]float64{}
	for _, r := range d.DebtReconciliations {
		if r.AsOf > today {
			future[r.DebtID] += r.Before - r.After
		}
	}
	for _, l := range d.Receivables {
		if l.Date > today && l.CardID != "" {
			future[l.CardID] -= l.Amount
		}
	}
	// Stored balances already reflect principal paid and card transactions.
	// Reverse only entries beyond today's cutoff from imported books.
	for _, p := range d.Payments {
		if p.Date > today {
			future[p.DebtID] += p.Principal
		}
	}
	for _, t := range d.Transactions {
		if t.CardID != "" && t.Date > today {
			future[t.CardID] -= t.Spending()
		}
	}
	return future
}

// Single-record receipts use the same cutoff as account totals.
func debtBalanceAt(d finance.Data, v finance.Debt, today string) float64 {
	if v.CreatedAt > today {
		return 0
	}
	return v.Balance + futureAdjustments(d, today)[v.ID]
}

func balancesAt(d finance.Data, today string) (loans, cards, due float64, future map[string]float64) {
	future = futureAdjustments(d, today)
	for _, l := range d.Receivables {
		due += loanProgress(l, today).Remaining
	}
	for _, v := range d.Debts {
		if v.CreatedAt > today {
			continue
		}
		balance := v.Balance + future[v.ID]
		if v.Kind == "card" {
			cards += balance
		} else {
			loans += balance
		}
	}
	return loans, cards, due, future
}

func netWorth(d finance.Data, today string) map[string]any {
	cash := finance.CurrentCash(d, today)
	loans, cards, due, _ := balancesAt(d, today)
	var capital float64
	incomplete := false
	for _, p := range d.Positions(today) {
		capital += float64(p.Remaining)
		incomplete = incomplete || !p.Known
	}
	var amount *float64
	if cash != nil {
		net := *cash + due + capital - loans - cards
		amount = &net
	}
	return map[string]any{
		"currency": "VND", "asOf": today, "cashBalanceRecorded": cash, "receivablePrincipal": due,
		"investmentCapital": capital, "missingInvestmentCapital": incomplete, "loanPrincipal": loans, "cardBalance": cards, "netWorthRecorded": amount,
		"note": "Recorded cash plus known unrecovered capital and outstanding receivable principal minus loans and card balances. No other asset valuations, projected income, or future interest. Null means missing total cash.",
	}
}

func worthReply(d finance.Data, today string) aiProposal {
	c := reportCard("query_net_worth", netWorth(d, today), d)
	if c.Amount == nil {
		return aiProposal{Message: askWorthCash}
	}
	return reportReply(c)
}

type loanTotals struct {
	Remaining float64 `json:"principalRemaining"`
	Repaid    float64 `json:"principalReceived"`
	Interest  float64 `json:"interestReceived"`
}

func loanProgress(l finance.Receivable, today string) loanTotals {
	if l.Date > today {
		return loanTotals{}
	}
	t := loanTotals{Remaining: l.Amount}
	for _, r := range l.Receipts {
		if r.Date <= today {
			t.Remaining -= r.Amount
			t.Repaid += r.Amount
			t.Interest += r.Interest
		}
	}
	return t
}

var loanQuestion = regexp.MustCompile(`^(?:cú ơi,? )?(?:ai (?:đang |còn )?nợ (?:tôi|mình|em|anh|chị)(?: bao nhiêu)?|([\p{L}\p{M} '-]{1,140}?) (?:đang |còn )?nợ (?:tôi|mình|em|anh|chị) bao nhiêu(?: tiền)?)$`)

const askBorrowerName = "Có nhiều tên gần giống nhau trong sổ. Bạn viết đầy đủ tên có dấu giúp Cú nhé?"

func loanReply(d finance.Data, name, today string) aiProposal {
	if name != "" {
		name = spendKey(name)
		key := searchText(name)
		found := ""
		for _, l := range d.Receivables {
			if l.Date > today || searchText(l.Borrower) != key {
				continue
			}
			candidate := spendKey(l.Borrower)
			if candidate == name {
				found = name
				break
			}
			if found != "" && found != candidate {
				found = "?"
			} else {
				found = candidate
			}
		}
		if found == "?" {
			return aiProposal{Message: askBorrowerName}
		}
		if found == "" {
			return aiProposal{Message: "Cú chưa tìm thấy khoản phải thu đúng tên này. Bạn kiểm tra lại tên trong sổ nhé?"}
		}
		name = found
	}
	var total, shared float64
	c := financeCard{Version: 1, Type: "net_worth", Title: "Còn phải thu", Currency: "VND", Date: today, Status: "Theo sổ", Amount: &total}
	for _, l := range d.Receivables {
		if l.Date > today || name != "" && spendKey(l.Borrower) != name {
			continue
		}
		t := loanProgress(l, today)
		if t.Remaining == 0 {
			continue
		}
		total += t.Remaining
		if l.BillID != "" {
			shared += t.Remaining
		}
		if len(c.Rows) >= 12 {
			c.More++
			continue
		}
		detail := "Cho vay · " + l.DateLabel()
		if l.BillID != "" {
			detail = "Chia hóa đơn · " + l.Date
		}
		if l.DueDate != "" {
			detail += " · Hạn " + l.DueDate
		}
		if name != "" && t.Repaid > 0 {
			detail += " · Đã thu lại " + vnd(t.Repaid)
		}
		if name != "" && t.Interest > 0 {
			detail += " · Lãi đã thu " + vnd(t.Interest)
		}
		c.Rows = append(c.Rows, cardRow{l.Borrower, t.Remaining, detail})
	}
	if total == 0 {
		c.Detail = "Không còn khoản phải thu trong phạm vi vừa hỏi."
	} else {
		c.Detail = fmt.Sprintf("Gốc cho vay %s · Tiền ứng hộ %s. Chưa tính vào tiền có thể chi.", vnd(total-shared), vnd(shared))
		if c.More > 0 {
			c.Detail += fmt.Sprintf(" Tổng đã gồm %d khoản khác.", c.More)
		}
	}
	return reportReply(c)
}

var debtListQuestion = regexp.MustCompile(`^(cú ơi,? )?((tôi|mình|em|anh|chị) (đang |còn |đang còn )?nợ (ai|những ai|bao nhiêu( tiền)?)|(tổng )?dư nợ( hiện tại)?( của (mình|tôi))?( là)? bao nhiêu|khoản (vay |nợ )?nào (có )?lãi( suất)? cao nhất)( hiện tại| lúc này)?$`)

func debtOverview(d finance.Data, today string) aiProposal {
	var total, cards float64
	c := financeCard{Version: 1, Type: "net_worth", Title: "Dư nợ theo sổ", Currency: "VND", Date: today, Status: "Chưa tính lãi và phí tương lai", Amount: &total}
	var open []finance.Debt
	for _, v := range currentDebts(d, today).Debts {
		if v.Balance <= 0 {
			continue
		}
		open = append(open, v)
		total += v.Balance
		if v.Kind == "card" {
			cards += v.Balance
		}
	}
	if len(open) == 0 {
		c.Detail = "Sổ chưa có khoản nào còn dư nợ."
		return reportReply(c)
	}
	sort.SliceStable(open, func(i, j int) bool { return open[i].APR > open[j].APR })
	var highest []string
	unknown, estimated := 0, 0
	for _, v := range open {
		kind := "Vay"
		if v.Kind == "card" {
			kind = "Thẻ"
		}
		rate := debtRate(v)
		switch {
		case v.APR > 0 && v.APR == open[0].APR:
			highest = append(highest, v.Name)
		case rate == "":
			unknown++
			rate = "Chưa rõ lãi suất"
		case v.APR == 0 && !v.InterestFree:
			estimated++
		}
		if len(c.Rows) >= 12 {
			c.More++
			continue
		}
		c.Rows = append(c.Rows, cardRow{v.Name, v.Balance, kind + " · " + rate})
	}
	c.Detail = fmt.Sprintf("Gốc vay %s · Dư nợ thẻ %s.", vnd(total-cards), vnd(cards))
	if len(highest) > 0 {
		c.Detail += " Trong các khoản có lãi suất cụ thể, cao nhất là " + strings.Join(highest, ", ") + " (" + strings.TrimPrefix(debtRate(open[0]), "Lãi suất: ") + ")."
	} else if unknown+estimated == 0 {
		c.Detail += " Tất cả đều được ghi là không tính lãi."
	} else {
		c.Detail += " Chưa đủ dữ liệu để xếp hạng lãi suất."
	}
	if estimated > 0 {
		c.Detail += fmt.Sprintf(" %d khoản chỉ có lãi ước tính, không dùng để xếp hạng.", estimated)
	}
	if cards > 0 {
		c.Detail += " Lãi suất thẻ không có nghĩa là bạn đã bị tính lãi."
	}
	if c.More > 0 {
		c.Detail += fmt.Sprintf(" Tổng đã gồm %d khoản khác.", c.More)
	}
	if unknown > 0 {
		c.Detail += fmt.Sprintf(" Còn %d khoản chưa rõ lãi suất. Bạn có thông tin lãi theo tháng hoặc năm của các khoản này không?", unknown)
	}
	return reportReply(c)
}

var extraDebtQuestion = regexp.MustCompile(`^(cú ơi,? )?((mình|tôi|em) )?(nên |có thể )?trả thêm (cho )?(nợ |vào )?(khoản (nợ |vay )?nào( trước)?|bao nhiêu( tiền)?)( tháng này)?$`)

const debtCashPrompt = "Để tính thử phần có thể trả thêm, hiện bạn có bao nhiêu tiền mặt và tiền trong tài khoản? Cú chỉ dùng số này để tính thử."
const debtLivingPrompt = "Mỗi tháng bạn cần giữ bao nhiêu cho sinh hoạt thiết yếu ngoài các hóa đơn đã lên lịch? Cú chỉ dùng số này để tính thử."

func debtTrialAnswers(messages []aiMessage) (cash, living *float64) {
	for i := len(messages) - 1; i >= 2 && i >= len(messages)-3; i -= 2 {
		prompt, answer := messages[i-1], messages[i]
		if prompt.Role != "assistant" || answer.Role != "user" || strings.ContainsAny(answer.Content, "?？") {
			break
		}
		amount, ok := chatVND(normalizedQuestion(answer.Content), true)
		if !ok {
			break
		}
		if prompt.Content == debtCashPrompt {
			cash = &amount
			break
		}
		if prompt.Content != debtLivingPrompt || living != nil {
			break
		}
		living = &amount
	}
	return
}

func extraDebtRoom(room cashRoom, livingKnown bool) *float64 {
	if room.FullPlanGap == nil || !livingKnown || room.Overdue > 0 || room.Estimated+room.EarlyEstimated > 0 {
		return nil
	}
	free := max(0, *room.Left-room.StatementExtra-room.GoalPlan)
	return &free
}

const debtReservePrompt = "Bạn muốn giữ lại bao nhiêu tiền dự phòng trước khi trả thêm nợ? Nếu không cần giữ, bạn có thể nhập 0."

const debtBillsPrompt = "Trước khi trả thêm nợ, bạn còn khoản nào phải trả đến cuối tháng ngoài sổ và chi phí sinh hoạt không? Cho Cú tổng tiền, hoặc 0 nếu không còn."

func extraDebtTrial(d finance.Data, now time.Time, args map[string]any) (aiProposal, bool) {
	trial, clean, known, valid := spendingAssumptions(d, now, args)
	if !valid {
		return aiProposal{}, false
	}
	livingKnown := trial.Preferences.PlanConfigured || trial.Preferences.Essentials > 0
	for key, raw := range clean {
		if key == "view" && raw == "extraDebt" {
			continue
		}
		n, ok := raw.(float64)
		if !ok || n < 0 || n > 9e15 || n != math.Trunc(n) {
			return aiProposal{}, false
		}
		switch key {
		case "trialCash":
			trial.CashOpening = nil
			trial = withTrialCash(trial, now, &n)
		case "trialReserve":
			trial.Preferences.Reserve = n
		case "trialEssentials":
			trial.Preferences.Essentials = n
			livingKnown = true
		default:
			return aiProposal{}, false
		}
	}
	reply := extraDebtPlan(trial, now.In(spendZone).Format(time.DateOnly), spendingRoom(trial, now), livingKnown)
	if c := reply.report; c != nil && c.Amount != nil {
		c.Status = "Tính thử"
		reserveKnown := trial.Preferences.PlanConfigured || trial.Preferences.Reserve > 0 || clean["trialReserve"] != nil
		pending := !known && *c.Amount > 0
		if pending {
			c.Amount = nil
			c.Detail = "Chưa đủ dữ liệu để khuyên trả sớm. " + debtBillsPrompt
			c.Status = "Tạm tính trước các khoản ngoài sổ"
		} else if !reserveKnown && *c.Amount > 0 {
			c.Amount = nil
			c.Status = "Chưa tính dự phòng"
			c.Detail = debtReservePrompt
		} else {
			c.Detail += " Các số tính thử không thay đổi sổ."
		}
		reply = reportReply(*c)
		if pending || known {
			reply.snapshot.ExtraDebt = map[string]float64{"trialEssentials": trial.Preferences.Essentials}
			if known {
				var total float64
				for _, bill := range args["unlistedBills"].([]any) {
					total += bill.(float64)
				}
				reply.snapshot.ExtraDebt["billTotal"] = total
			}
			for _, key := range []string{"trialCash", "trialReserve"} {
				if n, ok := clean[key].(float64); ok {
					reply.snapshot.ExtraDebt[key] = n
				}
			}
		}
	}
	return reply, true
}

func extraDebtPlan(d finance.Data, today string, room cashRoom, livingKnown bool) aiProposal {
	var target finance.Debt
	snowball := d.Preferences.Strategy == "snowball"
	unknown := ""
	hasDebt := false
	snapshot := currentDebts(d, today)
	paid := paymentsByDebt(snapshot.Payments)
	now, _ := time.Parse(time.DateOnly, today)
	through := max(room.spendThrough, time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
	byDebt := make(map[string][]finance.Payment)
	for _, p := range snapshot.Payments {
		byDebt[p.DebtID] = append(byDebt[p.DebtID], p)
	}
	for _, v := range snapshot.Debts {
		if v.Balance <= 0 {
			continue
		}
		hasDebt = true
		if v.Kind == "card" {
			v.Balance -= room.reservedStatements[v.ID]
		} else if v.FixedPlan != nil || projectsPrincipal(v) {
			// Only a fully covered contract or an interest-free principal schedule
			// can be excluded without knowing the split of each installment.
			reserved := 0.0
			one := finance.Data{Debts: []finance.Debt{v}, Payments: byDebt[v.ID]}
			for month := now; month.Format(time.DateOnly) <= through; month = month.AddDate(0, 1, 1-month.Day()) {
				for _, row := range scheduleAsOf(one, month, true, today) {
					if row.Date <= through && row.Kind == "recurring_estimate" {
						reserved += row.Amount
					}
				}
			}
			if v.FixedPlan == nil {
				v.Balance -= reserved
			} else if left := remainingPlan(v, paid[v.ID]); left != nil && reserved >= left.Total {
				continue
			}
		} else {
			for _, row := range v.Installments {
				if row.Date[:7] == today[:7] || row.Date > today && row.Date <= room.spendThrough {
					v.Balance -= finance.InstallmentRemainingParts(v, row, snapshot.Payments).Principal
				}
			}
		}
		if v.Balance <= 0 {
			continue
		}
		if v.APR == 0 && !v.InterestFree && unknown == "" {
			unknown = v.Name
		}
		if target.Balance == 0 || snowball && v.Balance < target.Balance || !snowball && v.APR > target.APR {
			target = v
		}
	}
	if !hasDebt {
		return aiProposal{Message: "Sổ chưa có khoản nào còn dư nợ."}
	}
	switch {
	case room.Incomplete:
		return aiProposal{Message: room.question}
	case room.EarlyQuestion != "":
		return aiProposal{Message: room.EarlyQuestion}
	case room.Cash == nil:
		return aiProposal{Message: debtCashPrompt}
	case room.StatementCheck:
		return aiProposal{Message: "Sao kê chưa khớp. Bạn còn phải trả bao nhiêu trên sao kê thẻ kỳ này?"}
	case !livingKnown:
		return aiProposal{Message: debtLivingPrompt}
	case room.Overdue > 0 || room.Estimated+room.EarlyEstimated > 0:
		item, total := room.firstEstimate, room.Estimated+room.EarlyEstimated
		label, rest := "Tạm tính", "Các khoản tạm tính khác"
		question := "Ngày và số tiền phải trả thực tế của khoản này là bao nhiêu?"
		if room.Overdue > 0 {
			item, total = room.firstOverdue, room.Overdue
			label, rest = "Quá hạn theo sổ", "Các khoản quá hạn khác"
			question = "Bạn đã thanh toán khoản này chưa?"
		}
		name := estimatedPayment.ReplaceAllString(item.Name, "")
		day, _ := time.Parse(time.DateOnly, item.Date)
		rows := []cardRow{{name, item.Amount, label + " · " + day.Format("02/01/2006")}}
		if total > item.Amount {
			rows = append(rows, cardRow{rest, total - item.Amount, ""})
			question = "Đối chiếu " + name + " trước nhé. " + question
		}
		return reportReply(financeCard{
			Version: 1, Type: "spendable", Currency: "VND", Date: today,
			Title: "Tiền dư trước khi trả thêm", Status: "Chưa đủ dữ liệu",
			Rows: rows, Detail: question,
		})
	}
	free := extraDebtRoom(room, livingKnown)
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: today, Title: "Tiền dư trước khi trả thêm", Amount: free, Status: "Theo số dư hôm nay"}
	c.Rows = []cardRow{{"Số dư hiện tại", *room.Cash, ""}, {"Hóa đơn và nợ đến hạn", room.Due + room.EarlyDue + room.StatementExtra, ""}, {"Sinh hoạt và dự phòng", room.Essentials + room.Reserve, ""}, {"Tiết kiệm", room.Saved + room.GoalPlan, "Đã dành và cần góp tháng này"}}
	if room.StatementExtra > 0 {
		c.Rows[1].Detail = "Gồm phần còn lại để trả đủ sao kê"
	}
	switch {
	case *free == 0:
		c.Detail = "Chưa nên trả thêm. Ưu tiên sinh hoạt và các khoản đến hạn."
		if gap := *room.FullPlanGap; gap > 0 {
			c.Detail += " Để giữ đủ kế hoạch hiện còn thiếu " + vnd(gap) + "."
		}
	case target.Balance == 0:
		c.Detail = "Đã giữ đủ tiền cho toàn bộ dư nợ theo lịch. Bạn chỉ cần thanh toán đúng hạn."
	case !snowball && unknown != "":
		c.Detail = "Chưa thể so lãi suất. Khoản " + unknown + " có lãi bao nhiêu mỗi năm hay không tính lãi?"
	case !snowball && target.InterestFree:
		c.Detail = "Các khoản còn lại đều không tính lãi. Không cần trả sớm để tiết kiệm lãi."
	default:
		reason := "lãi suất cao nhất · " + debtRate(target)
		if snowball {
			reason = "dư nợ nhỏ nhất sau khi trả theo lịch"
		}
		c.Detail = "Xem xét " + target.Name + " trước (" + reason + "). "
		if target.Kind != "card" && target.FixedPlan == nil && (target.RepaymentType == "flexible" || len(target.Installments) > 0 || projectsPrincipal(target)) {
			c.Rows = append(c.Rows, cardRow{"Giới hạn trả thêm cho " + target.Name, min(*free, target.Balance), "Không vượt phần gốc chưa giữ theo lịch, chưa tính phí trả trước"})
		}
		if target.Kind == "card" {
			c.Detail += "Phép tính đã trừ tiền sao kê. Kiểm tra dư nợ thực sự chịu lãi sau khi trả sao kê trước khi trả thêm."
		} else {
			c.Detail += "Kiểm tra phí trả trước và phần gốc còn lại sau kỳ bắt buộc. Chỉ trả thêm khi có lợi."
		}
	}
	c.Detail += " Đây là phần dư theo sổ, không phải số tiền tất toán."
	return reportReply(c)
}
