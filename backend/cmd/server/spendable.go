package main

import (
	"financialsteward/backend/internal/finance"
	"iter"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var roomQuestion = regexp.MustCompile(`^(cuối tháng( này)?( tôi| mình)?( còn (lại )?bao nhiêu( tiền)?)?|(tháng này,? |từ giờ đến cuối tháng )?(tôi |mình |em |anh |chị )?((còn )?(được |có thể )(chi|tiêu|xài)( thêm)? bao nhiêu( tiền)?|còn (chi|tiêu|xài) được bao nhiêu( tiền)?|còn bao nhiêu( tiền)? (để (chi|tiêu|xài)|(chi|tiêu|xài) được))( nữa)?( tháng này| đến cuối tháng)?)$`)

type scheduleGap struct {
	FirstDate string  `json:"firstDate"`
	First     float64 `json:"firstVND"`
	PeakDate  string  `json:"peakDate"`
	Peak      float64 `json:"peakVND"`
}

func (g *scheduleGap) include(day string, short float64) *scheduleGap {
	if short <= 0 {
		return g
	}
	if g == nil {
		g = &scheduleGap{FirstDate: day}
	}
	// Include all debits on the first day, even when several fall due together.
	if day == g.FirstDate {
		g.First = max(g.First, short)
	}
	if short > g.Peak {
		g.Peak, g.PeakDate = short, day
	}
	return g
}

type cashRoom struct {
	firstEstimate, firstOverdue mcpDeadline
	spendThrough                string
	reservedStatements          map[string]float64
	EarlyStatementExtra         float64      `json:"nextMonthStatementExtraIncluded,omitempty"`
	EarlyEstimated              float64      `json:"nextMonthEstimatedIncluded,omitempty"`
	EarlyDue                    float64      `json:"nextMonthDueWithinWeek,omitempty"`
	EarlyQuestion               string       `json:"nextMonthPaymentQuestion,omitempty"`
	ProtectedGap                *scheduleGap `json:"gapToProtectReserveAndSavings,omitempty"`
	StatementExtra              float64      `json:"extraToPayStatements,omitempty"`
	FullPlanGap                 *float64     `json:"cashGapAfterStatementsAndGoals"`
	StatementRoom               *float64     `json:"spendableIfStatementsPaid,omitempty"`
	StatementCheck              bool         `json:"verifyStatementBalance,omitempty"`
	unpaidBills, flexibleUsed   float64
	paidBillIDs                 map[string]bool
	PaidBills                   float64 `json:"paidBillsThisMonth"`
	GoalPlan                    float64 `json:"savingsNeededThroughMonthEnd"`
	goalContributions           [3]float64
	overdueGoals, undated       int

	Gap           *scheduleGap `json:"scheduledCashGap,omitempty"`
	Carry         float64      `json:"priorUnpaidCashPlans"`
	Saved         float64      `json:"allocatedSavings"`
	Cash          *float64     `json:"cashBalanceRecorded"`
	Due           float64      `json:"unpaidThroughMonthEnd"`
	Estimated     float64      `json:"estimatedIncluded,omitempty"`
	Overdue       float64      `json:"overdueIncluded"`
	Incoming      float64      `json:"expectedIncomeRemaining"`
	EssentialUsed float64      `json:"essentialPurchasesKeptThisMonth"`
	// Part of EssentialUsed inferred from categories, limited to what reduced Essentials.
	EssentialAssumed float64  `json:"essentialInferredFromCategory,omitempty"`
	Essentials       float64  `json:"essentialRemainingOutsideSchedule"`
	Reserve          float64  `json:"reserve"`
	Left             *float64 `json:"afterKnownCommitments"`
	Spendable        *float64 `json:"spendableNow"`
	Forecast         *float64 `json:"monthEndBySchedule"`
	Incomplete       bool     `json:"incompleteObligations"`
	question         string
}

func checkPaymentMarkers(rows []mcpDeadline) string {
	for _, row := range rows {
		switch row.Kind {
		case "card_bank_minimum_check":
			return "Ngân hàng đã ghi nhận đủ khoản tối thiểu của thẻ đáo hạn chưa?"
		case "installment_reconciliation":
			return "Sau khi trả hết gốc khoản " + strings.TrimPrefix(row.Name, "Đối soát lãi, phí theo lịch: ") + ", bạn còn phải trả lãi hoặc phí theo lịch này không?"
		case "rollover":
			return "Bạn cần tự trả bao nhiêu tiền cho kỳ đáo hạn?"
		}
	}
	return ""
}

// Don't roll an unmatched prior installment into this month's payment:
// the lender may have already rescheduled it or applied an early payment.
func priorShortfall(v finance.Debt, payments []finance.Payment, now time.Time) (string, float64) {
	for period, left := range priorShortfalls(v, payments, now) {
		return period, left
	}
	return "", 0
}

func priorShortfalls(v finance.Debt, payments []finance.Payment, now time.Time) iter.Seq2[string, float64] {
	return func(yield func(string, float64) bool) {
		month := now.Format("2006-01")
		for _, row := range v.Installments {
			if row.Date >= month+"-01" {
				break
			}
			if left := finance.InstallmentRemaining(v, row, payments); left > 0 && !yield(row.Date[8:]+"/"+row.Date[5:7]+"/"+row.Date[:4], left) {
				return
			}
		}
		if v.FixedPlan == nil && (len(v.Installments) > 0 || v.Kind == "card" || v.RepaymentType != "installment" || v.Minimum <= 0 || v.DueDay <= 0) {
			return
		}
		prior := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, now.Location())
		period := prior.Format("2006-01")
		var principal float64
		paid := map[string]float64{}
		for _, p := range payments {
			if p.DebtID != v.ID {
				continue
			}
			key := p.Period
			if key == "" && len(p.Date) >= 7 {
				key = p.Date[:7]
			}
			paid[key] += p.Principal + p.Interest + p.Fee
			if key == period {
				principal += p.Principal
			}
		}
		if v.FixedPlan == nil {
			// A recurring estimate has no contractual start schedule. Only reconcile the last cycle.
			date := finance.DueInMonth(prior, v.DueDayForMonth(prior))
			if principalOnlyPeriod(v, period) {
				paid[period] = principal
			}
			if left := v.MonthlyDue(prior, principal) - paid[period]; date >= v.CreatedAt && left > 0 {
				yield(date[8:]+"/"+date[5:7]+"/"+date[:4], left)
			}
			return
		}
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		for i := v.FixedMonth(now); i > 0; i-- {
			t := first.AddDate(0, -i, 0)
			if left := v.MonthlyDue(t, 0) - paid[t.Format("2006-01")]; left > 0 && !yield(t.Format("01/2006"), left) {
				return
			}
		}
	}
}

const installmentReminder = "Bạn muốn Cú nhắc trả vào ngày nào, lúc mấy giờ?"
const installmentPrompt = "Bạn đã trả khoản này chưa?"
const dueCheckIn = ". Bạn đã thanh toán khoản này chưa?"

var estimatedPayment = regexp.MustCompile(`(?i) \(ngày và mức trả tạm tính\)$`)

func dueReply(d finance.Data, now time.Time, prompt, answer string, amount float64, follow string) string {
	var match mcpDeadline
	today, tomorrow := now.Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)
	schedule := paymentSchedule(d, now, false)
	earliest := now.AddDate(0, 0, -7)
	datePrompt := strings.Replace(prompt, " dự kiến trả ngày ", " đến hạn ngày ", 1)
	if strings.Contains(datePrompt, " đến hạn ngày ") && !strings.Contains(datePrompt, " đến hạn ngày mai ") {
		paid := paymentsThrough(d, today)
		schedule = scheduleAsOf(paid, now, true, today)
		if earliest.Month() != now.Month() {
			schedule = append(schedule, scheduleAsOf(paid, earliest, true, today)...)
		}
	}
	for _, row := range schedule {
		when := "hôm nay"
		if row.Date == tomorrow {
			when = "ngày mai"
		} else if row.Date == now.AddDate(0, 0, 2).Format(time.DateOnly) {
			when = "sau 2 ngày"
		} else if row.Date == now.AddDate(0, 0, 3).Format(time.DateOnly) {
			when = "sau 3 ngày"
		} else if row.Date < today && row.Date >= earliest.Format(time.DateOnly) && len(row.Date) == 10 {
			when = "ngày " + row.Date[8:] + "/" + row.Date[5:7] + "/" + row.Date[:4]
		} else if row.Date != today {
			continue
		}
		name := row.Name
		matches := func(label string) bool {
			suffix := when + " · " + vnd(row.Amount) + dueCheckIn
			return prompt == "Theo lịch, "+label+" đến hạn "+suffix || estimatedPayment.MatchString(label) && prompt == "Theo lịch, "+label+" dự kiến trả "+suffix
		}
		if row.Kind == "recurring_estimate" && matches("Lãi "+name) {
			name = "Lãi " + name
		}
		switch row.Kind {
		case "card_minimum":
			name = "Nạp tối thiểu: " + name
		case "scheduled_payable", "recurring_estimate", "contractual_installment", "card_rollover_fee", "phuong_contribution":
		default:
			continue
		}
		if (row.Date != today || prompt != row.Name+" · "+vnd(row.Amount)+dueCheckIn) && !matches(name) {
			continue
		}
		if match.Kind != "" {
			return "Có nhiều khoản trùng tên, ngày và số tiền. Bạn chọn đúng khoản trong Lịch nhé. Cú chưa ghi tiền."
		}
		match = row
		match.Name = name
	}
	if match.Kind == "" {
		return "Cú chưa đối chiếu được khoản này. Bạn kiểm tra lại lịch thanh toán nhé. Cú chưa ghi tiền."
	}
	label := match.Name + " ngày " + match.Date[8:] + "/" + match.Date[5:7] + "/" + match.Date[:4]
	if amount > 0 {
		return "Khoản " + label + ": " + vnd(amount) + " là số đã thanh toán hay dự kiến? Cú chưa ghi tiền."
	}
	if reply := pendingPaymentReply(label, match.Amount, answer, estimatedPayment.MatchString(match.Name)); reply != "" {
		return reply
	}
	if follow != "" {
		return label + " · " + follow + " Cú chưa ghi tiền."
	}
	if answer == "partial" {
		return "Bạn đã trả một phần cho " + label + ". Phần đã chuyển là bao nhiêu, vào ngày nào? Cú chưa ghi tiền."
	}
	return "Khoản " + label + ": bạn đã thanh toán bao nhiêu, vào ngày nào? Cú chưa ghi tiền."
}

func pendingPaymentReply(label string, left float64, answer string, estimated bool) string {
	if answer == "unsure" {
		return "Bạn kiểm tra lịch sử chuyển khoản hoặc sao kê " + label + " nhé. Cú chưa ghi thêm tiền."
	}
	if answer == "unpaid" {
		if estimated {
			return label + " chỉ là dự kiến. Cú vẫn để riêng " + vnd(left) + " trong kế hoạch, chưa ghi thanh toán. Bạn kiểm tra ngày và số tiền trên sao kê nhé."
		}
		return label + " còn " + vnd(left) + " theo lịch. Cú chưa ghi thanh toán. " + installmentReminder
	}
	return ""
}

func installmentQuestion(name, period string, left float64) string {
	return "Kỳ " + period + " của " + name + " còn " + vnd(left) + " chưa ghi nhận theo lịch. " + installmentPrompt
}

// Retain trial numbers across installment questions, never across a topic change.
func dailyArrearsThread(messages []aiMessage) (prompts []string, trial []aiMessage) {
	for i := len(messages) - 2; i > 0 && messages[i].Role == "assistant"; i -= 2 {
		prompt, answer := messages[i].Content, messages[i+1].Content
		switch {
		case strings.HasSuffix(prompt, installmentPrompt):
			if i+2 < len(messages) && !slices.Contains([]string{"chưa", "chưa trả"}, normalizedQuestion(answer)) {
				return nil, nil
			}
			prompts = append(prompts, strings.TrimPrefix(prompt, trialNotice))
		case strings.HasSuffix(prompt, paceCashPrompt), strings.HasSuffix(prompt, dailyIncomePrompt), strings.HasSuffix(prompt, dailyLivingPrompt):
			if _, ok := chatVND(normalizedQuestion(answer), true); !ok || strings.ContainsAny(answer, "?？") {
				return nil, nil
			}
			trial = append(trial, messages[i+1], messages[i])
		default:
			return nil, nil
		}
		if dailyQuestion.MatchString(normalizedQuestion(messages[i-1].Content)) {
			slices.Reverse(prompts)
			trial = append(trial, messages[i-1])
			slices.Reverse(trial)
			return prompts, trial
		}
	}
	return nil, nil
}

const trialNotice = "Chỉ tính thử, chưa đổi thiết lập.\n\n"

// Trial only. Recheck every answer against today's ledger, then project only
// the current and future schedule, reserving the confirmed arrears once.
func reconcileArrears(d finance.Data, now time.Time, prompts []string) (finance.Data, []cardRow, string) {
	today := now.Format(time.DateOnly)
	// Future debts affect projected dues, but cannot identify a past installment.
	snapshot := paymentsThrough(d, today)
	snapshot.Debts = slices.Clone(snapshot.Debts)
	active := map[string]int{}
	for _, v := range snapshot.Debts {
		if v.CreatedAt <= today && v.Balance > 0 {
			active[spendKey(v.Name)]++
		}
	}
	var rows []cardRow
	const changed = "Lịch trả đã thay đổi. Bạn hỏi lại ngân sách để Cú tính theo sổ mới nhé."
	for i, v := range snapshot.Debts {
		if v.CreatedAt > today || v.Balance <= 0 || expiredPlan(v, now) {
			continue
		}
		confirmed := false
		for period, left := range priorShortfalls(v, snapshot.Payments, now) {
			prompt := installmentQuestion(v.Name, period, left)
			if len(prompts) == 0 {
				return d, nil, prompt
			}
			if prompts[0] != prompt {
				return d, nil, changed
			}
			if active[spendKey(v.Name)] != 1 {
				return d, nil, "Có nhiều khoản cùng tên " + v.Name + ". Bạn mở mục Nợ và chọn đúng khoản theo ngày bắt đầu nhé."
			}
			prompts = prompts[1:]
			snapshot.Preferences.Reserve += left
			if projectsPrincipal(v) {
				// The arrears reserve already covers this part of the outstanding principal.
				snapshot.Debts[i].Balance -= left
			}
			rows = append(rows, cardRow{"Dành trả " + v.Name, left, "Kỳ " + period + " · đã trừ khi tính mức chi"})
			confirmed = true
		}
		if !confirmed {
			continue
		}
		switch {
		case v.FixedPlan != nil:
			plan := *v.FixedPlan
			plan.Months -= v.FixedMonth(now)
			plan.FirstDueDate = finance.DueInMonth(now, v.DueDayForMonth(now))
			snapshot.Debts[i].FixedPlan = &plan
		case len(v.Installments) > 0:
			for len(v.Installments) > 0 && v.Installments[0].Date < now.Format("2006-01")+"-01" {
				v.Installments = v.Installments[1:]
			}
			snapshot.Debts[i].Installments = v.Installments
		default:
			snapshot.Debts[i].RepaymentType = ""
		}
	}
	if len(prompts) > 0 || len(rows) == 0 {
		return d, nil, changed
	}
	return snapshot, rows, ""
}

func dailyWithArrears(d finance.Data, now time.Time, prompts []string, trial []aiMessage) aiProposal {
	snapshot, rows, question := reconcileArrears(d, now, prompts)
	if question != "" {
		return aiProposal{Message: question}
	}
	income, living, cash := dailyAnswers(trial)
	snapshot = withTrialCash(snapshot, now, cash)
	if income != nil {
		snapshot.Preferences.SetMonthlyIncome(*income)
	}
	if living != nil {
		snapshot.Preferences.Essentials = *living
	}
	reply := dailyEstimate(snapshot, now, income != nil && *income == 0, living != nil && *living == 0)
	if reply.report == nil {
		return reply
	}
	reminder := installmentReminder
	if len(rows) > 1 {
		reminder = "Bạn muốn Cú nhắc khoản nào, vào ngày nào và lúc mấy giờ?"
	}
	c := reply.report
	if strings.HasSuffix(c.Detail, dailyBillPrompt) {
		c.Detail = outsideBillsNotice + strings.TrimSuffix(c.Detail, " "+dailyBillPrompt)
	}
	c.Rows = append(rows, c.Rows...)
	if !strings.HasSuffix(c.Detail, dailyLivingPrompt) {
		c.Detail += " Chỉ tính thử, chưa ghi thanh toán. " + reminder
	}
	return reportReply(*c)
}

var installmentAnswerText = regexp.MustCompile(`^(?:(?:tôi|mình|em|anh|chị) )?(?:(?:vẫn )?chưa(?: trả| thanh toán)?|không|ko|rồi|có|(?:đã |vừa |mới )?(?:trả|thanh toán)(?: được)?(?: hết| đủ| một phần| 1 phần)?(?: rồi)?|một phần|1 phần|không nhớ|ko nhớ|không rõ)$`)

// An acknowledgement is not a transaction. Match the exact question against
// today's ledger before referring to any period, amount or debt.
func installmentFollowUp(d finance.Data, now time.Time, previous, answer, follow string) string {
	snapshot := currentDebts(d, now.Format(time.DateOnly))
	for _, v := range snapshot.Debts {
		if v.Balance <= 0 || expiredPlan(v, now) {
			continue
		}
		var period string
		var left float64
		for key, amount := range priorShortfalls(v, snapshot.Payments, now) {
			if strings.HasSuffix(previous, installmentQuestion(v.Name, key, amount)) {
				period, left = key, amount
				break
			}
		}
		if left <= 0 {
			continue
		}
		if len(namedDebts(snapshot, spendKey(v.Name), true)) > 1 {
			return "Có nhiều khoản cùng tên " + v.Name + ". Bạn mở mục Nợ và chọn đúng khoản theo ngày bắt đầu nhé."
		}
		label := v.Name + " kỳ " + period
		if reply := pendingPaymentReply(label, left, answer, estimatedPayment.MatchString(v.Name)); reply != "" {
			return reply
		}
		if follow != "" {
			return label + " · " + follow + " Cú chưa ghi tiền."
		}
		parts := "lãi và phí"
		if v.InterestFree {
			parts = "phí"
		}
		return "Với " + label + ", bạn chuyển ngày nào, thực trả bao nhiêu và trong đó có bao nhiêu " + parts + "? Nếu không có, bạn nói rõ nhé."
	}
	return "Lịch trả đã thay đổi. Bạn kiểm tra lại kỳ cần đối soát trong mục Nợ nhé."
}

func calculateRoom(d finance.Data, now time.Time) cashRoom {
	return cashRoom{}.calculate(d, now)
}

// Spending decisions protect imminent bills; calendar forecasts still stop at month end.
func spendingRoom(d finance.Data, now time.Time) cashRoom {
	return spendingRoomWithNext(d, d, now)
}

func spendingRoomWithNext(d, next finance.Data, now time.Time) cashRoom {
	now = now.In(spendZone)
	through := now.AddDate(0, 0, 7).Format(time.DateOnly)
	rows, due, q := earlyNextMonth(next, now, through)
	r := cashRoom{EarlyDue: due, EarlyQuestion: q, spendThrough: through, reservedStatements: make(map[string]float64)}
	for _, row := range rows {
		if outflowLabels[row.Kind] != "" && estimatedPayment.MatchString(row.Name) {
			r.EarlyEstimated += row.Amount
			r.firstEstimate.keepEarliest(row)
		}
	}
	return r.calculate(d, now)
}

func (r *cashRoom) allocateGoals(d finance.Data, today string, contributions []float64) {
	start, _ := time.Parse(time.DateOnly, today)
	elapsed := make([]int, len(contributions))
	for i := range contributions {
		until := time.Date(start.Year(), start.Month()+time.Month(i)+1, 1, 0, 0, 0, 0, time.UTC)
		elapsed[i] = int(until.Sub(start) / (24 * time.Hour))
	}
	for _, g := range d.SavingsGoals {
		r.Saved += g.Saved
		left := g.Target - g.Saved
		if left <= 0 {
			continue
		}
		if g.DueDate == "" {
			r.undated++
			continue
		}
		end, err := time.Parse(time.DateOnly, g.DueDate)
		if err != nil || end.Before(start) {
			r.overdueGoals++
			continue
		}
		days := 1 + int((end.Unix()-start.Unix())/86400)
		// Round cumulative contributions, not each month independently.
		var prior float64
		for i, n := range elapsed {
			target := left
			if n < days {
				target = math.Ceil(left * float64(n) / float64(days))
			}
			contributions[i] += target - prior
			if n >= days {
				break
			}
			prior = target
		}
	}
}

func (r cashRoom) calculate(d finance.Data, now time.Time) cashRoom {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	first := today[:7] + "-01"
	r.Cash, r.Reserve, r.question = finance.CurrentCash(d, today), d.Preferences.Reserve, missingPaymentQuestion(d, now)
	r.allocateGoals(d, today, r.goalContributions[:])
	r.GoalPlan = r.goalContributions[0]
	r.applySchedule(d, today, paymentSchedule(d, now, true))
	// A refund for a prior month changes cash, not this month's living needs.
	refunds := refundsThrough(d.Transactions, today)
	r.paidBillIDs = map[string]bool{}
	for _, p := range d.CashPlans {
		if p.Direction == "out" && p.Status == "completed" && p.LinkedTransactionID != "" {
			r.paidBillIDs[p.LinkedTransactionID] = true
		}
	}
	var assumed float64
	for _, t := range d.Transactions {
		if t.Spending() <= 0 || t.Date < first || t.Date > today {
			continue
		}
		if r.paidBillIDs[t.ID] {
			r.PaidBills += t.Amount - refunds[t.ID]
		} else if t.Need == "essential" {
			r.EssentialUsed += t.Amount - refunds[t.ID]
		} else if assumedEssential(t) {
			assumed += t.Amount - refunds[t.ID]
		} else {
			r.flexibleUsed += t.Amount - refunds[t.ID]
		}
	}
	for _, transfer := range d.Transfers {
		if transfer.Date >= first && transfer.Date <= today {
			r.flexibleUsed += float64(transfer.Fee)
		}
	}
	r.EssentialAssumed = min(assumed, max(0, d.Preferences.Essentials-r.EssentialUsed))
	r.EssentialUsed += assumed
	r.Essentials = max(0, d.Preferences.Essentials-r.EssentialUsed)
	if r.Cash != nil {
		left := *r.Cash - r.Due - r.Reserve - r.Essentials - r.Saved - r.EarlyDue
		forecast := *r.Cash - r.Due + r.Incoming
		r.Left = &left
		if !r.Incomplete {
			r.Forecast = &forecast
			// The scheduled minimum is already in Due. New card purchases need not
			// belong to this statement, so never substitute the live card balance.
			for _, card := range paymentsThrough(d, today).Debts {
				if card.Kind != "card" || card.CreatedAt > today {
					continue
				}
				statement, ok := finance.CardStatementFor(card, today[:7])
				var remaining float64
				if ok {
					paid := finance.CardStatementPaid(card, statement, d.Payments, today)
					remaining = max(0, statement.StatementBalance-paid)
					if remaining > 0 && (statement.Method != "minimum" || remaining > card.Balance) {
						r.StatementCheck = true
						break
					}
					r.StatementExtra += max(0, statement.StatementBalance-max(paid, statement.MinimumDue))
					if r.reservedStatements != nil && remaining > 0 {
						r.reservedStatements[card.ID] = remaining
					}
				}
				if r.spendThrough == "" || r.spendThrough[:7] == today[:7] || r.EarlyQuestion != "" {
					continue
				}
				next, ok := finance.CardStatementFor(card, r.spendThrough[:7])
				if !ok || next.DueDate > r.spendThrough {
					continue
				}
				paid := finance.CardStatementPaid(card, next, d.Payments, today)
				if next.StatementBalance <= paid {
					continue
				}
				// A later statement may carry forward the earlier balance.
				if remaining > 0 || next.Method != "minimum" || next.StatementBalance-paid > card.Balance {
					r.EarlyQuestion = "Bạn kiểm tra giúp số dư sao kê đầu tháng còn phải trả, đã trừ phần chuyển từ kỳ này chưa?"
					continue
				}
				r.EarlyStatementExtra += max(0, next.StatementBalance-max(paid, next.MinimumDue))
				r.reservedStatements[card.ID] = next.StatementBalance - paid
			}
			r.StatementExtra += r.EarlyStatementExtra
			if r.StatementCheck {
				r.StatementExtra, r.EarlyStatementExtra = 0, 0
			}
			if r.EarlyQuestion != "" {
				r.Left = nil
				return r
			}
			available := max(0, left)
			r.Spendable = &available
			if r.StatementExtra > 0 {
				full := max(0, left-r.StatementExtra)
				r.StatementRoom = &full
			}
			if !r.StatementCheck {
				// Left is signed. Clamping before this subtraction hides existing shortfalls.
				gap := max(0, r.StatementExtra+r.GoalPlan-left)
				r.FullPlanGap = &gap
			}
		}
	}
	return r
}

func earlyPaymentRow(due, estimate float64) cardRow {
	if estimate > 0 {
		return cardRow{"Dự kiến đầu tháng", due, "Đã giữ riêng trong 7 ngày tới, gồm " + vnd(estimate) + " tạm tính"}
	}
	return cardRow{"Phải trả đầu tháng", due, "Trong 7 ngày tới, đã giữ riêng"}
}

func (r cashRoom) card(date string, forecast bool) financeCard {
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: date, Status: "Theo sổ", Title: "Có thể chi đến cuối tháng"}
	if r.Cash == nil {
		c.Title = "Chưa có số dư"
		c.Detail = askCash
		return c
	}
	c.Amount = r.Spendable
	c.Rows = []cardRow{{"Số dư hiện tại", *r.Cash, ""}}
	if r.Estimated > 0 {
		c.Rows = append(c.Rows, cardRow{"Dự kiến cần trả", r.Due, ""}, cardRow{"Trong đó tạm tính", r.Estimated, "Chưa xác minh ngày và số tiền"})
	} else if !r.Incomplete {
		c.Rows = append(c.Rows, cardRow{"Còn phải trả", r.Due, ""})
	} else if r.Due > 0 {
		c.Rows = append(c.Rows, cardRow{"Phải trả theo lịch đã biết", r.Due, ""})
	}
	if r.Overdue > 0 {
		c.Rows = append(c.Rows, cardRow{"Trong đó đã quá hạn", r.Overdue, ""})
	}
	if forecast {
		c.Title, c.Amount = "Dự kiến cuối tháng", r.Forecast
		c.Detail = "Chỉ tính các khoản đã lên lịch. Chưa trừ chi tiêu ngoài lịch."
	} else {
		if !r.Incomplete && r.EarlyQuestion != "" {
			c.Status, c.Title, c.Detail = "Thiếu thông tin", "Cần kiểm tra lịch đầu tháng", r.EarlyQuestion
			return c
		}
		if r.EarlyDue > 0 {
			c.Rows = append(c.Rows, earlyPaymentRow(r.EarlyDue, r.EarlyEstimated))
		}
		if r.Essentials > 0 {
			c.Rows = append(c.Rows, cardRow{"Thiết yếu còn lại", r.Essentials, "Ngoài các khoản đã lên lịch"})
		}
		if r.Saved > 0 {
			c.Rows = append(c.Rows, cardRow{"Đã dành cho mục tiêu", r.Saved, ""})
		}
		if r.Reserve > 0 {
			c.Rows = append(c.Rows, cardRow{"Dự phòng", r.Reserve, ""})
		}
		if *r.Left < 0 {
			c.Rows = append(c.Rows, cardRow{"Còn thiếu", -*r.Left, ""})
		}
		c.Detail = "Ước tính theo các khoản đã ghi. Không tính tiền chưa về."
		if r.EssentialAssumed > 0 {
			c.Detail += " Đã tính " + vnd(r.EssentialAssumed) + " chưa gắn nhãn thuộc nhóm thiết yếu vào mức sinh hoạt."
		}
		if r.StatementCheck {
			c.Detail += " Bạn kiểm tra giúp số còn phải trả trên sao kê trước khi tính phương án trả hết nhé."
		} else if r.StatementRoom != nil {
			c.Title = "Có thể chi nếu chỉ trả tối thiểu thẻ"
			c.Detail += " Chỉ trả tối thiểu có thể phát sinh lãi."
			c.Rows = append(c.Rows, cardRow{"Trả thêm để hết sao kê", r.StatementExtra, "Ngoài mức tối thiểu đã tính"}, cardRow{"Còn chi nếu trả hết sao kê", *r.StatementRoom, "Trước khi góp thêm cho mục tiêu"})
			if gap := r.StatementExtra - *r.Left; gap > 0 {
				c.Detail += " Để trả hết sao kê và giữ các khoản đã dự trù, còn thiếu " + vnd(gap) + "."
			}
		}
		if r.GoalPlan > 0 && r.Spendable != nil {
			if r.StatementRoom == nil {
				c.Title = "Có thể chi trước khi góp thêm"
			} else {
				c.Rows = append(c.Rows, cardRow{"Sau cả sao kê và mục tiêu", max(0, *r.StatementRoom-r.GoalPlan), ""})
			}
			c.Rows = append(c.Rows, cardRow{"Cần góp thêm tháng này", r.GoalPlan, "Theo tiến độ mục tiêu có hạn"},
				cardRow{"Còn chi nếu giữ tiến độ", max(0, *r.Spendable-r.GoalPlan), "Chưa ghi khoản góp"})
			if r.StatementRoom != nil && *r.FullPlanGap > 0 {
				c.Detail += " Nếu trả hết sao kê và góp đủ cho mục tiêu, tổng cộng còn thiếu " + vnd(*r.FullPlanGap) + ". " + cutPrompt
			} else if short := r.GoalPlan - *r.Spendable; short > 0 {
				c.Detail += " Riêng phần góp còn thiếu " + vnd(short) + ". Bạn muốn điều chỉnh hạn mục tiêu hay giảm khoản chi nào?"
			}
		}
	}
	if r.Incoming > 0 {
		c.Rows = append(c.Rows, cardRow{"Dự thu", r.Incoming, "Chưa nhận"})
	}
	r.addGapRows(&c)
	if !forecast && !r.Incomplete {
		c.Rows = append(c.Rows, cardRow{"Cuối tháng theo lịch", *r.Forecast, "Chưa trừ chi ngoài lịch"})
	}
	if r.Gap != nil || r.ProtectedGap != nil && r.Due > 0 {
		c.Detail += " " + priorityPrompt
	}
	if r.Incomplete {
		c.Status = "Thiếu thông tin"
		c.Title, c.Amount = "Cần kiểm tra lịch trả", nil
		c.Detail = "Chưa đủ lịch trả để chốt số tiền có thể chi."
		if forecast {
			c.Detail = "Chưa đủ lịch trả để dự tính số dư cuối tháng."
		}
	}
	return c
}

func (r cashRoom) addGapRows(c *financeCard) {
	if gap := r.Gap; gap != nil {
		c.Status = "Có nguy cơ thiếu tiền"
		label := "Thiếu theo lịch " + gap.PeakDate[8:] + "/" + gap.PeakDate[5:7]
		if gap.FirstDate != gap.PeakDate {
			label = "Thiếu nhiều nhất " + gap.PeakDate[8:] + "/" + gap.PeakDate[5:7]
			c.Detail += " Có thể thiếu " + vnd(gap.First) + " từ " + gap.FirstDate[8:] + "/" + gap.FirstDate[5:7] + "."
		}
		c.Rows = append(c.Rows, cardRow{label, gap.Peak, "Tính chi trước thu cùng ngày. Không cộng thêm vào khoản thiếu khác."})
		c.Detail += " Kiểm tra ngày tiền về hoặc trao đổi dời hạn trước khi đến kỳ."
	}
	if gap := r.ProtectedGap; gap != nil {
		if r.Gap == nil {
			c.Status = "Có thể phải dùng tiền đã để riêng"
		}
		c.Rows = append(c.Rows, cardRow{"Cần bù để giữ dự phòng và tiết kiệm", gap.Peak, "Theo lịch, đã gồm phần thiếu trả hóa đơn nếu có. Không cộng các mức thiếu."})
		c.Detail += " Có thể phải dùng tiền đã để riêng từ " + gap.FirstDate[8:] + "/" + gap.FirstDate[5:7] + "."
		if gap.PeakDate != gap.FirstDate {
			c.Detail += " Ngày đầu cần bù " + vnd(gap.First) + ". Hụt nhiều nhất ngày " + gap.PeakDate[8:] + "/" + gap.PeakDate[5:7] + "."
		}
	}
}

func (first *mcpDeadline) keepEarliest(row mcpDeadline) {
	if row.Amount > 0 && (first.Date == "" || row.Date < first.Date) {
		*first = row
	}
}

func (r *cashRoom) includePending(row mcpDeadline, today string) {
	if estimatedPayment.MatchString(row.Name) {
		r.Estimated += row.Amount
		r.firstEstimate.keepEarliest(row)
	} else if row.Date < today {
		r.Overdue += row.Amount
		r.firstOverdue.keepEarliest(row)
	}
}

const billLinkQuestion = "Lịch thu chi đã hoàn tất có giao dịch bị thiếu, trùng hoặc sai chiều. Bạn kiểm tra lại giao dịch đã thu hoặc trả giúp Cú nhé."

func billLinksMatch(d finance.Data) bool {
	// Older plans can lack a link. Actual settlements may differ from estimates.
	expected := map[string]string{}
	for _, p := range d.CashPlans {
		id := p.LinkedTransactionID
		if id == "" || p.Status != "completed" {
			continue
		}
		if expected[id] != "" {
			return false
		}
		expected[id] = "expense"
		if p.Direction == "in" {
			expected[id] = "income"
		}
	}
	if len(expected) == 0 {
		return true
	}
	for _, tx := range d.Transactions {
		if want, linked := expected[tx.ID]; linked {
			if tx.Type != want || tx.RefundOf != "" {
				return false
			}
			delete(expected, tx.ID)
		}
	}
	return len(expected) == 0
}

func (r *cashRoom) applySchedule(d finance.Data, today string, rows []mcpDeadline) {
	first := today[:7] + "-01"
	for _, p := range d.CashPlans {
		if p.Status == "planned" && p.Direction == "out" && p.DueDate < first {
			r.Carry += p.Amount
			r.unpaidBills += p.Amount
			r.Due += p.Amount
			r.includePending(mcpDeadline{Name: p.Title, Date: p.DueDate, Amount: p.Amount}, today)
		}
	}
	if r.question == "" && !billLinksMatch(d) {
		r.question = billLinkQuestion
	}
	if r.question == "" {
		r.question = checkPaymentMarkers(rows)
	}
	// The schedule is date-sorted. Same-day receipts may arrive after debits.
	r.Incomplete = r.question != ""
	checkGap := func(day string, credited float64) {
		if r.Cash == nil || r.Incomplete {
			return
		}
		short := r.Due - (*r.Cash + credited)
		r.Gap = r.Gap.include(day, short)
		if protected := r.Reserve + r.Saved; protected > 0 {
			r.ProtectedGap = r.ProtectedGap.include(day, short+protected)
		}
	}
	checkGap(today, 0)
	day, credited := today, 0.0
	for _, row := range rows {
		if row.Date > day {
			day, credited = row.Date, r.Incoming
		}
		switch {
		case outflowLabels[row.Kind] != "":
			r.Due += row.Amount
			if row.Kind == "scheduled_payable" {
				r.unpaidBills += row.Amount
			}
			checkGap(day, credited)
			r.includePending(row, today)
		case row.Date >= today && (row.Kind == "scheduled_receivable" || row.Kind == "loan_receivable" || row.Kind == "phuong_payout_expected"):
			r.Incoming += row.Amount
		}
	}
}

const weekIntro = "Trong 7 ngày tới, "

// Only add deadlines outside the current monthly projection.
func earlyNextMonth(d finance.Data, now time.Time, through string) ([]mcpDeadline, float64, string) {
	if through[:7] == now.Format("2006-01") {
		return nil, 0, ""
	}
	end, _ := time.Parse(time.DateOnly, through)
	rows := nextMonthPayments(d, now)["deadlines"].([]mcpDeadline)
	rows = slices.DeleteFunc(rows, func(row mcpDeadline) bool { return row.Date > through })
	var due float64
	for _, row := range rows {
		if outflowLabels[row.Kind] != "" {
			due += row.Amount
		}
	}
	for _, debt := range paymentsThrough(d, now.Format(time.DateOnly)).Debts {
		if debt.Kind == "card" && debt.Balance > 0 && debt.DueDay <= end.Day() {
			if _, ok := finance.CardStatementFor(debt, through[:7]); !ok {
				return rows, due, "Cần kiểm tra sao kê đầu tháng. Khoản tối thiểu và ngày đến hạn của thẻ là bao nhiêu?"
			}
		}
	}
	return rows, due, checkPaymentMarkers(rows)
}

func weekSchedule(d finance.Data, now time.Time) (cashRoom, []mcpDeadline) {
	now = now.In(spendZone)
	today, end := now.Format(time.DateOnly), now.AddDate(0, 0, 7).Format(time.DateOnly)
	r := cashRoom{Cash: finance.CurrentCash(d, today), Reserve: d.Preferences.Reserve, question: missingPaymentQuestion(d, now)}
	for _, g := range d.SavingsGoals {
		r.Saved += g.Saved
	}
	rows := paymentSchedule(d, now, true)
	next, _, question := earlyNextMonth(d, now, end)
	rows = append(rows, next...)
	if r.question == "" {
		r.question = question
	}
	rows = slices.DeleteFunc(rows, func(row mcpDeadline) bool { return row.Date > end })
	r.applySchedule(d, today, rows)
	return r, rows
}

var lateSalary = regexp.MustCompile(`^(?:nếu |giả sử )?(?:tiền )?lương (?:về |bị )?(?:muộn|trễ|chậm) ([1-9]|[12][0-9]|30) ngày(?: thì sao| thì có đủ (?:tiền )?trả hóa đơn không)?$`)

var salaryTitle = regexp.MustCompile(`^(?:tiền |nhận |thu )?lương(?:$|[ :·-])`)

const salaryMissing = "Cú chưa thấy lịch nhận lương trong 7 ngày tới. Bạn dự kiến nhận bao nhiêu và ngày nào?"
const salaryAskDate = "Bạn dự kiến nhận lương ngày nào trong 7 ngày tới?"
const salaryAskAmount = "Kỳ đó bạn dự kiến nhận bao nhiêu tiền lương?"
const salaryChoice = "Có nhiều kỳ lương trong 7 ngày tới. Bạn muốn tính thử kỳ nào, ngày nào?"
const salaryCash = "Bạn đang có bao nhiêu tiền để Cú tính thử nếu lương trễ?"

type salaryAssumptions struct {
	date   string
	amount float64
	cash   *float64
}

var salaryAnswer = regexp.MustCompile(`^(?:(?:mình |tôi )?(?:nhận |lương )?(.+?),? (?:vào )?)??(?:ngày )?(hôm nay|mai|ngày mai|[0-9]{1,2}/[0-9]{1,2}(?:/[0-9]{4})?|[0-9]{4}-[0-9]{2}-[0-9]{2})$`)

// Accept only consecutive replies to this simulation; never infer a ledger edit.
func salaryContext(messages []aiMessage, now time.Time) (int, salaryAssumptions) {
	var trial salaryAssumptions
	for i := len(messages) - 1; i >= 0; i -= 2 {
		text := normalizedQuestion(messages[i].Content)
		if m := lateSalary.FindStringSubmatch(text); m != nil {
			days, _ := strconv.Atoi(m[1])
			return days, trial
		}
		if i < 2 || strings.ContainsAny(messages[i].Content, "?？") {
			break
		}
		prompt := messages[i-1].Content
		delay := 0
		if prefix, rest, ok := strings.Cut(prompt, ": "); ok {
			if m := lateSalary.FindStringSubmatch(normalizedQuestion(prefix)); m != nil {
				delay, _ = strconv.Atoi(m[1])
				prompt = rest
			}
		}
		switch prompt {
		case salaryCash:
			amount, ok := chatVND(implicitCash.ReplaceAllString(text, ""), true)
			if !ok {
				return 0, salaryAssumptions{}
			}
			if trial.cash == nil {
				trial.cash = &amount
			}
		case salaryMissing, salaryChoice, salaryAskDate, salaryAskAmount:
			m := salaryAnswer.FindStringSubmatch(text)
			if m == nil || m[1] != "" {
				part := text
				if m != nil {
					part = m[1]
				}
				amount, ok := chatVND(part, true)
				if !ok || amount <= 0 {
					return 0, salaryAssumptions{}
				}
				if trial.amount == 0 {
					trial.amount = amount
				}
			}
			if m == nil || trial.date != "" {
				break
			}
			for n := 0; n <= 7; n++ {
				day := now.In(spendZone).AddDate(0, 0, n)
				if n == 0 && m[2] == "hôm nay" || n == 1 && (m[2] == "mai" || m[2] == "ngày mai") || slices.Contains([]string{day.Format(time.DateOnly), day.Format("02/01"), day.Format("2/1"), day.Format("02/01/2006"), day.Format("2/1/2006")}, m[2]) {
					trial.date = day.Format(time.DateOnly)
					break
				}
			}
			if trial.date == "" {
				return 0, salaryAssumptions{}
			}
		default:
			return 0, salaryAssumptions{}
		}
		if delay > 0 {
			return delay, trial
		}
	}
	return 0, salaryAssumptions{}
}

func salaryTrial(d finance.Data, now time.Time, days int, trial salaryAssumptions) aiProposal {
	now = now.In(spendZone)
	today, end := now.Format(time.DateOnly), now.AddDate(0, 0, 7).Format(time.DateOnly)
	var selected *finance.CashPlan
	hasSalary := false
	d = withTrialCash(d, now, trial.cash)
	d.CashPlans = slices.Clone(d.CashPlans)
	for i, p := range d.CashPlans {
		if p.Direction != "in" || p.Status != "planned" || p.DueDate < today || p.DueDate > end || !salaryTitle.MatchString(spendKey(p.Title)) {
			continue
		}
		hasSalary = true
		if trial.date != "" && p.DueDate != trial.date || trial.amount > 0 && p.Amount != trial.amount {
			continue
		}
		if selected != nil {
			return aiProposal{Message: salaryChoice}
		}
		selected = &d.CashPlans[i]
	}
	if selected == nil {
		if hasSalary {
			return aiProposal{Message: salaryChoice}
		}
		switch {
		case trial.date == "" && trial.amount == 0:
			return aiProposal{Message: salaryMissing}
		case trial.date == "":
			return aiProposal{Message: salaryAskDate}
		case trial.amount == 0:
			return aiProposal{Message: salaryAskAmount}
		}
		d.CashPlans = append(d.CashPlans, finance.CashPlan{Direction: "in", Status: "planned", DueDate: trial.date, Amount: trial.amount})
		selected = &d.CashPlans[len(d.CashPlans)-1]
	}
	p := selected
	date, _ := time.Parse(time.DateOnly, p.DueDate)
	p.DueDate = date.AddDate(0, 0, days).Format(time.DateOnly)
	room, rows := weekSchedule(d, now)
	if room.Cash == nil {
		return aiProposal{Message: salaryCash}
	}
	reply := priorityCard(d, today, room, rows, "trong 7 ngày tới", nil, 0)
	if reply.report == nil {
		return reply
	}
	card := *reply.report
	card.Status = "Lương trễ " + strconv.Itoa(days) + " ngày · Chỉ tính thử"
	if room.Gap == nil && room.ProtectedGap == nil {
		card.Detail += "Theo lịch vẫn đủ trả và giữ tiền để riêng. "
	}
	card.Detail = strings.TrimSpace(card.Detail) + " Giả sử nhận lương ngày " + p.DueDate[8:] + "/" + p.DueDate[5:7] + ". Chưa tính chi ngoài lịch, chưa đổi ngày nhận lương."
	return reportReply(card)
}

func salaryTool(d finance.Data, now time.Time, args map[string]any) (aiProposal, bool) {
	days, ok := args["salaryDelayDays"].(float64)
	if !ok || days < 1 || days > 30 || math.Trunc(days) != days {
		return aiProposal{}, false
	}
	now = now.In(spendZone)
	var trial salaryAssumptions
	for key, value := range args {
		switch key {
		case "salaryDelayDays":
		case "salaryDate":
			date, _ := value.(string)
			if _, err := time.Parse(time.DateOnly, date); err != nil || date < now.Format(time.DateOnly) || date > now.AddDate(0, 0, 7).Format(time.DateOnly) {
				return aiProposal{}, false
			}
			trial.date = date
		case "salaryAmount", "trialCash":
			n, ok := value.(float64)
			if !ok || n < 0 || n > 9e15 || math.Trunc(n) != n || key == "salaryAmount" && n == 0 {
				return aiProposal{}, false
			}
			if key == "salaryAmount" {
				trial.amount = n
			} else {
				d.CashOpening = nil
				trial.cash = &n
			}
		default:
			return aiProposal{}, false
		}
	}
	return salaryTrial(d, now, int(days), trial), true
}

func weekNotice(d finance.Data, now time.Time) string {
	r, _ := weekSchedule(d, now)
	if r.Due <= 0 || r.Gap == nil && r.ProtectedGap == nil {
		return ""
	}
	g, what := r.Gap, "có thể thiếu tiền thanh toán"
	if g == nil {
		g, what = r.ProtectedGap, "có thể phải dùng tiền đã để riêng"
	}
	date := func(day string) string { return day[8:] + "/" + day[5:7] }
	start := weekIntro + what + " từ " + date(g.FirstDate) + ". "
	if g.FirstDate != g.PeakDate {
		start += "Ngày đầu cần bù " + vnd(g.First) + ". Không cộng hai mức. "
	}
	if r.Estimated > 0 {
		start += "Lịch có " + vnd(r.Estimated) + " tạm tính. Hãy đối chiếu ngày và số tiền trước khi trả. "
	}
	return start + "Cần bù tối đa " + vnd(g.Peak) + " ngày " + date(g.PeakDate) + " nếu chi trước thu cùng ngày. " + priorityPrompt
}

const priorityPrompt = "Bạn muốn xem những khoản cần ưu tiên không?"

func priorityReply(d finance.Data, now time.Time, week bool, prior *financeCard, revision int64) aiProposal {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	if week {
		room, rows := weekSchedule(d, now)
		return priorityCard(d, today, room, rows, "trong 7 ngày tới", prior, revision)
	}
	return priorityCard(d, today, calculateRoom(d, now), paymentSchedule(d, now, true), "đến cuối tháng", prior, revision)
}

func priorityCard(d finance.Data, today string, room cashRoom, rows []mcpDeadline, period string, prior *financeCard, revision int64) aiProposal {
	if room.Incomplete {
		return aiProposal{Message: room.question}
	}
	if room.Due == 0 {
		return aiProposal{Message: "Không còn khoản phải trả theo lịch " + period + ". Cú chưa tính chi ngoài lịch."}
	}
	if room.Carry > 0 {
		for _, p := range d.CashPlans {
			if p.Direction == "out" && p.Status == "planned" && p.DueDate < today[:7]+"-01" {
				rows = append(rows, mcpDeadline{Name: p.Title, Amount: p.Amount, Date: p.DueDate, Kind: "scheduled_payable"})
			}
		}
		slices.SortStableFunc(rows, func(a, b mcpDeadline) int { return strings.Compare(a.Date, b.Date) })
	}
	card := financeCard{Version: 1, Type: "deadlines", Currency: "VND", Date: today, Title: "Cần trả " + period, Amount: &room.Due, Status: "Theo hạn trả", Revision: revision}
	if room.Estimated > 0 {
		card.Title = "Dự kiến trả " + period
	}
	offset := 0
	if prior != nil {
		if prior.Revision != revision || prior.Date != today {
			card.Detail = "Sổ hoặc ngày đã thay đổi. Cú hiển thị lại từ đầu. "
		} else if prior.More == 0 {
			return aiProposal{Message: "Bạn đã xem hết các khoản cần trả " + period + "."}
		} else {
			for _, r := range rows {
				if outflowLabels[r.Kind] != "" && r.Amount > 0 {
					offset++
				}
			}
			offset -= prior.More
		}
	}
	skip := offset
	for _, r := range rows {
		label := outflowLabels[r.Kind]
		if label == "" || r.Amount <= 0 {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		if len(card.Rows) >= 4 {
			card.More++
			continue
		}
		if estimatedPayment.MatchString(r.Name) {
			label = "Tạm tính · Chưa xác minh ngày và số tiền"
			r.Name = estimatedPayment.ReplaceAllString(r.Name, "")
		} else if r.Date < today {
			label = "Quá hạn · " + label
		}
		card.Rows = append(card.Rows, cardRow{r.Name, r.Amount, r.Date + " · " + label})
	}
	if card.More > 0 || offset > 0 {
		card.Detail += "Khoản " + strconv.Itoa(offset+1) + "–" + strconv.Itoa(offset+len(card.Rows)) + ". Tổng tính cho cả kỳ. "
	}
	if room.Overdue > 0 {
		card.Detail += "Kiểm tra khoản quá hạn đã trả chưa để tránh trả hai lần. "
	}
	gap := room.Gap
	if room.ProtectedGap != nil {
		gap = room.ProtectedGap
		if bill := room.Gap; bill != nil {
			card.Detail += "Riêng hóa đơn, thiếu tối đa " + vnd(bill.Peak) + " ngày " + bill.PeakDate[8:] + "/" + bill.PeakDate[5:7] + ". Tổng dưới đây đã gồm khoản này, không cộng lại. "
		} else {
			card.Detail += "Theo lịch, đủ trả hóa đơn. "
		}
		card.Detail += "Để giữ cả dự phòng và tiết kiệm: "
	}
	if gap != nil {
		if gap.FirstDate != gap.PeakDate {
			card.Detail += "Cần bù " + vnd(gap.First) + " từ " + gap.FirstDate[8:] + "/" + gap.FirstDate[5:7] + ". Không cộng hai mức. "
		}
		card.Detail += "Cần bù tối đa " + vnd(gap.Peak) + " ngày " + gap.PeakDate[8:] + "/" + gap.PeakDate[5:7] + ". Tính chi trước thu cùng ngày."
		if room.Estimated > 0 {
			card.Detail += " Đối chiếu ngày và số tiền tạm tính trước khi quyết định bù tiền."
		} else if room.Gap != nil {
			card.Detail += " Nếu chưa đủ tiền, hãy trao đổi dời hạn trước kỳ trả."
		} else {
			card.Detail += " Kiểm tra giờ tiền về trước khi dùng quỹ."
		}
	} else if room.Cash == nil {
		card.Detail += "Chưa có số dư để kiểm tra khả năng thanh toán."
	}
	return reportReply(card)
}

const statementOffer = " có thể phát sinh lãi. Bạn muốn xem có thể trả thêm bao nhiêu không?"

const statementTrialTitle = "Tính thử trả thêm sao kê"

func statementReviewReply(d finance.Data, now time.Time, prompt, cardID string, cash, living *float64) aiProposal {
	today := now.Format(time.DateOnly)
	d = withTrialCash(d, now, cash)
	if living != nil {
		d.Preferences.Essentials = *living
	}
	// Match the displayed reminder against current records, never use the quoted amount as input.
	var name, matchedID string
	var remaining float64
	through := now.AddDate(0, 0, 3).Format(time.DateOnly)
	for _, card := range paymentsThrough(d, today).Debts {
		if card.Kind != "card" || card.CreatedAt > today || cardID != "" && card.ID != cardID {
			continue
		}
		for _, st := range card.CardStatements {
			if st.Method != "minimum" || st.DueDate < today || st.DueDate > through {
				continue
			}
			paid := finance.CardStatementPaid(card, st, d.Payments, today)
			left := st.StatementBalance - paid
			if paid < st.MinimumDue || left <= 0 || left > card.Balance {
				continue
			}
			when := "ngày " + st.DueDate[8:] + "/" + st.DueDate[5:7]
			if st.DueDate == today {
				when = "hôm nay"
			}
			if cardID != "" || prompt == weekIntro+"sao kê "+card.Name+" đến hạn "+when+". Bạn đã trả đủ tối thiểu. Phần còn lại "+vnd(left)+statementOffer {
				if name != "" {
					return aiProposal{Message: "Có nhiều thẻ trùng tên và số dư. Bạn muốn xem thẻ nào?"}
				}
				name, matchedID, remaining = card.Name, card.ID, left
			}
		}
	}
	if remaining == 0 {
		return aiProposal{Message: "Lời nhắc không còn khớp với sổ. Bạn kiểm tra lại số dư sao kê hiện tại nhé."}
	}
	r := spendingRoom(d, now)
	if r.Cash == nil || living == nil && !d.Preferences.PlanConfigured && d.Preferences.Essentials == 0 {
		c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: today, ID: matchedID, Title: statementTrialTitle, Status: "Chưa ghi thanh toán", Detail: debtCashPrompt, Rows: []cardRow{{name, remaining, "Sao kê còn lại"}}}
		if r.Cash != nil {
			c.Detail = debtLivingPrompt
			if cash != nil {
				c.Rows = append(c.Rows, cardRow{"Số dư tính thử", *cash, ""})
			}
		}
		return reportReply(c)
	}
	switch {
	case r.Incomplete:
		return aiProposal{Message: r.question}
	case r.EarlyQuestion != "":
		return aiProposal{Message: r.EarlyQuestion}
	case r.StatementCheck || r.FullPlanGap == nil:
		return aiProposal{Message: "Bạn kiểm tra giúp số dư còn phải trả trên sao kê kỳ này nhé."}
	case r.Overdue > 0 || r.Estimated+r.EarlyEstimated > 0:
		return aiProposal{Message: "Còn khoản quá hạn hoặc tạm tính. Bạn kiểm tra lịch trả trước khi trả thêm nhé."}
	}
	if remaining != r.reservedStatements[matchedID] {
		return aiProposal{Message: "Bạn kiểm tra giúp kỳ sao kê và số tiền còn lại nhé."}
	}
	available := max(0, remaining-*r.FullPlanGap)
	detail := "Tính theo sổ sau khi ưu tiên sinh hoạt, dự phòng, tiết kiệm và nghĩa vụ khác. Chưa ghi thanh toán."
	if available < remaining {
		detail += " Phần chưa trả có thể phát sinh lãi. Kiểm tra điều khoản của ngân hàng."
	}
	return reportReply(financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: today, Title: "Có thể trả thêm cho " + name, Status: "Đã đủ tối thiểu", Amount: &available, Detail: detail, Rows: []cardRow{
		{"Sao kê còn lại", remaining, ""}, {"Còn lại nếu trả thêm", remaining - available, ""},
	}})
}

func roomReply(d finance.Data, now time.Time, q string) aiProposal {
	r := spendingRoom(d, now)
	if r.Cash == nil {
		return aiProposal{Message: askCash}
	}
	forecast := strings.HasPrefix(q, "cuối tháng")
	c := r.card(now.In(spendZone).Format(time.DateOnly), forecast)
	if r.Incomplete {
		c.Detail += " " + r.question
	} else if !forecast && c.Amount != nil && *c.Amount > 0 && !d.Preferences.PlanConfigured && d.Preferences.Essentials == 0 {
		// Without living costs this is money left, not a safe amount to spend.
		c.Title = strings.Replace(c.Title, "Có thể chi", "Còn lại", 1)
		if c.Status == "Theo sổ" {
			c.Status = "Tạm tính · Chưa trừ sinh hoạt"
		}
		c.Detail = "Chưa trừ sinh hoạt thiết yếu nên đây chưa phải mức chi an toàn. " + c.Detail
		if !strings.Contains(c.Detail, "?") {
			c.Detail += " " + monthlyLivingPrompt
		}
	}
	return reportReply(c)
}

func reportReply(c financeCard) aiProposal {
	// The card below already lists every category. Say the top one and the days it covers.
	if day, err := time.Parse(time.DateOnly, c.Date); err == nil && c.Type == "spending" && c.Title == "Chi theo danh mục" && c.Status == "Tháng này" && len(c.Rows) > 0 && c.Amount != nil {
		month := strconv.Itoa(int(day.Month()))
		return aiProposal{Message: "📅 1/" + month + "–" + strconv.Itoa(day.Day()) + "/" + month + " · chi **" + vnd(*c.Amount) + "**\n\nNhiều nhất: " + c.Rows[0].Label + " · **" + vnd(c.Rows[0].Amount) + "**", report: &c}
	}
	text := c.Title
	if c.Amount != nil {
		text += ": **" + vnd(*c.Amount) + "**"
	}
	for _, row := range c.Rows {
		text += "\n- " + row.Label + ": " + vnd(row.Amount)
		if row.Detail != "" {
			text += " (" + row.Detail + ")"
		}
	}
	return aiProposal{Message: text + "\n\n" + c.Detail, report: &c}
}

// Compare projections, never a promised bank balance. Do not repeat unrelated warnings.
func scheduleChangeNotice(before, after finance.Data, now time.Time) string {
	next := calculateRoom(after, now)
	if next.Forecast == nil {
		return ""
	}
	old := calculateRoom(before, now)
	date := func(day string) string { return day[8:] + "/" + day[5:7] }
	same := func(a, b *scheduleGap) bool { return a == b || a != nil && b != nil && *a == *b }
	if same(old.Gap, next.Gap) && same(old.ProtectedGap, next.ProtectedGap) {
		return ""
	}
	if next.Gap == nil {
		if g := next.ProtectedGap; g != nil {
			text := "Theo lịch mới, đủ trả hóa đơn nhưng có thể phải dùng tiền đã để riêng từ " + date(g.FirstDate) + "."
			text += " Để giữ dự phòng và tiết kiệm, cần bù tối đa " + vnd(g.Peak) + " ngày " + date(g.PeakDate) + ". Cú tính chi trước thu cùng ngày."
			if next.Due > 0 {
				text += " " + priorityPrompt
			}
			return text
		}
		if old.ProtectedGap != nil {
			return "Theo lịch mới, không còn ngày dự kiến hụt quỹ dự phòng và tiết kiệm trong tháng. Chưa tính chi ngoài lịch."
		}
		return "Theo lịch mới, không còn ngày dự kiến thiếu tiền trong tháng. Chưa tính chi ngoài lịch."
	}
	g := next.Gap
	text := "Theo lịch tháng này, có thể thiếu " + vnd(g.Peak) + " ngày " + date(g.PeakDate) + "."
	if g.FirstDate != g.PeakDate {
		text = "Có thể thiếu " + vnd(g.First) + " từ " + date(g.FirstDate) + ", nhiều nhất " + vnd(g.Peak) + " ngày " + date(g.PeakDate) + "."
	}
	if protected := next.ProtectedGap; protected != nil {
		text += " Để giữ cả dự phòng và tiết kiệm, tổng cần bù là " + vnd(protected.Peak) + " ngày " + date(protected.PeakDate) + " (đã gồm phần thiếu trên)."
	}
	return text + " Cú tính chi trước thu cùng ngày. " + priorityPrompt
}
