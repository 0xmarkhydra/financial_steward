package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"maps"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func fixedPlan(principal, payment, count, last, fees float64) *finance.FixedPlan {
	return monthlyPlan(principal, payment, count, last, fees, 0)
}
func monthlyPlan(principal, payment, count, last, fees, periodic float64) *finance.FixedPlan {
	if periodic > 0 {
		fees = count * periodic
	}
	p := &finance.FixedPlan{Months: int(count), LastPayment: last, Fees: fees, PeriodicFee: periodic}
	p.EstimatedAnnualRate = p.AnnualRate(principal, payment)
	return p
}

func annualRateText(p *finance.FixedPlan) string {
	label := strings.Replace(fmt.Sprintf("%.2f", p.EstimatedAnnualRate), ".", ",", 1)
	if p.EstimatedAnnualRate == 0 {
		return "Lãi suất ước tính ≈ 0%/năm"
	}
	s := "Lãi suất ≈ " + label + "%/năm · Dư nợ giảm dần"
	if p.PeriodicFee > 0 {
		s += " (đã trừ " + vnd(p.PeriodicFee) + "/kỳ)"
	} else if p.Fees > 0 {
		s += " (phí phân bổ theo số tiền mỗi kỳ)"
	}
	return s
}

// All amounts are whole VND. The quote describes the remaining contract,
// never a bank payoff quote, a monthly interest charge or an APR.
func installmentQuote(args map[string]any) (summary, question string) {
	principal, _ := args["amount"].(float64)
	payment, _ := args["fixedPayment"].(float64)
	count, _ := args["remainingPayments"].(float64)
	last, different := args["lastPayment"].(float64)
	fees, known := args["includedFees"].(float64)
	if principal <= 0 {
		return "", "Dư gốc hiện tại là bao nhiêu, chưa tính lãi và phí?"
	}
	if payment <= 0 {
		return "", "Mỗi kỳ bạn trả cố định bao nhiêu, gồm cả gốc và lãi? Mức tối thiểu có thể khác số thực trả."
	}
	if count < 1 || count > 600 || count != float64(int(count)) {
		return "", countPrompt
	}
	if !different {
		last = payment
	}
	total := (count-1)*payment + last
	if last <= 0 || total > 9e15 || total < principal || total-principal < fees {
		return "", mismatchPrompt
	}
	periodic, _ := args["includedPeriodicFee"].(float64)
	if fee, ok := args["periodicFee"].(float64); ok {
		included, known := args["feeIncluded"].(bool)
		if !known {
			return "", "Phí " + vnd(fee) + " mỗi kỳ, kể cả kỳ cuối, " + feeInclusionPrompt
		}
		if !included {
			payment += fee
			last += fee
			total += count * fee
		}
		periodic = fee
	}
	if periodic > 0 {
		fees, known = count*periodic, true
		if periodic >= min(payment, last) || total-fees < principal || total > 9e15 {
			return "", "Tiền trả sau khi tách phí chưa khớp dư gốc. Bạn kiểm tra lại số kỳ, tiền trả và phí nhé?"
		}
	}
	summary = fmt.Sprintf("Còn %.0f kỳ · Tổng trả %s", count, vnd(total))
	if different && last != payment {
		summary += " (kỳ cuối " + vnd(last) + ")"
	}
	down, hasDown := args["downPayment"].(float64)
	upfront, hasFee := args["upfrontFee"].(float64)
	if hasDown || hasFee {
		if total+down+upfront > 9e15 {
			return "", mismatchPrompt
		}
		summary += "\nMỗi kỳ thường: " + vnd(payment)
		if hasDown {
			summary += "\nTrả trước vào gốc: " + vnd(down)
		}
		if hasFee {
			summary += "\nPhí ban đầu: " + vnd(upfront) + " · Tổng chi phí vay: " + vnd(total-principal+upfront)
			if hasDown {
				summary += "\nTổng tiền mua trả góp: " + vnd(total+down+upfront)
			}
		}
		if upfront > 0 {
			summary += "\nTỷ lệ năm dưới đây chưa gồm phí ban đầu."
		}
	}
	if !known {
		summary += "\nChênh lệch gốc: " + vnd(total-principal) + " (lãi và phí)"
		if total > principal {
			cost := fixedPlan(principal, payment, count, last, 0).EstimatedAnnualRate
			summary += strings.Replace(fmt.Sprintf("\nChi phí gồm lãi và phí ≈ %.2f%%/năm trên dư nợ giảm dần", cost), ".", ",", 1)
		}
		return summary, feePrompt
	}
	interest := total - principal - fees
	if args["interestExpected"] == float64(0) && interest != 0 {
		return "", "Bạn nói không lãi nhưng tổng trả vẫn cao hơn gốc và phí. Kỳ cuối phải trả bao nhiêu?"
	}
	summary += "\nLãi còn lại: " + vnd(interest) + " · Phí: " + vnd(fees)
	if apr, _ := args["apr"].(float64); apr == 0 && args["interestExpected"] != float64(0) {
		summary += "\n" + annualRateText(monthlyPlan(principal, payment, count, last, fees, periodic))
	}
	return summary, ""
}

func hasInstallmentQuote(args map[string]any) bool {
	return args["fixedPayment"] != nil || args["remainingPayments"] != nil || args["lastPayment"] != nil || args["includedFees"] != nil || args["includedPeriodicFee"] != nil
}

func estimateFromTool(d finance.Data, args map[string]any, turns []aiMessage, now time.Time) string {
	name, saved := args["debtName"].(string)
	prefix := ""
	if saved {
		if args["compareMonthlyBudget"] == true {
			return "Khoản vay đã có trong sổ. Hãy đối chiếu lịch trả hiện tại trước khi tính thêm kỳ mới."
		}
		if args["downPayment"] != nil || args["upfrontFee"] != nil {
			return "Không cộng tiền trả trước hoặc phí ban đầu vào dư nợ còn lại."
		}
		delete(args, "debtName")
		snapshot := currentDebts(d, now.Format(time.DateOnly))
		rows := namedDebts(snapshot, spendKey(name), false)
		if len(rows) == 0 {
			return "Không tìm thấy khoản vay này. Bạn kiểm tra lại tên trong mục Nợ nhé."
		}
		var selection []aiMessage
		if len(turns) > 0 {
			_, selection = debtRequest(turns)
		}
		v := &rows[0]
		if len(rows) > 1 {
			v = selectedDebt(rows, selection, viewDebt)
			if v == nil {
				return debtChoices(rows, viewDebt)
			}
		} else if len(selection) > 0 {
			return "Danh sách khoản vay đã thay đổi. Bạn chọn lại khoản cần tính nhé."
		}
		if v.Balance <= 0 || v.Kind == "card" || v.InterestFree || !hasInstallmentQuote(args) {
			return interestReply(d, name, true, selection...)
		}
		args["amount"] = v.Balance
		prefix = v.Name + " · Dư gốc **" + vnd(v.Balance) + "**\n"
		if v.APR > 0 {
			prefix += debtRate(*v) + " theo hợp đồng\n"
		}
	}
	if args["amount"] == nil {
		return "Dư gốc hiện tại là bao nhiêu, chưa tính lãi và phí?"
	}
	if validateExtra("estimate_installment_interest", args) != nil {
		return "Bạn kiểm tra lại dư gốc, tiền trả mỗi kỳ, số kỳ còn lại và phí nhé."
	}
	summary, question := installmentQuote(args)
	if question != "" {
		return prefix + strings.TrimSpace(summary+"\n"+question)
	}
	if args["compareMonthlyBudget"] == true {
		summary += installmentBudget(d, now, args)
	}
	return prefix + summary + "\nƯớc tính với kỳ đầu sau một tháng. Chưa thay đổi sổ."
}

func installmentBudget(d finance.Data, now time.Time, args map[string]any) string {
	d = purchaseScenario(d, now, args)
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)
	room := r["cashRoom"].(cashRoom)
	switch {
	case room.Incomplete:
		return "\n" + room.question
	case room.StatementCheck:
		return "\nCần đối chiếu dư nợ sao kê trước khi tính ngân sách."
	case r["configuredIncome"] != true && args["trialIncome"] == nil:
		return "\nChưa biết thu nhập tháng."
	case r["configuredEssentials"] != true && args["trialEssentials"] == nil:
		return "\nChưa biết chi phí sinh hoạt thiết yếu ngoài hóa đơn."
	}
	net := r["monthlyNetAfterSpendingAndGoals"].(float64) - max(0, room.StatementExtra-room.EarlyStatementExtra)
	payment := args["fixedPayment"].(float64)
	last, ok := args["lastPayment"].(float64)
	if !ok {
		last = payment
	}
	if args["feeIncluded"] == false {
		fee := args["periodicFee"].(float64)
		payment += fee
		last += fee
	}
	if args["remainingPayments"] == float64(1) {
		payment = last
	}
	text := "\nSo từng kỳ riêng với kế hoạch tháng " + r["month"].(string) + " (không phải tiền mặt hay dự báo, chưa trừ trả trước và phí ban đầu)."
	text += "\nTrước kỳ mới: " + vnd(net) + " · Sau một kỳ: " + vnd(net-payment)
	if last != payment {
		text += " · Nếu là kỳ cuối: " + vnd(net-last)
	}
	return text
}

func installmentAnswer(args map[string]any) string {
	summary, question := installmentQuote(args)
	if summary == "" {
		return question
	}
	if question != "" {
		return summary + "\n" + question
	}
	return summary
}

// Weight each month's interest by its opening balance, never include fees.
// Only annualize a regular monthly schedule. The first period assumes one month.
func scheduleRate(d finance.Debt) (float64, bool) {
	if len(d.Installments) == 0 || d.Original <= 0 || d.Kind == "card" {
		return 0, false
	}
	start, err := time.Parse(time.DateOnly, d.CreatedAt)
	if err != nil {
		return 0, false
	}
	month := time.Date(start.Year(), start.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	balance := d.Original
	var exposure, interest float64
	for _, r := range d.Installments {
		if balance <= 0 || r.Date != finance.DueInMonth(month, d.DueDayForMonth(month)) {
			return 0, false
		}
		exposure += balance
		interest += r.Interest
		balance -= r.Principal
		month = month.AddDate(0, 1, 0)
	}
	return math.Round(interest*120000/exposure) / 100, balance == 0
}

func scheduleTerms(d finance.Debt) string {
	var interest, fees float64
	for _, r := range d.Installments {
		interest += r.Interest
		fees += r.Fee
	}
	text := fmt.Sprintf("%d kỳ · Tổng lãi %s · Phí %s", len(d.Installments), vnd(interest), vnd(fees))
	if rate := debtRate(d); rate != "" {
		return text + "\n" + rate
	}
	return text + "\nChưa quy đổi %/năm vì lịch không khớp kỳ tháng."
}

type paymentTotals struct {
	Total    float64 `json:"financingCostPaid"`
	Rollover float64 `json:"rolloverFeesPaid"`
	Interest float64 `json:"interestPaid"`
	Fees     float64 `json:"feesPaid"`
}

func (v *paymentTotals) add(p finance.Payment) {
	v.Interest += p.Interest
	v.Fees += p.Fee
	v.Total = v.Interest + v.Fees
	if p.CardMethod == "rollover" {
		v.Rollover += p.Fee
	}
}

func monthlyPayments(rows []finance.Payment, day string) (principal float64, costs paymentTotals) {
	for _, p := range rows {
		if p.Date <= day && strings.HasPrefix(p.Date, day[:7]) {
			principal += p.Principal
			costs.add(p)
		}
	}
	return
}

func paymentsByDebt(rows []finance.Payment) map[string]paymentTotals {
	paid := make(map[string]paymentTotals)
	for _, p := range rows {
		v := paid[p.DebtID]
		v.add(p)
		paid[p.DebtID] = v
	}
	return paid
}

// Positive adjustments reduce outstanding principal without moving cash.
type principalBreakdown struct {
	Recorded  float64 `json:"principalPaidRecorded"`
	Reduction float64 `json:"nonCashPrincipalReduction"`
}

func principalByDebt(d finance.Data) map[string]principalBreakdown {
	rows := make(map[string]principalBreakdown)
	for _, p := range d.Payments {
		v := rows[p.DebtID]
		v.Recorded += p.Principal
		rows[p.DebtID] = v
	}
	for _, r := range d.DebtReconciliations {
		v := rows[r.DebtID]
		v.Reduction += r.Before - r.After
		rows[r.DebtID] = v
	}
	return rows
}

type productCost struct {
	Name   string `json:"name"`
	Lender string `json:"lender,omitempty"`
	paymentTotals
}

func financingCosts(d finance.Data, cards bool, needle, from, to string) []productCost {
	var payments []finance.Payment
	for _, p := range d.Payments {
		if p.Date >= from && p.Date <= to {
			payments = append(payments, p)
		}
	}
	paid := paymentsByDebt(payments)
	rows := []productCost{}
	for _, v := range d.Debts {
		if (v.Kind == "card") != cards || v.CreatedAt > to || needle != "" && !strings.Contains(searchText(v.Name), needle) && !strings.Contains(searchText(v.Lender), needle) {
			continue
		}
		rows = append(rows, productCost{v.Name, v.Lender, paid[v.ID]})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Total > rows[j].Total })
	return rows
}

const cardCostTitle = "Lãi và phí thẻ đã trả · "
const loanCostTitle = "Lãi và phí vay đã trả · "

var costQuestion = regexp.MustCompile(`^(?:(thang nay|thang truoc) )?(?:(?:toi |minh )?(?:da )?(?:mat|ton) bao nhieu(?: tien)? (?:vi |cho )?(?:dung |su dung )?|(?:tong )?(?:chi phi (?:dung |su dung )?|lai (?:va )?phi ))(the(?: tin dung)?|(?:cac )?khoan vay|vay)(?: (thang nay|thang truoc))?(?: la bao nhieu)?$`)

func financingQuery(question string, prior *financeCard, now time.Time) (string, string) {
	q := searchText(question)
	if prior != nil && prior.Type == "spendable" && (strings.HasPrefix(prior.Title, cardCostTitle) || strings.HasPrefix(prior.Title, loanCostTitle)) {
		short := strings.TrimSuffix(strings.TrimPrefix(q, "con "), " thi sao")
		switch short {
		case "thang nay", "thang truoc":
			q = "chi phi the " + short
			if strings.HasPrefix(prior.Title, loanCostTitle) {
				q = "chi phi vay " + short
			}
		case "the", "the tin dung", "khoan vay", "cac khoan vay":
			for _, period := range []string{"month", "last_month"} {
				from, _ := spendRange(now, period)
				if from == prior.From {
					q = "chi phi " + short + " " + searchText(spendPeriod[period])
					break
				}
			}
		}
	}
	m := costQuestion.FindStringSubmatch(q)
	if m == nil {
		return "", ""
	}
	period := map[string]string{"thang nay": "month", "thang truoc": "last_month"}[m[1]+m[3]]
	if strings.HasPrefix(m[2], "the") {
		return "card_costs", period
	}
	return "loan_costs", period
}

func financingReport(d finance.Data, now time.Time, kind, period string) aiProposal {
	title := cardCostTitle
	if kind == "loan_costs" {
		title = loanCostTitle
	}
	from, to := spendRange(now, period)
	var total float64
	c := financeCard{Version: 1, Type: "spendable", Title: title + spendPeriod[period], Status: "Theo ngày thanh toán", Date: to, From: from, Currency: "VND", Amount: &total}
	for _, row := range financingCosts(d, kind == "card_costs", "", from, to) {
		if row.Total == 0 {
			continue
		}
		total += row.Total
		detail := "Lãi " + vnd(row.Interest) + " · Phí " + vnd(row.Fees)
		if row.Rollover > 0 {
			detail += " (gồm phí đáo " + vnd(row.Rollover) + ")"
		}
		label := row.Name
		if row.Lender != "" && row.Lender != row.Name {
			label += " · " + row.Lender
		}
		c.Rows = append(c.Rows, cardRow{label, row.Total, ""})
		c.Detail += label + ": " + detail + "\n"
	}
	c.Detail += "Không tính tiền mua hàng, gốc và phí dự kiến."
	if total == 0 {
		c.Detail = "Chưa thấy khoản lãi hoặc phí đã trả trong sổ kỳ này. Có thể còn khoản chưa ghi."
	}
	return reportReply(c)
}

// Remaining contractual payments, never an early payoff quote.
type planBalance struct {
	Interest float64 `json:"plannedInterestRemaining"`
	Fees     float64 `json:"plannedFeesRemaining"`
	Total    float64 `json:"plannedTotalRemaining"`
}

func remainingPlan(d finance.Debt, paid paymentTotals) *planBalance {
	p := d.FixedPlan
	if (p == nil && len(d.Installments) == 0) || d.Balance <= 0 {
		return nil
	}
	var left planBalance
	if d.Statement != nil {
		rest, ok := d.ContractRemainder(*d.Statement)
		if !ok {
			return nil
		}
		left.Interest, left.Fees = rest.Interest, rest.Fee
		paid.Interest -= d.AtStatement.Interest
		paid.Fees -= d.AtStatement.Fee
	} else if p != nil {
		left.Interest, left.Fees = p.Total(d.Minimum)-p.Principal(d.Original)-p.Fees, p.Fees
		if prior := p.PriorPaid; prior != nil {
			paid.Interest -= prior.Interest
			paid.Fees -= prior.Fee
			if paid.Interest < 0 || paid.Fees < 0 {
				return nil
			}
		}
	} else {
		for _, r := range d.Installments {
			left.Interest += r.Interest
			left.Fees += r.Fee
		}
	}
	left.Interest -= paid.Interest
	left.Fees -= paid.Fees
	if left.Interest < 0 || left.Fees < 0 {
		return nil
	}
	left.Total = d.Balance + left.Interest + left.Fees
	return &left
}

func expiredPlan(d finance.Debt, now time.Time) bool {
	return d.Balance > 0 && (d.StatementEnded(now) || (d.FixedPlan != nil && d.FixedMonth(now) >= d.FixedPlan.Months) ||
		(len(d.Installments) > 0 && d.Installments[len(d.Installments)-1].Date < now.Format("2006-01")+"-01"))
}

const reconcilePrompt = "Bạn đã trả hết hay có lịch trả mới?"

func expiredQuestion(v finance.Debt) string {
	return fmt.Sprintf("Khoản %s đã hết kỳ theo kế hoạch nhưng sổ còn %s tiền gốc. %s", v.Name, vnd(v.Balance), reconcilePrompt)
}

var settledAnswer = regexp.MustCompile(`^(?:(?:tôi|mình|em|anh|chị) )?(?:đã |vừa )?(?:trả hết|tất toán|thanh toán hết)(?: rồi)?$`)
var renewedAnswer = regexp.MustCompile(`^(?:có |đã có )?lịch (?:trả |trả nợ )?mới(?: rồi)?$`)

func reconcileReply(d finance.Data, now time.Time, previous, answer string) string {
	for _, v := range currentDebts(d, now.Format(time.DateOnly)).Debts {
		if !expiredPlan(v, now) || !strings.HasSuffix(previous, expiredQuestion(v)) {
			continue
		}
		if len(namedDebts(d, spendKey(v.Name), true)) > 1 {
			return "Có nhiều khoản cùng tên " + v.Name + ". Bạn mở mục Nợ và chọn đúng khoản theo ngày bắt đầu nhé."
		}
		if settledAnswer.MatchString(answer) {
			return "Bạn đã trả " + v.Name + " ngày nào, tổng cộng bao nhiêu tiền, gồm bao nhiêu lãi và phí tất toán? Nếu không có lãi hay phí, bạn nói rõ nhé."
		}
		return "Bạn gửi lịch mới của " + v.Name + " nhé: ngày trả, tiền gốc, lãi và phí từng kỳ. Nếu trả đều, cho Cú biết ngày kỳ đầu, số kỳ, số tiền mỗi kỳ và tổng phí."
	}
	return "Sổ đã thay đổi. Bạn kiểm tra lại khoản vay trong mục Nợ nhé."
}

// A contract rate change does not reprice an existing payment schedule.
func planRateNote(d finance.Debt) string {
	if d.APR <= 0 || d.Balance <= 0 {
		return ""
	}
	var rate float64
	basis := "bình quân theo dư gốc đầu kỳ"
	if d.FixedPlan != nil {
		rate = d.FixedPlan.EstimatedAnnualRate
		basis = "theo dư nợ giảm dần"
	} else {
		var ok bool
		if rate, ok = scheduleRate(d); !ok {
			return ""
		}
	}
	if math.Round(d.APR*100) == math.Round(rate*100) {
		return ""
	}
	return strings.Replace(fmt.Sprintf("Theo lịch trả: ≈ %.2f%%/năm %s, khác mức hợp đồng. Tiền lãi còn lại tính theo lịch đã lưu.", rate, basis), ".", ",", 1)
}

func planSummary(d finance.Debt, paid paymentTotals) string {
	if expiredPlan(d, time.Now().In(spendZone)) {
		return expiredQuestion(d)
	}
	if d.Balance <= 0 || d.FixedPlan == nil && len(d.Installments) == 0 {
		return ""
	}
	left := remainingPlan(d, paid)
	if left == nil {
		return "Lãi hoặc phí đã ghi vượt kế hoạch. Cần đối chiếu lại lịch trả."
	}
	summary := "Lãi còn lại theo kế hoạch: " + vnd(left.Interest) + " · Phí còn lại: " + vnd(left.Fees) + "\nTổng còn phải trả theo lịch: " + vnd(left.Total)
	if note := planRateNote(d); note != "" {
		return note + "\n" + summary
	}
	return summary
}

var interestQuestion = regexp.MustCompile(`^(?:(?:khoản (?:vay |nợ )?)?(.{1,100}?) )??(?:còn (?:phải trả )?bao nhiêu (?:tiền )?lãi|còn (?:phải trả )?(?:tiền )?lãi bao nhiêu|(?:tiền )?lãi còn lại (?:là )?bao nhiêu|đã trả bao nhiêu (?:tiền )?lãi|(lãi suất|lãi) bao nhiêu(?: ?%(?:/năm)?| một năm|/năm)?)$`)

// Rate questions are reads, including a short follow-up to a debt receipt.
// Never reuse a prior number, a balance or an assistant-supplied percentage.
const ratePercent = `(?:bao nhiêu|mấy) ?(?:%|phần trăm)(?: ?/ ?năm| (?:một|mỗi) năm)?`
const rateAmount = `(?:là )?(?:` + ratePercent + `|bao nhiêu(?: (?:một|mỗi) năm|/năm)?)`
const rateSuffix = `(?:lãi suất(?: năm)? ` + rateAmount + `|lãi ` + ratePercent + `)`

var rateFirst = regexp.MustCompile(`^lãi suất (?:năm )?(?:của )?(?:khoản (?:vay |nợ )?)?(.{1,100}?) ` + rateAmount + `$`)
var rateLast = regexp.MustCompile(`^(?:khoản (?:vay |nợ )?)?(.{1,100}?) ` + rateSuffix + `$`)
var rateFollowUp = regexp.MustCompile(`^(?:còn )?(?:khoản (?:vay |nợ )?(?:này|đó) )?(?:` + rateSuffix + `|` + ratePercent + `|(?:hiện |cho xem |tính )?(?:thêm )?% (?:lãi|lãi suất) ?/ ?năm(?: chứ| nhé| đi)?)$`)
var debtAnswer = regexp.MustCompile(`^(?:Đã ghi sổ · ([^\n]+)\nDư gốc: |([^\n]+?) · (?:Dư gốc \*\*|Lãi suất|Không tính lãi)|Đã ghi trả ([^\n]+) · \d{4}-\d{2}-\d{2}\n(?:Gốc|Lãi|Phí) )`)

func rateRequest(q string, messages []aiMessage) string {
	if !rateFollowUp.MatchString(q) {
		match := rateFirst.FindStringSubmatch(q)
		if match == nil {
			match = rateLast.FindStringSubmatch(q)
		}
		if match == nil {
			return ""
		}
		return debtReference(match[1], messages)
	}
	return debtReference("", messages)
}

func debtReference(name string, messages []aiMessage) string {
	if name != "" && name != "này" && name != "đó" {
		return name
	}
	for i := len(messages) - 2; i >= 1 && messages[i].Role == "assistant"; i -= 2 {
		answer := messages[i].Content
		if m := debtAnswer.FindStringSubmatch(answer); m != nil {
			return m[1] + m[2] + m[3]
		}
		if !strings.HasPrefix(answer, debtChoiceIntro+" ") || !strings.Contains(answer, viewDebt) {
			break
		}
	}
	return ""
}

const (
	debtChoiceIntro = "Có nhiều khoản cùng tên"
	viewDebt        = "Bạn muốn xem khoản nào?"
	payDebt         = "Bạn đã trả khoản nào?"
	changeRate      = "Bạn muốn sửa lãi suất khoản nào?"
)

// A retry must immediately follow the same kind of list. Never reuse a read choice for a write.
func debtRequest(messages []aiMessage) (string, []aiMessage) {
	i := len(messages) - 1
	var selection []aiMessage
	for i >= 2 && messages[i].Role == "user" && debtChoiceNumber.MatchString(normalizedQuestion(messages[i].Content)) && messages[i-1].Role == "assistant" && strings.HasPrefix(messages[i-1].Content, debtChoiceIntro+" ") {
		if selection == nil {
			selection = messages[i-1:]
		} else if selection[0].Content != messages[i-1].Content {
			break
		}
		i -= 2
	}
	return messages[i].Content, selection
}

var contractRate = regexp.MustCompile(`^(?:(?:sửa|đổi|cập nhật) )?lãi suất (?:của )?(?:khoản (?:vay |nợ )?)?(.{1,100}?) (?:theo hợp đồng )?(?:là |thành )?([0-9]{1,4}(?:[.,][0-9]{1,4})?) ?% ?(?:/ ?năm|một năm|mỗi năm)$`)

func contractProposal(d finance.Data, match []string, selection []aiMessage, seen map[string]string) aiProposal {
	rows := namedDebts(d, spendKey(match[1]), false)
	if len(rows) == 0 || len(selection) > 0 && len(rows) < 2 {
		return aiProposal{Message: "Chưa xác định được khoản cần sửa. Bạn kiểm tra lại tên trong mục Nợ nhé."}
	}
	debt := &rows[0]
	if len(rows) > 1 {
		debt = selectedDebt(rows, selection, changeRate)
		if debt == nil {
			return aiProposal{Message: debtChoices(rows, changeRate)}
		}
	}
	rate, _ := strconv.ParseFloat(strings.Replace(match[2], ",", ".", 1), 64)
	if rate > 1000 {
		return aiProposal{Message: "Lãi suất vượt mức hỗ trợ. Bạn kiểm tra lại %/năm trên hợp đồng nhé."}
	}
	if rate == debt.APR && (rate > 0 || debt.InterestFree) {
		return aiProposal{Message: debt.Name + " đã có mức này trong sổ. " + debtRate(*debt)}
	}
	args := map[string]any{"debtId": debt.ID, "reason": "Cập nhật lãi suất năm theo hợp đồng"}
	if rate == 0 {
		if debt.Kind == "card" {
			return aiProposal{Message: "Đây là miễn lãi trong kỳ sao kê hay lãi suất hợp đồng của thẻ?"}
		}
		args["interestExpected"] = float64(0)
	} else {
		args["apr"] = rate
	}
	seen[debt.ID] = debt.Name + " · Ngày bắt đầu " + debt.CreatedAt + " · Dư gốc " + vnd(debt.Balance)
	raw, _ := json.Marshal(args)
	return aiProposal{call: &aiCall{Name: "update_debt", Arguments: string(raw), selectedRateID: debt.ID}}
}

var namedDebtPayment = regexp.MustCompile(`^(?:(?:hôm nay|hôm qua|nay) )?(?:(?:tôi|mình|em|anh) )?(?:đã |vừa |mới )?trả (?:nợ |góp )?(.{1,100}?) (?:tổng (?:cộng )?)?[0-9]`)
var debtChoiceNumber = regexp.MustCompile(`^(?:chọn )?(?:khoản )?(?:số |thứ )?([0-9]{1,3})$`)

func namedDebts(d finance.Data, name string, activeOnly bool) []finance.Debt {
	var rows []finance.Debt
	for _, v := range d.Debts {
		if (!activeOnly || v.Balance > 0) && spendKey(v.Name) == name {
			rows = append(rows, v)
		}
	}
	return rows
}

func debtChoices(rows []finance.Debt, question string) string {
	if len(rows) > 8 {
		return "Có nhiều khoản cùng tên. Bạn mở mục Nợ và chọn đúng khoản theo ngày bắt đầu và dư gốc nhé."
	}
	lines := []string{debtChoiceIntro + " " + rows[0].Name + ". " + question}
	shown := make(map[string]bool)
	for i, v := range rows {
		rate := debtRate(v)
		if rate == "" {
			rate = "Chưa rõ lãi suất"
		}
		date := v.CreatedAt
		if t, err := time.Parse(time.DateOnly, date); err == nil {
			date = t.Format("02/01/2006")
		}
		line := fmt.Sprintf("%s · Gốc ban đầu %s · Còn %s · %s", date, vnd(v.Original), vnd(v.Balance), rate)
		if question != viewDebt && shown[line] {
			return "Các khoản cùng tên có thông tin giống nhau. Bạn mở mục Nợ, kiểm tra lịch sử rồi chọn đúng khoản nhé."
		}
		shown[line] = true
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, line))
	}
	return strings.Join(lines, "\n\n") + "\n\nBạn nhắn số thứ tự, ví dụ “khoản 2”."
}

// A number only refers to the exact list shown on the immediately preceding turn.
func selectedDebt(rows []finance.Debt, messages []aiMessage, question string) *finance.Debt {
	n := len(messages)
	if len(rows) < 2 || len(rows) > 8 || n < 2 || messages[n-2].Role != "assistant" || messages[n-2].Content != debtChoices(rows, question) {
		return nil
	}
	index := choiceIndex(messages[n-1].Content, len(rows))
	if index < 0 {
		return nil
	}
	return &rows[index]
}

func choiceIndex(text string, count int) int {
	match := debtChoiceNumber.FindStringSubmatch(normalizedQuestion(text))
	if match == nil {
		return -1
	}
	index, _ := strconv.Atoi(match[1])
	if index < 1 || index > count {
		return -1
	}
	return index - 1
}

func interestReply(d finance.Data, name string, rateOnly bool, turns ...aiMessage) string {
	d = currentDebts(d, time.Now().In(spendZone).Format(time.DateOnly))
	rows := namedDebts(d, spendKey(name), false)
	if len(rows) < 2 && len(turns) > 0 {
		return "Danh sách khoản nợ đã thay đổi. Bạn hỏi lại theo tên khoản vay nhé."
	}
	if len(rows) == 0 {
		return ""
	}
	debt := &rows[0]
	if len(rows) > 1 {
		debt = selectedDebt(rows, turns, viewDebt)
		if debt == nil {
			return debtChoices(rows, viewDebt)
		}
	}
	if debt.Kind == "card" && !rateOnly && len(turns) == 0 {
		return ""
	}
	paid := paymentsByDebt(d.Payments)[debt.ID]
	lines := []string{debt.Name + " · Dư gốc **" + vnd(debt.Balance) + "**", "Đã ghi trả: lãi " + vnd(paid.Interest) + " · phí " + vnd(paid.Fees)}
	if rate := debtRate(*debt); rate != "" {
		if rateOnly {
			lines = []string{debt.Name + " · " + rate}
		} else {
			lines = append(lines, rate)
		}
	} else if len(debt.Installments) > 0 {
		lines = append(lines, "Lịch trả không đều nên chưa thể quy đổi %/năm. Hợp đồng ghi lãi suất bao nhiêu?")
	}
	if debt.Balance > 0 && debt.RepaymentType == "interest_only" && debt.Minimum > 0 {
		lines = append(lines, "Lãi cố định: "+vnd(debt.Minimum)+"/tháng")
	} else if debt.Balance > 0 && debt.InterestExpected > 0 && debt.FixedPlan == nil && len(debt.Installments) == 0 {
		lines = append(lines, "Lãi dự kiến: "+vnd(debt.InterestExpected)+"/tháng")
	}
	if summary := planSummary(*debt, paid); summary != "" {
		lines = append(lines, summary)
	} else if rateOnly && debtRate(*debt) != "" {
		return strings.Join(lines, "\n")
	} else if debt.Balance <= 0 {
		lines = append(lines, "Đã hết dư gốc. Cần đối chiếu giấy tất toán để xác định lãi và phí cuối cùng.")
	} else if debt.Kind == "card" && !debt.InterestFree {
		lines = append(lines, "Cần lãi suất và sao kê thẻ để đối chiếu tiền lãi.")
	} else if !debt.InterestFree {
		if debt.RepaymentType == "interest_only" && debt.Minimum > 0 {
			lines = append(lines, "Bạn còn phải trả lãi mấy tháng nữa?")
		} else if debt.RepaymentType == "installment" {
			lines = append(lines, quotePrompt)
		} else {
			lines = append(lines, "Chưa đủ lịch trả để tính tổng lãi còn lại. Bạn có bảng trả nợ không?")
		}
	}
	return strings.Join(lines, "\n\n")
}

const feeInclusionPrompt = "đã nằm trong số tiền bạn vừa nêu hay phải trả thêm? Nhắn “đã gồm” hoặc “trả thêm”."
const feePrompt = "Để tách riêng lãi suất (%/năm), tổng phí và bảo hiểm trong các kỳ này là bao nhiêu? Nếu không có, bạn nói “không phí” nhé."
const quotePrompt = "Bạn còn mấy kỳ, trả cố định bao nhiêu mỗi kỳ và có phí hay bảo hiểm không?"
const countPrompt = "Để tính lãi suất (%/năm), bạn còn bao nhiêu kỳ phải trả, tính cả kỳ cuối?"
const mismatchPrompt = "Tổng tiền các kỳ chưa khớp dư gốc và phí. Bạn kiểm tra số kỳ còn lại, tiền kỳ cuối và tổng phí nhé?"

func planArgs(v finance.Debt, args map[string]any) map[string]any {
	a := maps.Clone(args)
	a["amount"], a["apr"] = v.Balance, v.APR
	if v.InterestFree {
		a["interestExpected"] = float64(0)
	}
	return a
}

func completePlan(v *finance.Debt, payments []finance.Payment, args map[string]any, today string) string {
	if v.Kind == "card" || v.RepaymentType != "installment" || v.DueDay < 1 || v.FixedPlan != nil || len(v.Installments) > 0 || v.Balance <= 0 || v.InterestExpected > 0 {
		return "Chưa thể bổ sung lịch này. Bạn muốn tính thử lãi suất trên dư gốc hiện tại không?"
	}
	var prior finance.PriorPaid
	first, _ := args["firstDueDate"].(string)
	for _, p := range payments {
		if p.DebtID != v.ID {
			continue
		}
		if args["replaceExpiredPlan"] != true {
			return "Khoản đã có thanh toán. Bạn muốn tính thử lãi suất cho các kỳ còn lại không?"
		}
		if p.Date > today || !p.BeforePeriod(first) {
			return "Lịch mới trùng kỳ đã ghi thanh toán. Bạn kiểm tra lại kỳ trả cũ và ngày bắt đầu lịch mới nhé."
		}
		prior.Add(p)
	}
	if v.Original-prior.Principal != v.Balance {
		return "Dư gốc chưa khớp với các lần thanh toán. Bạn kiểm tra lại sổ nhé."
	}
	if summary, question := installmentQuote(planArgs(*v, args)); question != "" {
		return strings.TrimSpace(summary + "\n" + question)
	}
	if first == "" {
		first = finance.FirstDueDate(today, v.DueDay)
	}
	if first < v.CreatedAt || finance.FirstDueDate(first, v.DueDay) != first {
		return "Ngày trả chưa khớp. Kỳ đầu còn lại đến hạn ngày nào?"
	}
	v.Minimum = args["fixedPayment"].(float64)
	last, ok := args["lastPayment"].(float64)
	if !ok {
		last = v.Minimum
	}
	count := args["remainingPayments"].(float64)
	fees, _ := args["includedFees"].(float64)
	periodic, _ := args["includedPeriodicFee"].(float64)
	v.FixedPlan = monthlyPlan(v.Balance, v.Minimum, count, last, fees, periodic)
	v.FixedPlan.FirstDueDate = first
	if prior != (finance.PriorPaid{}) {
		v.FixedPlan.PriorPaid = &prior
	}
	return ""
}

// Use only actual payment components, never the estimated rate or monthly minimum.
// Use the selected period for obligations and the actual payment date for cash.
// Only a contractual schedule can tell us what remains due for the period.
func paymentProgress(v finance.Debt, payment finance.Payment, paid []finance.Payment) string {
	period := payment.Period
	if period == "" {
		if v.FixedPlan == nil && len(v.Installments) == 0 {
			return ""
		}
		period = payment.Date[:7]
	}
	label := "Kỳ " + period[5:] + "/" + period[:4]
	if v.FixedPlan == nil && len(v.Installments) == 0 {
		return label
	}
	month, _ := time.Parse("2006-01", period)
	due := v.MonthlyDue(month, 0)
	var total, left float64
	for _, p := range paid {
		if p.DebtID == v.ID && (p.Period == period || p.Period == "" && strings.HasPrefix(p.Date, period)) {
			total += p.Principal + p.Interest + p.Fee
		}
	}
	if v.FixedPlan != nil {
		left = due - total
	} else {
		for _, row := range v.Installments {
			if strings.HasPrefix(row.Date, period) {
				left += finance.InstallmentRemaining(v, row, paid)
			}
		}
	}
	switch {
	case due == 0:
		return label + " · Ngoài lịch trả đã lưu"
	case total > due:
		return label + " · Vượt lịch " + vnd(total-due) + ", cần đối soát"
	case left > due-total:
		return label + " · Gốc, lãi hoặc phí lệch lịch, cần đối soát"
	case left > 0:
		return label + " · Còn " + vnd(left) + " theo lịch"
	default:
		return label + " · Đủ theo lịch"
	}
}

// An estimate is only a chat preview. The confirmed payment retains its basis
// in the ledger; neither an APR nor a monthly minimum proves a bank allocation.
func paymentEstimate(d finance.Data, args map[string]any, today string) (interest, fee float64, note string) {
	total, _ := args["totalPaid"].(float64)
	date, _ := args["date"].(string)
	if date == "" {
		date = today
	}
	if !validDraftDate(date) || date > today || total <= 0 || args["cardMethod"] != nil || args["settledLender"] != nil {
		return
	}
	period, _ := args["period"].(string)
	if period == "" {
		period = date[:7]
	}
	for _, debt := range currentDebts(d, today).Debts {
		if debt.ID != args["debtId"] || (debt.Kind != "bank" && debt.Kind != "installment") || debt.RepaymentType != "installment" ||
			debt.Balance <= 0 || date < debt.CreatedAt || debt.InterestFree {
			continue
		}
		for _, p := range d.Payments {
			if p.DebtID != debt.ID {
				continue
			}
			if p.Date == date && p.Principal+p.Interest+p.Fee == total {
				return
			}
			if len(debt.Installments) == 0 && (p.Date >= date || p.Period == period || p.Period == "" && strings.HasPrefix(p.Date, period)) {
				return
			}
		}
		if len(debt.Installments) > 0 {
			var due finance.Installment
			for _, row := range debt.Installments {
				if row.Date[:7] == period {
					if due.Date != "" {
						return
					}
					due = finance.InstallmentRemainingParts(debt, row, d.Payments)
				}
			}
			if due.Principal+due.Interest+due.Fee <= 0 || due.Principal > debt.Balance {
				return
			}
			interest, fee = due.Interest, due.Fee
			note = "Tạm chia theo lịch trả góp."
			if extra := total - due.Principal - interest - fee; extra > 0 {
				note += " Nếu bạn đồng ý, " + vnd(extra) + " trả dư sẽ tính vào gốc."
			}
		} else if debt.APR > 0 && debt.FixedPlan == nil && period == date[:7] && debt.InterestExpected == 0 &&
			(debt.Statement == nil || debt.Statement.AsOf < date) {
			interest = math.Round(debt.Balance * debt.APR / 1200)
			note = "Tạm tính một tháng lãi trên dư gốc theo " + strings.TrimPrefix(debtRate(debt), "Lãi suất: ") + ", giả định không có phí."
		}
		if total <= interest+fee || total-interest-fee > debt.Balance {
			return 0, 0, ""
		}
		return
	}
	return
}

func resolvePayment(debt finance.Debt, args map[string]any, p *finance.Payment) string {
	if plan := debt.FixedPlan; plan != nil && plan.PriorPaid != nil && p.BeforePeriod(plan.FirstDueDate) {
		return "Lịch mới của " + debt.Name + " bắt đầu ngày " + plan.FirstDueDate + ". Bạn trả trước cho kỳ tháng nào?"
	}
	total, reported := args["totalPaid"].(float64)
	knownPrincipal := args["principal"] != nil
	knownInterest := args["interest"] != nil || debt.InterestFree
	knownFee := args["fee"] != nil
	if p.CardMethod == "rollover" {
		if debt.Kind != "card" || p.Principal != 0 || p.Interest != 0 || p.Fee <= 0 || reported && total != p.Fee {
			return "Phí đáo thẻ chỉ gồm phí dịch vụ. Bạn đã trả bao nhiêu phí?"
		}
		if p.Period == "" {
			if len(p.Date) < 7 {
				return "Bạn trả phí ngày nào?"
			}
			p.Period = p.Date[:7]
		}
		return ""
	}
	if debt.InterestFree && p.Interest > 0 {
		return "Khoản " + debt.Name + " đang được ghi là không lãi. Bạn kiểm tra lại phần lãi và phí nhé."
	}
	// Principal and interest already explain the money: there was no fee to ask about.
	if knownPrincipal && knownInterest && !knownFee && p.Principal+p.Interest > 0 && (!reported || p.Principal+p.Interest == total) {
		knownFee = true
	}
	if reported {
		if total <= 0 || p.Principal+p.Interest+p.Fee > total {
			return "Tổng tiền trả không khớp. Bạn kiểm tra lại số tiền thực trả cho " + debt.Name + " nhé."
		}
		if !knownPrincipal && !knownInterest {
			ask := "bao nhiêu là tiền lãi"
			if !knownFee {
				ask += " và có phí không"
			}
			return "Trong " + vnd(total) + " trả " + debt.Name + ", " + ask + "? Cú sẽ tính phần gốc còn lại."
		}
		if !knownFee && !(debt.InterestFree && debt.Kind == "personal" && debt.RepaymentType == "flexible" && !knownPrincipal) {
			return "Trong " + vnd(total) + " trả " + debt.Name + ", có bao nhiêu tiền phí? Nếu không có, bạn nói “không phí” nhé."
		}
		if !knownPrincipal {
			p.Principal = total - p.Interest - p.Fee
		} else if !knownInterest {
			p.Interest = total - p.Principal - p.Fee
		}
		if p.Principal+p.Interest+p.Fee != total {
			return "Gốc, lãi và phí chưa khớp tổng " + vnd(total) + ". Bạn kiểm tra lại giúp Cú nhé."
		}
	} else if !knownPrincipal || !knownInterest || !knownFee {
		var missing []string
		if !knownPrincipal {
			missing = append(missing, "gốc")
		}
		if !knownInterest {
			missing = append(missing, "lãi")
		}
		if !knownFee {
			missing = append(missing, "phí")
		}
		return "Bạn cho Cú biết số tiền " + strings.Join(missing, ", ") + " trong lần trả " + debt.Name + " nhé?"
	}
	if p.Principal > debt.Balance {
		return debt.Name + " chỉ còn " + vnd(debt.Balance) + " tiền gốc. Bạn kiểm tra lại phần gốc nhé."
	}
	if p.Principal+p.Interest+p.Fee <= 0 {
		return "Bạn đã trả " + debt.Name + " bao nhiêu tiền?"
	}
	return ""
}

func debtRate(v finance.Debt) string {
	if v.APR > 0 {
		return strings.Replace(fmt.Sprintf("Lãi suất: %g%%/năm", v.APR), ".", ",", 1)
	}
	if v.InterestFree {
		return "Không tính lãi · 0%/năm"
	}
	if v.FixedPlan != nil {
		return annualRateText(v.FixedPlan)
	}
	if len(v.Installments) > 0 {
		if rate, ok := scheduleRate(v); ok {
			return strings.Replace(fmt.Sprintf("Lãi suất bình quân ≈ %.2f%%/năm · Theo dư gốc đầu kỳ", rate), ".", ",", 1)
		}
		return ""
	}
	monthly := v.InterestExpected
	if v.RepaymentType == "interest_only" && v.Minimum > 0 {
		monthly = v.Minimum
	}
	if monthly > 0 && v.Original > 0 && v.Kind != "card" {
		return strings.Replace(fmt.Sprintf("Lãi suất ≈ %.2f%%/năm trên gốc ban đầu", monthly*1200/v.Original), ".", ",", 1)
	}
	return ""
}
