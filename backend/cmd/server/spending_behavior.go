package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type budgetStatus struct {
	focused    bool
	ActiveDays int      `json:"netSpendingDays"`
	Projected  *float64 `json:"projectedMonthSpend"`
	Excess     *float64 `json:"projectedOverBy"`
	Daily      float64  `json:"dailyCategoryCap"`
	Shared     float64  `json:"remainingWithinParents"`
	Purchase   *float64 `json:"oneTimeFlexibleCap"`
	Category   string   `json:"category"`
	Limit      float64  `json:"monthlyLimit"`
	Remaining  float64  `json:"remaining"`
}

var dailyQuestion = regexp.MustCompile(`^(từ (giờ|hôm nay) đến cuối tháng,? )?((mỗi ngày|hôm nay|một ngày) (tôi |mình |em )?|(tôi |mình |em )?(mỗi ngày|hôm nay|một ngày) )(còn )?((nên |được |có thể )(chi|tiêu|xài)( thêm)?( tối đa)?|(chi|tiêu|xài) (được( thêm)?( tối đa)?|tối đa)) bao nhiêu( tiền)?( là hợp lý)?$`)

const cutPrompt = "Bạn muốn xem khoản chi nào có thể giảm không?"

var cutQuestion = regexp.MustCompile(`^(mình |tôi )?(nên |có thể )?(giảm|cắt giảm|bớt) (khoản|nhóm)( chi| chi tiêu)? nào( trước)?$`)

type flexibleRepeat struct {
	Category string  `json:"category"`
	Count    int     `json:"count"`
	Total    float64 `json:"net30d"`
}

func spendingHistoryView(d finance.Data, now time.Time, args map[string]any) (aiProposal, bool) {
	if args["view"] == "pace" {
		key := ""
		if len(args) > 1 {
			var ok bool
			key, ok = budgetFocus(map[string]any{"category": args["category"]})
			if len(args) != 2 || !ok {
				return aiProposal{}, false
			}
		}
		out := mcpFinanceOutputAt(d, "analyze_spending_behavior", now.In(spendZone), key).(map[string]any)
		card := financeCard{Version: 1, Type: "budgets", Currency: "VND", Date: out["asOf"].(string), Title: "Nhịp chi tháng này", Status: "Còn lại theo hạn mức", Detail: "Không cộng hạn mức cha và con. Đây không phải số dư. Dự báo giả định bạn giữ nguyên nhịp chi ròng."}
		if key == "" {
			card.More = out["moreBudgets"].(int)
		} else if out["purchaseAdvice"].(map[string]any)["sharedOnly"] == true {
			card.Detail = spendLabel(key) + " chưa có hạn mức riêng. Số liệu và dự báo dưới đây tính cho cả nhóm dùng chung. " + card.Detail
		}
		for _, b := range out["recurringCategoryBudgets"].([]budgetStatus) {
			if key != "" && !b.focused {
				continue
			}
			detail := "Chi ròng " + vnd(b.Limit-b.Remaining) + " / " + vnd(b.Limit)
			left := min(b.Remaining, b.Shared)
			switch {
			case b.Remaining < 0:
				detail += " · Đã vượt " + vnd(-b.Remaining)
			case b.Remaining == 0:
				detail += " · Đã hết hạn mức"
			case b.Shared < b.Remaining:
				detail += " · Giới hạn bởi nhóm chung"
			}
			if left > 0 {
				detail += " · Chia đều hạn mức còn " + vnd(b.Daily) + "/ngày"
			}
			if b.Projected == nil {
				detail += " · Chưa dự báo"
			} else if *b.Excess > 0 {
				detail += " · Dự kiến cuối tháng vượt " + vnd(*b.Excess)
			} else {
				detail += " · Dự kiến cuối tháng " + vnd(*b.Projected)
			}
			card.Rows = append(card.Rows, cardRow{b.Category, left, detail})
		}
		if len(card.Rows) == 0 {
			return aiProposal{Message: "Chưa thấy hạn mức phù hợp để so sánh. Bạn muốn đặt ngân sách cho nhóm nào?"}, true
		}
		return reportReply(card), true
	}
	if len(args) == 1 {
		switch args["view"] {
		case "recorded":
			return reportReply(reportCard("analyze_spending_behavior", map[string]any{"asOf": now.In(spendZone).Format(time.DateOnly)}, d)), true
		case "repeated":
			return cutReply(d, now), true
		}
	}
	return aiProposal{}, false
}

func cutReply(d finance.Data, now time.Time) aiProposal {
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now.In(spendZone)).(map[string]any)
	rows := r["repeatedFlexible30d"].([]flexibleRepeat)
	if len(rows) == 0 {
		return aiProposal{Message: "Trong 30 ngày qua, Cú chưa thấy nhóm chi linh hoạt nào lặp lại. Khoản nào bạn có thể hoãn mà không ảnh hưởng sinh hoạt?"}
	}
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: r["asOf"].(string), Title: "Khoản có thể cân nhắc giảm", Status: "30 ngày qua"}
	for _, row := range rows {
		c.Rows = append(c.Rows, cardRow{row.Category, row.Total, fmt.Sprintf("%d lần, đã trừ hoàn tiền", row.Count)})
	}
	first := rows[0]
	c.Detail = fmt.Sprintf("Nếu lần tới bạn bỏ qua một khoản %s tương tự, ước tính bớt chi khoảng %s theo mức trung bình. Đây là tiền có thể tránh chi trong tương lai, chưa phải số dư.", first.Category, vnd(math.Floor(first.Total/float64(first.Count))))
	return reportReply(c)
}

var irregularQuestion = regexp.MustCompile(`^((lập|gợi ý) (giúp (tôi|mình) )?ngân sách (cho (người có )?thu nhập (thất thường|không ổn định|không đều)|theo tháng thu (nhập )?thấp nhất)|(thu nhập|lương) (thất thường|không ổn định|không đều),? (mình |tôi )?(nên )?lập ngân sách (thế nào|ra sao))$`)

const trialTitle = "Mức thu tham chiếu mỗi tháng"

var trialIncome = regexp.MustCompile(`^(?:nhầm,? |đính chính,? |nếu |giả sử |tính thử )(?:thu nhập |lương )?tháng (trước|0?[1-9]|1[012])(?:/([0-9]{4}))? (?:(?:mình |tôi )?(?:thu được |thu |kiếm được |có thu nhập )|là |chỉ )?(.+?)(?: thì sao)?$`)
var trialMonthRow = regexp.MustCompile(`(?m)^- (([01][0-9])/([0-9]{4})):`)

var trialEssentials = regexp.MustCompile(`^(nhầm,? |đính chính,? |nếu )?(chi |chi phí |sinh hoạt )?thiết yếu (là |còn |thành )?(.+?)( thì sao)?$`)
var trialSaving = regexp.MustCompile(`^(nếu |vậy )?(tiết kiệm|để dành) thêm (100|[1-9]?[0-9]) ?%( thu nhập)?( thì sao)?$`)

var trialFixedSaving = regexp.MustCompile(`^(?:nếu |thử )(?:tiết kiệm|để dành) thêm (.+?)(?: mỗi tháng)?(?: thì sao)?$`)

const essentialPrompt = "Mỗi tháng bạn cần bao nhiêu cho sinh hoạt thiết yếu ngoài các khoản đã lên lịch?"

var missingIncomePrompt = regexp.MustCompile(`Tháng ([01][0-9]/[0-9]{4}) chưa có khoản thu trong sổ[.] Bạn không có thu nhập tháng đó hay còn khoản chưa ghi[?]$`)

// Only consecutive replies to this plan can supply temporary assumptions.
func irregularAnswers(messages []aiMessage) map[string]float64 {
	answers := map[string]float64{}
	for i := len(messages) - 1; i >= 2; i -= 2 {
		prompt := messages[i-1].Content
		answer := normalizedQuestion(messages[i].Content)
		key := ""
		if m := trialIncome.FindStringSubmatch(answer); m != nil && strings.HasPrefix(prompt, trialTitle+":") {
			// Resolve against the displayed plan, including across New Year.
			rows := trialMonthRow.FindAllStringSubmatch(prompt, -1)
			if len(rows) != 3 {
				break
			}
			for i, row := range rows {
				if (m[1] == "trước" && i == 2 || m[1] == row[2] || m[1] == strings.TrimPrefix(row[2], "0")) && (m[2] == "" || m[2] == row[3]) {
					key = row[1]
				}
			}
			if key == "" {
				break
			}
			answer = m[3]
			if answer == "không có thu nhập" || answer == "không có khoản thu nào" {
				answer = "0 triệu"
			}
		} else if m := minimumPrompt.FindString(prompt); m != "" && strings.HasPrefix(prompt, trialTitle+":") && !strings.ContainsAny(messages[i].Content, "?？") {
			key = m
		} else if strings.HasPrefix(prompt, trialTitle+":") {
			_, pctSet := answers["extraPercent"]
			_, amountSet := answers["extraAmount"]
			if m := trialSaving.FindStringSubmatch(answer); m != nil {
				if !pctSet && !amountSet {
					pct, _ := strconv.Atoi(m[3])
					answers["extraPercent"] = float64(pct)
				}
				continue
			}
			if m := trialFixedSaving.FindStringSubmatch(answer); m != nil {
				n, ok := chatVND(m[1], false)
				if !ok {
					break
				}
				if !pctSet && !amountSet {
					answers["extraAmount"] = n
				}
				continue
			}
			m := trialEssentials.FindStringSubmatch(answer)
			if m == nil {
				break
			}
			key, answer = "essentials", m[4]
		} else if m := missingIncomePrompt.FindStringSubmatch(prompt); m != nil {
			key = m[1]
			switch answer {
			case "tháng đó không có thu nhập", "không có thu nhập", "tháng đó không có khoản thu nào", "không có thu nhập tháng đó", "0", "0 đồng":
				answer = "0 triệu"
			}
		} else if strings.HasSuffix(prompt, essentialPrompt) {
			key = "essentials"
		} else {
			break
		}
		if !strings.HasPrefix(prompt, trialTitle+":") && strings.ContainsAny(messages[i].Content, "?？") {
			break
		}
		n, ok := chatVND(answer, true)
		if !ok {
			break
		}
		if _, seen := answers[key]; !seen {
			answers[key] = n
		}
	}
	return answers
}

// Replay three incomes in order, not as an average.
type incomeReplay struct {
	Opening float64    `json:"minimumOpening"`
	EndNet  float64    `json:"netWithoutOpening"`
	Peak    int        `json:"peakShortfallMonth,omitempty"`
	Closing [3]float64 `json:"cumulativeNetByMonth"`
	TopUp   float64    `json:"minimumMonthlyTopUp"`
}

func replayIncome(months map[string]float64, first time.Time, monthly float64, scheduled [3]float64, percent float64) incomeReplay {
	var result incomeReplay
	for i := 1; i <= 3; i++ {
		income := months[first.AddDate(0, i-4, 0).Format("2006-01")]
		result.EndNet += income - monthly - scheduled[i-1] - math.Ceil(income*percent/100)
		result.Closing[i-1] = result.EndNet
		result.TopUp = max(result.TopUp, math.Ceil(-result.EndNet/float64(i)))
		if -result.EndNet > result.Opening {
			result.Opening = -result.EndNet
			result.Peak = i
		}
	}
	return result
}

func irregularTool(d finance.Data, now time.Time, args map[string]any) (aiProposal, bool) {
	if args["irregularIncome"] != true {
		return aiProposal{}, false
	}
	first := now.In(spendZone)
	first = first.AddDate(0, 0, 1-first.Day())
	answers := map[string]float64{}
	for key, raw := range args {
		if key == "irregularIncome" {
			continue
		}
		if key == "cardMinimums" {
			minimums, ok := trialMinimums(d, now, raw, 2)
			if !ok {
				return aiProposal{}, false
			}
			maps.Copy(answers, minimums)
			continue
		}
		n, ok := raw.(float64)
		if !ok || n < 0 || n > 9e15 || math.Trunc(n) != n {
			return aiProposal{}, false
		}
		switch key {
		case "incomeLastMonth", "incomeTwoMonthsAgo", "incomeThreeMonthsAgo":
			offset := map[string]int{"incomeLastMonth": -1, "incomeTwoMonthsAgo": -2, "incomeThreeMonthsAgo": -3}[key]
			answers[first.AddDate(0, offset, 0).Format("01/2006")] = n
		case "trialEssentials":
			answers["essentials"] = n
		case "extraSaving":
			answers["extraAmount"] = n
		case "extraSavingPercent":
			if n > 100 || args["extraSaving"] != nil {
				return aiProposal{}, false
			}
			answers["extraPercent"] = n
		default:
			return aiProposal{}, false
		}
	}
	return irregularReply(d, now, answers), true
}

func irregularReply(d finance.Data, now time.Time, answers map[string]float64) aiProposal {
	now = now.In(spendZone)
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)
	months := r["recordedIncomeByMonth"].(map[string]float64)
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: r["asOf"].(string), Title: "Thu nhập 3 tháng đã kết thúc", Status: "Kịch bản thu nhập thấp"}
	first := now.AddDate(0, 0, 1-now.Day())
	missing := ""
	low := math.Inf(1)
	for i := 3; i >= 1; i-- {
		m := first.AddDate(0, -i, 0)
		total := months[m.Format("2006-01")]
		label, detail := m.Format("01/2006"), ""
		if n, ok := answers[label]; ok {
			total, detail = n, "Theo câu trả lời, chỉ dùng để tính thử"
			months[m.Format("2006-01")] = n
		} else if total == 0 {
			if missing == "" {
				missing = label
			}
			continue
		}
		low = min(low, total)
		c.Rows = append(c.Rows, cardRow{label, total, detail})
	}
	room := r["cashRoom"].(cashRoom)
	essentials, provided := answers["essentials"]
	if !provided {
		essentials = d.Preferences.Essentials
	}
	switch {
	case missing != "":
		c.Detail = "Tháng " + missing + " chưa có khoản thu trong sổ. Bạn không có thu nhập tháng đó hay còn khoản chưa ghi?"
	case room.Incomplete:
		c.Detail = room.question
	case essentials == 0 && !provided && !d.Preferences.PlanConfigured:
		c.Detail = essentialPrompt
	default:
		c.Title = trialTitle
		c.Amount = &low
		base := r["monthlyBaseExcludingEssentials"].(float64) - d.Preferences.Reserve + d.Preferences.ReserveFor(low)
		net := low - essentials - base
		c.Rows = append(c.Rows, cardRow{"Chi thiết yếu", essentials, ""}, cardRow{"Dự phòng, trả nợ và phường", base, ""})
		bills := r["unpaidCashPlansThroughMonthEnd"].(float64)
		if room.PaidBills > 0 {
			c.Rows = append(c.Rows, cardRow{"Hóa đơn đã trả", room.PaidBills, "Thực trả tháng này sau hoàn tiền"})
		}
		if bills > 0 {
			c.Rows = append(c.Rows, cardRow{"Hóa đơn chưa trả", bills, "Gồm cả kế hoạch chi quá hạn"})
		}
		if room.GoalPlan > 0 {
			c.Rows = append(c.Rows, cardRow{"Góp theo mục tiêu", room.GoalPlan, "Tiến độ tháng này"})
		}
		net -= bills + room.PaidBills + room.GoalPlan
		extra, fixed := answers["extraAmount"]
		pct, percent := answers["extraPercent"]
		note := "Mức cố định ngoài dự phòng và mục tiêu"
		if percent {
			extra = math.Ceil(low * pct / 100)
			note = fmt.Sprintf("%.0f%% mức thu tham chiếu, ngoài dự phòng và mục tiêu", pct)
		}
		advice := ""
		if fixed || percent {
			c.Rows = append(c.Rows, cardRow{"Tiết kiệm thêm", extra, note})
			if extra > net {
				if net < 0 {
					advice = " Tạm dừng tiết kiệm thêm vẫn thiếu " + vnd(-net) + ". Ưu tiên sinh hoạt thiết yếu và khoản đến hạn."
				} else {
					advice = " Để không vượt kế hoạch, giảm phần tiết kiệm thêm xuống tối đa " + vnd(net) + "."
				}
			}
			net -= extra
		}
		costs := r["replayCostsByMonth"].([3]float64)
		reserves := r["replayReservesByMonth"].([3]float64)
		for i := range costs {
			// A clarified income replaces the initial estimate for that month only.
			costs[i] += d.Preferences.ReserveFor(months[first.AddDate(0, i-3, 0).Format("2006-01")]) - reserves[i]
		}
		question := r["replayQuestion"].(string)
		if question != "" && len(answers) > 0 {
			before := r["debtByMonth"].([3]float64)
			var debt [3]float64
			debt, question = replayDebt(d, first, c.Date, before[0], answers)
			for i := range costs {
				costs[i] += debt[i] - before[i]
			}
		}
		replay := replayIncome(months, first, essentials+answers["extraAmount"], costs, pct)
		if question == "" && (net < 0 || replay.Opening > 0) {
			if replay.Opening > 0 {
				peak := first.AddDate(0, replay.Peak-1, 0).Format("01/2006")
				c.Rows = append(c.Rows, cardRow{"Cần có từ đầu kỳ", replay.Opening, fmt.Sprintf("Hụt nhiều nhất cuối tháng thứ %d (%s), tính riêng với kịch bản tháng thu thấp", replay.Peak, peak)})
				for i, net := range replay.Closing {
					if net < 0 {
						if i+1 < replay.Peak {
							advice += " Nếu chưa có quỹ đệm, cuối tháng " + first.AddDate(0, i, 0).Format("01/2006") + " đã thiếu " + vnd(-net) + "."
						}
						break
					}
				}
				if replay.TopUp < replay.Opening {
					advice += " Thay cho quỹ đầu kỳ, có thể bù đều " + vnd(replay.TopUp) + " vào đầu mỗi tháng trong 3 tháng."
				}
			} else {
				advice += " Nếu các tháng thu cao đến trước, giữ lại phần dư để bù tháng thấp."
			}
			advice += " Giả sử thu nhập lặp lại đúng thứ tự 3 tháng trên, nhận đầu tháng. Tính hóa đơn theo tháng đến hạn và góp mục tiêu theo số ngày, đóng phường và trả nợ theo lịch."
			if replay.EndNet < 0 {
				advice += " Sau 3 tháng, tổng chi theo kế hoạch vượt thu " + vnd(-replay.EndNet) + ". Cần giảm chi hoặc tăng thu để không phải rút quỹ liên tục."
			}
		}
		if net < 0 {
			c.Rows = append(c.Rows, cardRow{"Thiếu theo kế hoạch", -net, ""})
		} else {
			c.Rows = append(c.Rows, cardRow{"Còn trước các khoản khác", net, ""})
		}
		c.Detail = "Lấy tháng thu thấp nhất, trừ sinh hoạt thiết yếu, dự phòng, mức trả nợ theo kế hoạch và đóng phường. Đã tính hóa đơn đã trả trong tháng, phần còn đến hạn và tiến độ mục tiêu có hạn tháng này. Chưa tính chi ngoài kế hoạch. Đây không phải số tiền có thể tiêu ngay." + advice
		if len(answers) > 0 {
			c.Detail += " Chỉ tính thử, chưa thay đổi sổ hoặc ngân sách."
		}
		if question != "" {
			c.Detail += " Chưa đủ dữ liệu tính quỹ đệm 3 tháng. " + question
		}
	}
	return reportReply(c)
}

const paceCashPrompt = "Để tính thử, bạn đang có tổng cộng bao nhiêu trong ví và tài khoản? Cú chưa lưu số dư khi bạn chỉ gửi con số."
const dailyIncomePrompt = "Thu nhập dự kiến mỗi tháng của bạn là bao nhiêu để Cú tính mức chi linh hoạt?"
const dailyLivingPrompt = "Cả tháng này bạn cần bao nhiêu cho sinh hoạt thiết yếu, gồm cả phần đã chi, ngoài các khoản trong lịch trả?"

func dailyAnswers(messages []aiMessage) (income, living, cash *float64) {
	for i := len(messages) - 1; i >= 2; i -= 2 {
		prompt, answer := messages[i-1], messages[i]
		if prompt.Role != "assistant" || answer.Role != "user" || strings.ContainsAny(answer.Content, "?？") {
			break
		}
		amount, ok := chatVND(normalizedQuestion(answer.Content), true)
		if !ok {
			break
		}
		if strings.HasSuffix(prompt.Content, paceCashPrompt) {
			cash = &amount
			break
		}
		if strings.HasSuffix(prompt.Content, dailyIncomePrompt) && income == nil {
			income = &amount
			continue
		}
		if !strings.HasSuffix(prompt.Content, dailyLivingPrompt) || living != nil || income != nil {
			break
		}
		living = &amount
	}
	return
}

func (room cashRoom) flexibleCash() float64 {
	return max(0, *room.Left-room.StatementExtra-room.GoalPlan)
}

func (room cashRoom) cashOnlyDaily(days int) float64 {
	return math.Floor(room.flexibleCash() / float64(days))
}

func dailyReply(d finance.Data, now time.Time) aiProposal {
	return dailyEstimate(d, now, false, false)
}

const dailyBillPrompt = "Còn khoản nào phải trả đến cuối tháng mà chưa ghi và chưa tính trong sinh hoạt? Bạn gửi tổng tiền, hoặc 0 nếu không còn."
const outsideBillsNotice = "Khoản phải trả ngoài sổ có thể làm mức chi thực tế thấp hơn. "

func dailyEstimate(d finance.Data, now time.Time, zeroIncome, zeroLiving bool) aiProposal {
	return dailyBillEstimate(d, now, zeroIncome, zeroLiving, nil)
}

func dailyBillEstimate(d finance.Data, now time.Time, zeroIncome, zeroLiving bool, bill *float64) aiProposal {
	if bill != nil {
		trial, _, _, valid := spendingAssumptions(d, now, map[string]any{"unlistedBills": []any{*bill}})
		if !valid {
			return aiProposal{Message: dailyBillPrompt}
		}
		d = trial
	}
	if d.Preferences.PlanConfigured {
		zeroIncome = zeroIncome || d.Preferences.MonthlyIncome == 0
		zeroLiving = zeroLiving || d.Preferences.Essentials == 0
	}
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now.In(spendZone)).(map[string]any)
	room := r["cashRoom"].(cashRoom)
	if room.Cash == nil {
		return aiProposal{Message: paceCashPrompt}
	}
	if room.Incomplete {
		return aiProposal{Message: room.question}
	}
	if room.StatementCheck {
		return aiProposal{Message: "Số dư thẻ và sao kê chưa khớp. Bạn kiểm tra lại số tiền còn phải trả trên sao kê nhé."}
	}
	if question := r["nextMonthPaymentQuestion"].(string); question != "" {
		return aiProposal{Message: question}
	}
	daily := r["dailyLimitAfterDatedGoals"].(*float64)
	if zeroIncome {
		limit := room.cashOnlyDaily(r["daysLeft"].(int))
		daily = &limit
	} else if daily == nil {
		return aiProposal{Message: dailyIncomePrompt}
	}
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: r["asOf"].(string), Title: "Chi linh hoạt mỗi ngày · Tạm tính", Status: "Đến cuối tháng", Detail: fmt.Sprintf("Chia đều cho %d ngày, kể cả hôm nay. Chỉ tính tiền đã có, giữ dự phòng và chi thiết yếu theo sổ.", r["daysLeft"])}
	if recommended := r["recommendedDailyLimit"].(*float64); recommended != nil {
		daily = recommended
	} else if full := r["dailyLimitAfterStatementsAndGoals"].(*float64); full != nil {
		daily = full
	}
	if bills := r["unpaidCashPlansThroughMonthEnd"].(float64); bills > 0 {
		c.Rows = append(c.Rows, cardRow{"Hóa đơn chưa trả", bills, "Đã trừ đến cuối tháng, gồm cả khoản quá hạn"})
	}
	if room.StatementExtra > 0 {
		c.Rows = append(c.Rows, cardRow{"Trả thêm để hết sao kê", room.StatementExtra, "Đã trừ khi tính mức chi"})
	}
	if room.GoalPlan > 0 {
		c.Rows = append(c.Rows, cardRow{"Cần góp cho mục tiêu", room.GoalPlan, "Đã tính đến cuối tháng"})
	}
	earlyDue := r["nextMonthDueWithinWeek"].(float64)
	if earlyDue > 0 {
		c.Rows = append(c.Rows, earlyPaymentRow(earlyDue, room.EarlyEstimated))
	}
	short := *room.FullPlanGap
	switch {
	case short > 0:
		c.Rows = append(c.Rows, cardRow{"Tổng tiền còn thiếu", short, "Để giữ đủ các khoản dự trù"})
		c.Detail += " Ưu tiên chi thiết yếu và khoản đến hạn. Tạm hoãn mua sắm chưa cần."
		if room.StatementExtra > 0 {
			c.Detail += " Chỉ trả tối thiểu có thể phát sinh lãi."
		}
	case !zeroIncome && *r["savingsPlanGap"].(*float64) > 0:
		c.Rows = append(c.Rows, cardRow{"Vượt ngân sách còn lại", *r["savingsPlanGap"].(*float64), "Đủ tiền hiện có nhưng vượt kế hoạch tháng"})
	case *daily == 0:
		c.Detail += " Với số dư và kế hoạch hiện tại, nên tạm hoãn chi linh hoạt."
	}
	if zeroIncome {
		c.Title = "Tạm tính mỗi ngày từ số tiền hiện có"
		c.Detail += " Tháng này không có thu nhập. Đây là giới hạn đến cuối tháng, không phải mức chi bền vững."
	}
	if *daily > 0 && d.Preferences.Essentials <= 0 && !zeroLiving {
		c.Title = "Tạm tính mỗi ngày, chưa trừ sinh hoạt còn lại"
		c.Detail = fmt.Sprintf("Chia đều tiền hiện có sau các khoản đã biết cho %d ngày, kể cả hôm nay. Đây chưa phải mức chi an toàn.", r["daysLeft"])
		if room.overdueGoals+room.undated > 0 {
			c.Detail += " Chưa tính mục tiêu quá hạn hoặc chưa có hạn."
		}
		c.Detail += " " + dailyLivingPrompt
	} else if room.overdueGoals+room.undated > 0 {
		c.Detail += " Chưa tính mục tiêu quá hạn hoặc chưa có hạn. Bạn muốn đặt hạn nào cho các mục tiêu này?"
	}
	if *daily == 0 && room.overdueGoals+room.undated == 0 {
		c.Detail += " " + cutPrompt
	}
	if bill != nil {
		if *bill > 0 {
			c.Detail += " Đã tính thêm " + vnd(*bill) + " ngoài sổ vào dự trù, chưa ghi giao dịch."
		}
		caps := r["purchaseAdvice"].(map[string]any)
		total := caps["overallCapIfStatementsPaid"].(*float64)
		if total == nil {
			total = caps["overallCap"].(*float64)
		}
		if total == nil && zeroIncome {
			cash := room.flexibleCash()
			total = &cash
		}
		if total != nil {
			c.Rows = append(c.Rows, cardRow{"Còn linh hoạt đến cuối tháng", *total, "Tổng trước khi chia theo ngày"})
		}
	} else if *daily > 0 && (d.Preferences.Essentials > 0 || zeroLiving) && room.overdueGoals+room.undated == 0 {
		c.Detail += " " + dailyBillPrompt
	} else {
		c.Detail = outsideBillsNotice + c.Detail
	}
	c.Amount = daily
	return reportReply(c)
}

func budgetPaceReply(d finance.Data, key string, now time.Time) aiProposal {
	return paceEstimate(d, key, now, false, false)
}

func paceEstimate(d finance.Data, key string, now time.Time, zeroIncome, zeroLiving bool) aiProposal {
	if d.Preferences.PlanConfigured {
		zeroIncome = zeroIncome || d.Preferences.MonthlyIncome == 0
		zeroLiving = zeroLiving || d.Preferences.Essentials == 0
	}
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, key).(map[string]any)
	rows := r["recurringCategoryBudgets"].([]budgetStatus)
	if len(rows) == 0 || budgetKey(rows[0].Category) != key {
		return aiProposal{Message: "Hạn mức đã thay đổi. Bạn muốn xem nhóm nào?"}
	}
	b := rows[0]
	card := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: r["asOf"].(string), Category: b.Category, Title: "Cân đối " + b.Category, Status: "Từ hôm nay đến cuối tháng", Rows: []cardRow{
		{"Còn theo hạn mức chung", b.Shared, "Đã xét cả nhóm cha"},
		{"Trần mỗi ngày", b.Daily, fmt.Sprintf("Chia đều cho %d ngày, kể cả hôm nay", r["daysLeft"])},
	}}
	if b.Remaining < 0 {
		card.Rows = append(card.Rows, cardRow{"Đã vượt", -b.Remaining, ""})
	} else if b.Excess != nil && *b.Excess > 0 {
		card.Rows = append(card.Rows, cardRow{"Có thể vượt", *b.Excess, "Nếu giữ nhịp chi hiện tại"})
	}
	room := r["cashRoom"].(cashRoom)
	switch {
	case room.StatementCheck:
		card.Detail = "Cần đối chiếu sao kê trước khi tính tiền có thể chi."
	case room.Incomplete:
		card.Detail = room.question
	case room.Cash == nil:
		card.Detail = "Hạn mức không phải số dư. " + paceCashPrompt
	case r["nextMonthPaymentQuestion"] != "":
		card.Detail = r["nextMonthPaymentQuestion"].(string)
	case b.Purchase == nil && !zeroIncome:
		card.Detail = dailyIncomePrompt
	default:
		daily := b.Daily
		if zeroIncome {
			daily = min(daily, room.cashOnlyDaily(r["daysLeft"].(int)))
			card.Detail = "Tháng này không có thu nhập. Chỉ tính theo tiền hiện có đến cuối tháng. "
		} else {
			daily = min(daily, *r["dailyLimitAfterDatedGoals"].(*float64))
		}
		if full := r["dailyLimitAfterStatementsAndGoals"].(*float64); full != nil {
			daily = min(daily, *full)
			card.Detail = "Đã tính phương án trả hết sao kê tháng này. "
		}
		if due := r["nextMonthDueWithinWeek"].(float64); due > 0 {
			card.Detail += "Đã giữ " + vnd(due) + " cho các khoản đầu tháng trong 7 ngày tới. "
		}
		if daily > 0 && d.Preferences.Essentials <= 0 && !zeroLiving {
			card.Rows = append(card.Rows, cardRow{"Tạm tính mỗi ngày", daily, "Chưa trừ sinh hoạt còn lại"})
			card.Detail += outsideBillsNotice + "Đây chưa phải mức chi an toàn. " + dailyLivingPrompt
		} else {
			card.Rows = append(card.Rows, cardRow{"Chi linh hoạt mỗi ngày · Tạm tính", daily, "Giữ dự phòng và tiến độ tiết kiệm"})
			card.Detail += outsideBillsNotice + "Đây là phần dùng chung với các khoản linh hoạt khác. Ưu tiên hoãn khoản chưa cần, giữ chi thiết yếu."
		}
	}
	return reportReply(card)
}

const unlistedGuardQuestion = "Từ nay đến cuối tháng, bạn còn khoản nhà, hóa đơn hoặc nợ nào chưa ghi và chưa tính trong sinh hoạt không? Nếu có, tổng bao nhiêu; nếu không có hoặc chưa rõ, bạn cứ nói Cú nhé."

// Carry only the current month's bills between two revision-checked simulations.
func carryCurrentBills(tool string, params, scenario map[string]any, trial map[string]float64, bills []float64) bool {
	if tool == "suggest_spending_budget" && !(params["view"] == "extraDebt" && trial != nil) {
		rows, ok := scenario["unlistedBills"].([]any)
		if !ok || rows == nil {
			return false
		}
		params["unlistedBills"] = rows
		return true
	}
	total, known := trial[planUnlisted]
	if !known || total < 0 {
		return false
	}
	rows := make([]any, 0, len(bills))
	var sum float64
	for _, bill := range bills {
		rows = append(rows, bill)
		sum += bill
	}
	if sum != total {
		rows = []any{total}
	}
	params["unlistedBills"] = rows
	return true
}

// Verify the whole sentence, including exceptions and question punctuation.
var uncertainBills = regexp.MustCompile(`(?i)(chưa (rõ|biết|chắc|nhớ)|không (rõ|biết|chắc|nhớ)|ngoại trừ|trừ (tiền|khoản|hóa đơn))`)

var billSentences = regexp.MustCompile(`[^.!?。！？\n]+[.!?。！？]*`)

func billStatement(last, quote string) bool {
	quote = strings.TrimRight(strings.TrimSpace(quote), ".!。！")
	if quote == "" || strings.ContainsAny(quote, "?？") || uncertainBills.MatchString(quote) {
		return false
	}
	for _, sentence := range billSentences.FindAllString(last, -1) {
		if strings.TrimSpace(strings.TrimRight(sentence, ".!。！")) == quote {
			return true
		}
	}
	return false
}

// A model-generated empty array is not evidence of zero obligations.
// Only the current user turn can override an existing scenario.
func checkBillEvidence(params map[string]any, last string) {
	for _, key := range []string{"unlistedBills", "futureUnlistedBills"} {
		quote, _ := params[key+"Evidence"].(string)
		delete(params, key+"Evidence")
		rows, ok := params[key].([]any)
		if !ok || slices.ContainsFunc(rows, func(v any) bool { return v != float64(0) }) {
			continue
		}
		if !billStatement(last, quote) {
			// Clear stale assumptions when merging a correction into an earlier trial.
			if params["continueScenario"] == true || params["continueTrial"] == true {
				params[key] = nil
			} else {
				delete(params, key)
			}
		}
	}
}

// spendingAssumptions keeps explicitly supplied, unrecorded amounts in a copy.
// An absent list means unknown; an empty list means the user confirmed none.
func spendingAssumptions(d finance.Data, now time.Time, args map[string]any) (finance.Data, map[string]any, bool, bool) {
	clean := maps.Clone(args)
	raw, supplied := clean["unlistedBills"]
	delete(clean, "unlistedBills")
	if !supplied || raw == nil {
		return d, clean, false, true
	}
	items, ok := raw.([]any)
	if !ok || len(items) > 50 {
		return d, nil, false, false
	}
	var total float64
	for _, v := range items {
		n, ok := v.(float64)
		if !ok || n < 0 || n != math.Trunc(n) || n > 9e15-total {
			return d, nil, false, false
		}
		total += n
	}
	if total > 0 {
		d.CashPlans = append(slices.Clone(d.CashPlans), finance.CashPlan{ID: "trial-unlisted", Title: "Khoản cần giữ lại", Direction: "out", Amount: total, DueDate: now.In(spendZone).Format(time.DateOnly), Status: "planned"})
	}
	return d, clean, true, true
}

func multiPeriodSpending(args map[string]any, now time.Time) bool {
	local := now.In(spendZone)
	return args["irregularIncome"] != nil || args["emergencyMonths"] != nil || args["jobLoss"] != nil ||
		args["salaryDelayDays"] != nil && local.AddDate(0, 0, 7).Month() != local.Month()
}

func futureObligationsQuestion(args map[string]any, now time.Time) string {
	if args["salaryDelayDays"] != nil && args["irregularIncome"] == nil && args["emergencyMonths"] == nil && args["jobLoss"] == nil {
		local := now.In(spendZone)
		return "Từ đầu tháng tới đến " + local.AddDate(0, 0, 7).Format("02/01/2006") + ", bạn còn khoản phải trả nào chưa ghi và chưa tính trong sinh hoạt không? Cho Cú số tiền và ngày đến hạn từng khoản; nếu không có hoặc chưa rõ, bạn cứ nói nhé."
	}
	return "Trong thời gian tính thử, bạn còn khoản phải trả nào chưa ghi và chưa tính trong sinh hoạt không? Cho Cú số tiền và ngày đến hạn từng khoản; nếu không có hoặc chưa rõ, bạn cứ nói nhé."
}

// Future costs need actual dates; no cost is implicitly repeated across months.
func futureSpendingAssumptions(d finance.Data, now time.Time, args map[string]any) (finance.Data, map[string]any, bool, bool) {
	clean := maps.Clone(args)
	raw, supplied := clean["futureUnlistedBills"]
	delete(clean, "futureUnlistedBills")
	if !supplied || raw == nil {
		return d, clean, false, true
	}
	items, ok := raw.([]any)
	if !ok || len(items) > 50 {
		return d, nil, false, false
	}
	local := now.In(spendZone)
	firstNext := time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, spendZone)
	end := firstNext.AddDate(1, 0, 0)
	var total float64
	plans := slices.Clone(d.CashPlans)
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok || len(row) != 2 {
			return d, nil, false, false
		}
		amount, ok := row["amount"].(float64)
		date, dateOK := row["dueDate"].(string)
		due, err := time.ParseInLocation(time.DateOnly, date, spendZone)
		if !ok || !dateOK || err != nil || due.Before(firstNext) || !due.Before(end) || amount <= 0 || amount != math.Trunc(amount) || amount > 9e15-total {
			return d, nil, false, false
		}
		total += amount
		plans = append(plans, finance.CashPlan{ID: fmt.Sprintf("trial-future-unlisted-%d", i), Title: "Khoản cần giữ lại", Direction: "out", Amount: amount, DueDate: date, Status: "planned"})
	}
	d.CashPlans = plans
	return d, clean, true, true
}

// Salary-delay projections need the actual dates, not a monthly total due today.
func currentDatedSpending(original, trial finance.Data, now time.Time, args map[string]any) (finance.Data, map[string]any, bool, bool) {
	clean := maps.Clone(args)
	raw, supplied := clean["currentUnlistedBills"]
	delete(clean, "currentUnlistedBills")
	index := len(original.CashPlans)
	var expected float64
	if index < len(trial.CashPlans) && trial.CashPlans[index].ID == "trial-unlisted" {
		expected = trial.CashPlans[index].Amount
	}
	if !supplied || raw == nil {
		return trial, clean, expected == 0, true
	}
	items, ok := raw.([]any)
	if !ok || len(items) > 50 {
		return trial, nil, false, false
	}
	local := now.In(spendZone)
	first := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, spendZone)
	end := first.AddDate(0, 1, 0)
	var total float64
	var plans []finance.CashPlan
	for i, item := range items {
		row, ok := item.(map[string]any)
		if !ok || len(row) != 2 {
			return trial, nil, false, false
		}
		amount, ok := row["amount"].(float64)
		date, dateOK := row["dueDate"].(string)
		due, err := time.ParseInLocation(time.DateOnly, date, spendZone)
		if !ok || !dateOK || err != nil || due.Before(first) || !due.Before(end) || amount <= 0 || amount != math.Trunc(amount) || amount > 9e15-total {
			return trial, nil, false, false
		}
		total += amount
		plans = append(plans, finance.CashPlan{ID: fmt.Sprintf("trial-current-unlisted-%d", i), Title: "Khoản cần giữ lại", Direction: "out", Amount: amount, DueDate: date, Status: "planned"})
	}
	if total != expected {
		return trial, nil, false, false
	}
	if expected > 0 {
		trial.CashPlans = slices.Delete(slices.Clone(trial.CashPlans), index, index+1)
	}
	trial.CashPlans = append(trial.CashPlans, plans...)
	return trial, clean, true, true
}

func recordedSpendingOnly(d finance.Data, now time.Time, focus ...string) map[string]any {
	all := mcpFinanceOutputAt(d, "analyze_spending_behavior", now, focus...).(map[string]any)
	result := map[string]any{"assumptionsRequired": "unlistedBills", "message": "Hạn mức danh mục không phải số tiền có thể chi. Chỉ cần xác nhận hóa đơn ngoài sổ khi tính khả năng chi hoặc mua."}
	for _, key := range []string{"asOf", "currency", "month", "monthComparison", "essentialSpentRecorded", "flexibleOrUnclassifiedSpent", "impulsiveOrEmotionDrivenSpent", "labeledTransactions", "expenseTransactions", "completeMonthsWithHistory", "recordedIncomeByMonth", "budgetCount", "moreBudgets", "categoryLimitTotal", "categoryLimitsAboveIncome", "repeatedFlexible30d"} {
		result[key] = all[key]
	}
	// Keep category accounting separate from affordability and daily caps.
	rows := []map[string]any{}
	for _, b := range all["recurringCategoryBudgets"].([]budgetStatus) {
		rows = append(rows, map[string]any{
			"category": b.Category, "monthlyLimit": b.Limit, "remaining": b.Remaining,
			"remainingWithinParents": b.Shared, "netSpendingDays": b.ActiveDays,
			"projectedMonthSpend": b.Projected, "projectedOverBy": b.Excess,
		})
	}
	result["recurringCategoryBudgets"] = rows
	return result
}

func budgetFocus(args map[string]any) (string, bool) {
	if len(args) == 0 {
		return "", true
	}
	label, _ := args["category"].(string)
	key, valid := spendFilterKey(label)
	if price, exists := args["purchasePrice"]; exists {
		if n, ok := price.(float64); !ok || n < 1 {
			return "", false
		}
		for field, value := range args {
			switch field {
			case "category":
				continue
			case "purchasePrice", "trialCash", "trialIncome", "trialEssentials", "trialReserve":
				if n, ok := value.(float64); !ok || n < 0 || n > 9e15 || math.Trunc(n) != n {
					return "", false
				}
			default:
				return "", false
			}
		}
		if _, exists := args["category"]; !exists {
			return "", true
		}
	} else if len(args) != 1 {
		return "", false
	}
	return key, valid && key != "" && !secretChat.MatchString(label)
}

// Applies validated cash and budget assumptions to a read-only purchase or installment simulation.
func purchaseScenario(d finance.Data, now time.Time, args map[string]any) finance.Data {
	if cash, ok := args["trialCash"].(float64); ok {
		today := now.In(spendZone).Format(time.DateOnly)
		d.CashOpening = &finance.CashOpening{Date: today, Amount: cash - finance.CashMovement(d, today, today).Net}
	}
	if income, ok := args["trialIncome"].(float64); ok {
		d.Preferences.SetMonthlyIncome(income)
	}
	if living, ok := args["trialEssentials"].(float64); ok {
		d.Preferences.Essentials = living
	}
	if reserve, ok := args["trialReserve"].(float64); ok {
		d.Preferences.ReservePercent = 0
		d.Preferences.Reserve = reserve
	}
	// Explicit zero is known only for the supplied field, not its missing counterpart.
	if (args["trialIncome"] != nil || d.Preferences.MonthlyIncome > 0) &&
		(args["trialEssentials"] != nil || d.Preferences.Essentials > 0) {
		d.Preferences.PlanConfigured = true
	}
	return d
}

// Positive differences are unused room, negative differences are over the cap,
// not the total cash deficit (a cap can already be zero before the purchase).
func priceComparison(result, args map[string]any, original finance.Preferences) {
	price, ok := args["purchasePrice"].(float64)
	if !ok {
		return
	}
	advice := result["purchaseAdvice"].(map[string]any)
	advice["purchasePrice"] = price
	if args["trialIncome"] != nil {
		result["configuredIncome"] = true
	}
	if args["trialEssentials"] != nil {
		result["configuredEssentials"] = true
	}
	advice["needsReserve"] = !original.PlanConfigured && original.Reserve == 0 && args["trialReserve"] == nil
	advice["needsEssentials"] = result["configuredEssentials"] != true
	for _, key := range []string{"trialCash", "trialIncome", "trialEssentials", "trialReserve"} {
		if value, ok := args[key]; ok {
			advice[key] = value
		}
	}
	// A category cap is not the budget for all the remaining days.
	if args["trialIncome"] == float64(0) && advice["needsEssentials"] == true && advice["ambiguous"] != true {
		room := result["cashRoom"].(cashRoom)
		if room.Spendable != nil && !room.StatementCheck {
			overall := max(0, *room.Spendable-room.GoalPlan)
			limit := overall
			if categoryRoom, ok := advice["categoryRoom"].(float64); ok {
				limit = min(limit, categoryRoom)
			}
			advice["overallCap"], advice["oneTimeFlexibleCap"] = &overall, &limit
			if room.StatementRoom != nil {
				full := max(0, *room.StatementRoom-room.GoalPlan)
				cap := min(limit, full)
				advice["overallCapIfStatementsPaid"], advice["capIfStatementsPaid"] = &full, &cap
			}
		}
	}
	days := float64(result["daysLeft"].(int))
	if cap, _ := advice["overallCap"].(*float64); cap != nil {
		advice["overallDailyAfterPurchase"] = math.Floor(max(0, *cap-price) / days)
	}
	if cap, _ := advice["overallCapIfStatementsPaid"].(*float64); cap != nil {
		advice["overallDailyAfterPurchaseIfStatementsPaid"] = math.Floor(max(0, *cap-price) / days)
	}
	if cap, _ := advice["oneTimeFlexibleCap"].(*float64); cap != nil {
		advice["roomAfterPurchase"] = *cap - price
	}
	if cap, _ := advice["capIfStatementsPaid"].(*float64); cap != nil {
		advice["roomAfterPurchaseIfStatementsPaid"] = *cap - price
	}
}

var emergencyQuestion = regexp.MustCompile(`^(?:mình |tôi )?(?:cần |nên )?(?:để dành |chuẩn bị )?(?:bao nhiêu (?:tiền )?cho )?quỹ (?:khẩn cấp|dự phòng) (?:cho )?([1-9]|1[0-2]) tháng(?: (?:cần |là )?bao nhiêu(?: tiền)?)?$`)
var emergencyPrompt = regexp.MustCompile(`^Để tính quỹ khẩn cấp ([1-9]|1[0-2]) tháng, mỗi tháng bạn cần bao nhiêu cho sinh hoạt thiết yếu ngoài lịch trả\?$`)

const fundCardPrompt = "Để tính thử quỹ khẩn cấp, Cú cần mức trả từng kỳ. "

func emergencyContext(messages []aiMessage) (int, *float64, map[string]float64) {
	var minimums map[string]float64
	for i := len(messages) - 1; i >= 0; i -= 2 {
		q := normalizedQuestion(messages[i].Content)
		if m := emergencyQuestion.FindStringSubmatch(q); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, nil, minimums
		}
		if i < 2 || messages[i].Role != "user" || messages[i-1].Role != "assistant" || strings.ContainsAny(messages[i].Content, "?？") {
			break
		}
		amount, ok := chatVND(q, true)
		if !ok {
			break
		}
		prompt := messages[i-1].Content
		if m := emergencyPrompt.FindStringSubmatch(prompt); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, &amount, minimums
		}
		key, found := strings.CutPrefix(prompt, fundCardPrompt)
		if !found || minimumPrompt.FindString(key) != key || key == "" {
			break
		}
		if minimums == nil {
			minimums = map[string]float64{}
		}
		if _, exists := minimums[key]; !exists {
			minimums[key] = amount
		}
	}
	return 0, nil, nil
}

func minimumQuestion(month time.Time, card string) string {
	return "Theo sao kê tháng " + month.Format("01/2006") + ", mức trả tối thiểu của " + card + " là bao nhiêu?"
}

// Both lists have passed trialMinimums; the tool validates the combined limit again.
func mergeCardMinimums(old, updates []any) []any {
	key := func(item any) string {
		row := item.(map[string]any)
		return row["month"].(string) + ":" + spendKey(row["card"].(string))
	}
	changed := make(map[string]bool, len(updates))
	for _, item := range updates {
		changed[key(item)] = true
	}
	rows := slices.DeleteFunc(slices.Clone(old), func(item any) bool { return changed[key(item)] })
	return append(rows, updates...)
}

func trialMinimums(d finance.Data, now time.Time, raw any, horizon int) (map[string]float64, bool) {
	rows, ok := raw.([]any)
	if !ok || len(rows) == 0 || len(rows) > 60 {
		return nil, false
	}
	now = now.In(spendZone)
	start := now.AddDate(0, 0, 1-now.Day())
	minimums := map[string]float64{}
	for _, item := range rows {
		row, _ := item.(map[string]any)
		name, _ := row["card"].(string)
		period, _ := row["month"].(string)
		amount, valid := row["amount"].(float64)
		date, err := time.ParseInLocation("2006-01", period, spendZone)
		if len(row) != 3 || name == "" || err != nil || !date.After(start) || date.After(start.AddDate(0, horizon, 0)) || !valid || amount < 0 || amount > 9e15 || math.Trunc(amount) != amount {
			return nil, false
		}
		matches := namedDebts(d, spendKey(name), true)
		if len(matches) != 1 || matches[0].Kind != "card" || matches[0].CreatedAt >= date.AddDate(0, 1, 0).Format(time.DateOnly) {
			return nil, false
		}
		if _, exists := finance.CardStatementFor(matches[0], period); exists {
			return nil, false
		}
		key := minimumQuestion(date, matches[0].Name)
		if _, duplicate := minimums[key]; duplicate {
			return nil, false
		}
		minimums[key] = amount
	}
	return minimums, true
}

func emergencyTool(d finance.Data, now time.Time, args map[string]any) (aiProposal, bool) {
	raw, ok := args["emergencyMonths"].(float64)
	if !ok || raw < 1 || raw > 12 || math.Trunc(raw) != raw {
		return aiProposal{}, false
	}
	var minimums map[string]float64
	var living, saved, trialIncome *float64
	periods := 0
	for key, v := range args {
		if key == "cardMinimums" {
			minimums, ok = trialMinimums(d, now, v, 12)
			if !ok {
				return aiProposal{}, false
			}
			continue
		}
		n, ok := v.(float64)
		if !ok || n < 0 || n > 9e15 || math.Trunc(n) != n {
			return aiProposal{}, false
		}
		switch key {
		case "emergencyMonths":
		case "jobLossEssentials":
			living = &n
		case "fundMonthlyIncome":
			trialIncome = &n
		case "emergencySaved":
			saved = &n
		case "contributionMonths":
			if n < 1 || n > 120 {
				return aiProposal{}, false
			}
			periods = int(n)
		default:
			return aiProposal{}, false
		}
	}
	if periods > 0 && saved == nil || trialIncome != nil && periods == 0 {
		return aiProposal{}, false
	}
	result := emergencyFund(d, now, int(raw), living, minimums)
	if result.report != nil && saved != nil {
		result = fundContribution(result.report, *saved, periods)
		checkFundPlan(&result, d, now, trialIncome, minimums)
	}
	return result, true
}

var savedFundAnswer = regexp.MustCompile(`^(?:mình |tôi )?(?:(?:đã |đang )(?:để riêng|để dành|dành riêng|tích lũy)|có sẵn trong quỹ) (.+?)(?:,? (?:muốn )?(?:góp|tích lũy) (?:trong |thêm )?([1-9][0-9]?|1[01][0-9]|120) tháng)?$`)
var fundDuration = regexp.MustCompile(`^(?:trong |góp trong |góp )?([1-9][0-9]?|1[01][0-9]|120) tháng$`)

func fundFollowup(q string, prior *financeCard, now time.Time) aiProposal {
	if prior == nil || prior.Type != "spendable" || prior.Amount == nil || prior.Date != now.In(spendZone).Format(time.DateOnly) || !strings.HasPrefix(prior.Title, "Quỹ khẩn cấp ") {
		return aiProposal{}
	}
	if m := savedFundAnswer.FindStringSubmatch(q); m != nil {
		if n, ok := chatVND(m[1], true); ok {
			months, _ := strconv.Atoi(m[2])
			return fundContribution(prior, n, months)
		}
	}
	if m := fundDuration.FindStringSubmatch(q); m != nil {
		for _, row := range prior.Rows {
			if row.Label == "Đã để riêng" {
				months, _ := strconv.Atoi(m[1])
				return fundContribution(prior, row.Amount, months)
			}
		}
	}
	return aiProposal{}
}

func fundContribution(prior *financeCard, saved float64, months int) aiProposal {
	card := *prior
	gap := max(0, *card.Amount-saved)
	card.Rows = []cardRow{{"Đã để riêng", saved, "Chỉ tính tiền của quỹ này"}, {"Còn thiếu", gap, "So với mục tiêu"}}
	for _, row := range prior.Rows {
		if row.Label == "Thiết yếu mỗi tháng" {
			card.Rows = append(card.Rows, row)
		}
	}
	card.Detail = "Đã đủ mục tiêu theo ước tính này."
	if gap > 0 {
		card.Detail = "Còn thiếu " + vnd(gap) + ". "
		if months == 0 {
			card.Detail += "Bạn muốn góp trong bao nhiêu tháng?"
		} else {
			payment := math.Ceil(gap / float64(months))
			period := strconv.Itoa(months) + " tháng"
			card.Rows = slices.Insert(card.Rows, 2, cardRow{"Cần góp mỗi tháng", payment, period})
			card.Detail += "Để đủ trong " + period + ", cần góp khoảng " + vnd(payment) + "/tháng. Chưa tính lãi."
		}
	}
	return aiProposal{Message: card.Title + " cần " + vnd(*card.Amount) + ". " + card.Detail, report: &card}
}

const fundIncomePrompt = "Để tính thử khả năng góp, mỗi tháng bạn thực nhận bao nhiêu? Cú chỉ dùng số này cho kế hoạch này."

func fundPlanAnswer(text string, prior *financeCard, now time.Time) (aiProposal, *float64) {
	if prior == nil || len(prior.Rows) < 4 || strings.ContainsAny(text, "?？") {
		return aiProposal{}, nil
	}
	amount, ok := chatVND(normalizedQuestion(text), true)
	if !ok {
		return aiProposal{}, nil
	}
	if len(prior.Rows) == 4 && minimumPrompt.MatchString(prior.Detail) {
		return fundFollowup(prior.Rows[2].Detail, prior, now), nil
	}
	if len(prior.Rows) != 5 || !strings.HasSuffix(prior.Detail, fundIncomePrompt) {
		return aiProposal{}, nil
	}
	return fundFollowup(prior.Rows[2].Detail, prior, now), &amount
}

func fundPlanMinimums(messages []aiMessage) map[string]float64 {
	extra := map[string]float64{}
	for len(messages) >= 3 && strings.HasPrefix(messages[len(messages)-2].Content, "Quỹ khẩn cấp ") {
		prompt, reply := messages[len(messages)-2], messages[len(messages)-1]
		if key := minimumPrompt.FindString(prompt.Content); key != "" && !strings.ContainsAny(reply.Content, "?？") {
			if amount, ok := chatVND(normalizedQuestion(reply.Content), true); ok {
				if _, exists := extra[key]; !exists {
					extra[key] = amount
				}
			}
		}
		messages = messages[:len(messages)-2]
	}
	_, _, minimums := emergencyContext(messages)
	for key, value := range minimums {
		extra[key] = value
	}
	return extra
}

func checkFundPlan(reply *aiProposal, d finance.Data, now time.Time, trialIncome *float64, minimums map[string]float64) {
	c := reply.report
	if c == nil || len(c.Rows) != 4 || c.Rows[2].Label != "Cần góp mỗi tháng" || c.Rows[3].Label != "Thiết yếu mỗi tháng" {
		return
	}
	months, err := strconv.Atoi(strings.TrimSuffix(c.Rows[2].Detail, " tháng"))
	if err != nil || months < 1 {
		return
	}
	income := d.Preferences.MonthlyIncome
	add := func(s string) { c.Detail += " " + s; reply.Message += " " + s }
	if trialIncome != nil {
		income = *trialIncome
	}
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	first := now.AddDate(0, 0, 1-now.Day())
	d = paymentsThrough(d, today)
	horizon := min(months, 12)
	var goals [13]float64
	var room cashRoom
	room.allocateGoals(d, today, goals[:horizon+1])
	left := c.Rows[1].Amount
	worst := math.Inf(1)
	capacity := make([]float64, horizon)
	var when string
	for i := 1; i <= horizon; i++ {
		start := first.AddDate(0, i, 0)
		due, ask := futureOutflow(d, start, today, minimums)
		if ask != "" {
			add("Chưa đủ dữ liệu để kiểm tra khả năng góp. " + ask)
			return
		}
		pay := min(left, c.Rows[2].Amount)
		left -= pay
		capacity[i-1] = income - max(d.Preferences.Essentials, c.Rows[3].Amount) - d.Preferences.ReserveFor(income) - due - goals[i]
		free := capacity[i-1] - pay
		if free < worst {
			worst = free
			when = start.Format("01/2006")
		}
	}
	if income == 0 && trialIncome == nil && !d.Preferences.PlanConfigured {
		c.Rows = append(c.Rows, cardRow{"Thu nhập cần để góp đều", -worst, when})
		add(fmt.Sprintf("Trong %d tháng tới, để góp đều mà không dùng tiền tích lũy, tháng %s cần nhiều nhất: %s, chưa tính chi linh hoạt. ", horizon, when, vnd(-worst)) + fundIncomePrompt)
		return
	}
	label := "Còn ít nhất sau góp"
	if worst < 0 {
		label = "Thiếu nhiều nhất khi góp"
	}
	c.Rows = append(c.Rows, cardRow{label, math.Abs(worst), when})
	add(fmt.Sprintf("Nếu thu đều %s/tháng trong %d tháng tới, %s %s vào tháng %s.", vnd(income), horizon, strings.ToLower(label), vnd(math.Abs(worst)), when))
	if d.Preferences.Essentials > c.Rows[3].Amount {
		add("Khi góp, dùng mức sinh hoạt đã khai cao hơn: " + vnd(d.Preferences.Essentials) + "/tháng.")
	}
	if worst < 0 {
		if months > horizon {
			add("Mới xét 12 tháng đầu. Cần giảm phần góp tháng thiếu trước khi lập lịch dài hơn.")
		} else {
			add(redistributeFund(c, first, capacity, c.Rows[1].Amount))
		}
	}
	add("Đã giữ dự phòng và phần góp mục tiêu có hạn từ hôm nay. Chưa tính chi linh hoạt, mục tiêu quá hạn hoặc chưa có hạn.")
}

// Cap tight months first, then split the remainder evenly across the others.
func redistributeFund(c *financeCard, first time.Time, capacity []float64, gap float64) string {
	order := make([]int, len(capacity))
	for i, limit := range capacity {
		if limit < 0 {
			return fmt.Sprintf("Tháng %s vẫn thiếu %s dù tạm dừng góp. Ưu tiên cân đối khoản bắt buộc trước.", first.AddDate(0, i+1, 0).Format("01/2006"), vnd(-limit))
		}
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return capacity[order[i]] < capacity[order[j]] })
	for len(order) > 0 && capacity[order[0]] < math.Ceil(gap/float64(len(order))) {
		gap -= capacity[order[0]]
		order = order[1:]
	}
	// Round earlier installments up, leaving the smaller remainder for later.
	slices.Sort(order)
	for k, i := range order {
		capacity[i] = math.Ceil(gap / float64(len(order)-k))
		gap -= capacity[i]
	}
	if gap > 0 {
		return "Dù dành hết phần còn lại từng tháng vẫn thiếu " + vnd(gap) + ". Cần kéo dài thời gian góp hoặc tăng thu nhập."
	}
	var parts []string
	for i := 0; i < len(capacity); {
		end := i + 1
		for end < len(capacity) && capacity[end] == capacity[i] {
			end++
		}
		period := first.AddDate(0, i+1, 0).Format("01/2006")
		if end > i+1 {
			period += "–" + first.AddDate(0, end, 0).Format("01/2006")
		}
		c.Rows = append(c.Rows, cardRow{"Góp " + period, capacity[i], "Mỗi tháng, thay cho góp đều"})
		parts = append(parts, period+": "+vnd(capacity[i])+"/tháng")
		i = end
	}
	return "Thay vì góp đều, có thể chia như sau: " + strings.Join(parts, "; ") + "."
}

func emergencyFund(d finance.Data, now time.Time, months int, living *float64, minimums map[string]float64) aiProposal {
	essentials := d.Preferences.Essentials
	if living != nil {
		essentials = *living
	} else if essentials <= 0 && !d.Preferences.PlanConfigured {
		return aiProposal{Message: fmt.Sprintf("Để tính quỹ khẩn cấp %d tháng, mỗi tháng bạn cần bao nhiêu cho sinh hoạt thiết yếu ngoài lịch trả?", months)}
	}
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	first := now.AddDate(0, 0, 1-now.Day())
	d = paymentsThrough(d, today)
	var bills float64
	for i := 1; i <= months; i++ {
		cost, ask := futureOutflow(d, first.AddDate(0, i, 0), today, minimums)
		if ask != "" {
			if minimumPrompt.MatchString(ask) {
				ask = fundCardPrompt + ask
			}
			return aiProposal{Message: ask}
		}
		bills += cost
	}
	base := essentials * float64(months)
	total := base + bills
	title := fmt.Sprintf("Quỹ khẩn cấp %d tháng", months)
	period := first.AddDate(0, 1, 0).Format("01/2006") + " – " + first.AddDate(0, months, 0).Format("01/2006")
	detail := "Mục tiêu từ tháng sau, chưa trừ tiền đang có. Không tính thu nhập dự kiến hay nghĩa vụ tháng này."
	if len(minimums) > 0 {
		detail += " Mức trả thẻ bạn vừa cung cấp chỉ dùng để tính thử. Trả tối thiểu có thể phát sinh lãi."
	}
	card := financeCard{Version: 1, Type: "spendable", Title: title, Status: period, Date: today, Currency: "VND", Amount: &total, Detail: detail, Rows: []cardRow{{"Sinh hoạt thiết yếu", base, vnd(essentials) + "/tháng"}, {"Các khoản đến hạn", bills, period}, {"Thiết yếu mỗi tháng", essentials, "Đã tính trong tổng sinh hoạt"}}}
	return aiProposal{Message: title + " (" + period + ") cần khoảng " + vnd(total) + ", gồm " + vnd(base) + " sinh hoạt và " + vnd(bills) + " theo lịch trả. " + detail + " Bạn còn khoản bắt buộc nào chưa đưa vào lịch không?", report: &card}
}

var stressQuestion = regexp.MustCompile(`^(nếu |giả sử )?(mình |tôi )?(mất việc|mất thu nhập|không có (thêm )?thu nhập|không còn thu nhập)( từ hôm nay)?[,]? (thì )?(mình |tôi )?(trụ|cầm cự|sống) được (bao lâu|mấy tháng|bao nhiêu tháng)$`)

const adjustmentTitle = "Mức bù mỗi tháng từ tháng sau"
const stressTitle = "Cuối tháng này nếu mất thu nhập"

var stressAdjustment = regexp.MustCompile(`^(vậy )?(mỗi tháng |từ tháng sau )?(mình |tôi )?(phải |cần )?(giảm|bớt|bù|kiếm thêm)( chi)? bao nhiêu( tiền)?( mỗi tháng)?( để đủ)?$`)

const stressCashPrompt = "Nếu mất thu nhập, bạn có bao nhiêu tiền hiện tại để xoay xở, gồm cả dự phòng và tiền đã dành? Con số này chỉ dùng để tính thử."
const stressEssentials = "Nếu không còn thu nhập, mỗi tháng bạn vẫn cần bao nhiêu cho sinh hoạt thiết yếu ngoài lịch trả?"

var minimumPrompt = regexp.MustCompile(`Theo sao kê tháng [0-9]{2}/[0-9]{4}, mức trả tối thiểu của .+ là bao nhiêu[?]$`)

var futureLiving = regexp.MustCompile(`^(?:nếu )?(?:từ tháng sau )?(?:mình |tôi )?(?:giảm (?:chi |sinh hoạt |chi thiết yếu )?|chi |sinh hoạt |chi thiết yếu )còn (.+?)(?: mỗi tháng)?(?: từ tháng sau)?(?: thì sao)?$`)

var supportQuestion = regexp.MustCompile(`^(?:nếu |giả sử )(?:từ tháng sau )?(?:mình |tôi )?(?:kiếm thêm|làm thêm được|có thêm thu nhập|được hỗ trợ) (.+?)(?: mỗi tháng|/tháng)(?: từ tháng sau)?(?: thì sao| thì trụ được bao lâu)?$`)

func stressArgs(d finance.Data, now time.Time, args map[string]any) (stressTrial, bool) {
	var t stressTrial
	for key, raw := range args {
		if key == "cardMinimums" {
			var ok bool
			t.minimums, ok = trialMinimums(d, now, raw, 12)
			if !ok || args["jobLoss"] != true {
				return stressTrial{}, false
			}
			continue
		}
		if key == "jobLoss" && raw == true {
			continue
		}
		n, ok := raw.(float64)
		if !ok || n < 0 || n > 9e15 || math.Trunc(n) != n {
			return stressTrial{}, false
		}
		switch key {
		case "trialCash":
			if args["jobLoss"] != true {
				return stressTrial{}, false
			}
			t.cash = &n
		case "monthlySupport":
			t.support = &n
		case "jobLossEssentials":
			t.current = &n
		case "futureEssentials":
			t.future = &n
		default:
			return stressTrial{}, false
		}
	}
	return t, len(args) > 0
}

// The answer is a current balance, so do not add today's movements again.
func withTrialCash(d finance.Data, now time.Time, cash *float64) finance.Data {
	today := now.In(spendZone).Format(time.DateOnly)
	if cash != nil && finance.CurrentCash(d, today) == nil {
		d.CashOpening = &finance.CashOpening{Date: today, Amount: *cash - finance.CashMovement(d, today, today).Net}
	}
	return d
}

type stressTrial struct {
	cash            *float64
	support         *float64
	current, future *float64
	minimums        map[string]float64
}

func stressAnswers(messages []aiMessage) (stressTrial, bool) {
	var trial stressTrial
	active := false
	for i := len(messages) - 1; i >= 2; i -= 2 {
		prompt, reply := messages[i-1], messages[i]
		if prompt.Role != "assistant" || reply.Role != "user" {
			break
		}
		answer := normalizedQuestion(reply.Content)
		amount, ok := chatVND(answer, true)
		ok = ok && !strings.ContainsAny(reply.Content, "?？")
		if prompt.Content == stressCashPrompt && ok {
			trial.cash = &amount
			return trial, true
		}
		if strings.HasSuffix(prompt.Content, stressEssentials) {
			if ok {
				trial.current = &amount
				active = true
				continue
			}
			break
		}
		if !strings.HasPrefix(prompt.Content, stressTitle+":") && !strings.HasPrefix(prompt.Content, adjustmentTitle+":") {
			break
		}
		if stressAdjustment.MatchString(answer) {
			active = true
			continue
		}
		if m := supportQuestion.FindStringSubmatch(answer); m != nil {
			n, valid := chatVND(m[1], true)
			if !valid {
				break
			}
			if trial.support == nil {
				trial.support = &n
			}
			active = true
			continue
		}
		if m := futureLiving.FindStringSubmatch(answer); m != nil {
			value, valid := chatVND(m[1], true)
			if !valid {
				break
			}
			if trial.future == nil {
				trial.future = &value
			}
			active = true
			continue
		}
		key := minimumPrompt.FindString(prompt.Content)
		if key == "" || !ok {
			break
		}
		if trial.minimums == nil {
			trial.minimums = map[string]float64{}
		}
		if _, exists := trial.minimums[key]; !exists {
			trial.minimums[key] = amount
		}
		active = true
	}
	return trial, active
}

func stressProjection(d finance.Data, now time.Time, trial stressTrial, adjustment bool) aiProposal {
	now = now.In(spendZone)
	if trial.cash != nil {
		d.CashOpening = nil
	}
	d = withTrialCash(d, now, trial.cash)
	if trial.current != nil {
		d.Preferences.Essentials = *trial.current
	}
	room := spendingRoom(d, now)
	if room.Cash == nil {
		return aiProposal{Message: stressCashPrompt}
	}
	if room.Incomplete {
		return aiProposal{Message: room.question}
	}
	if d.Preferences.Essentials <= 0 && trial.current == nil && !d.Preferences.PlanConfigured {
		return aiProposal{Message: stressEssentials}
	}
	// Freeze this month's net before applying a future-only living allowance.
	net := *room.Cash - room.Saved - room.Due - room.Essentials
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: now.Format(time.DateOnly), Title: stressTitle, Status: "Kịch bản 3 tháng tiếp theo", Amount: &net}
	first := now.AddDate(0, 0, 1-now.Day())
	if trial.future != nil {
		d.Preferences.Essentials = *trial.future
	}
	plan := incomeStress(d, first, c.Date, net, d.Preferences.Essentials, trial)
	costs := plan["costsByMonth"].(map[string]float64)
	for i := 1; i <= 3; i++ {
		month := first.AddDate(0, i, 0)
		if n, ok := costs[month.Format("2006-01")]; ok {
			c.Rows = append(c.Rows, cardRow{"Cần chi " + month.Format("01/2006"), n, "Thiết yếu và lịch trả"})
		}
	}
	if m := plan["firstShortMonth"].(string); m != "" {
		c.Rows = append(c.Rows, cardRow{"Thiếu lần đầu " + m[5:] + "/" + m[:4], plan["firstShortfall"].(float64), "Đã gồm trong tổng thiếu nếu có"})
	}
	question, _ := plan["question"].(string)
	if question != "" {
		c.Detail = "Chưa đủ dữ liệu để kết luận."
	} else {
		question = "Bạn còn hóa đơn nào chưa đưa vào lịch không?"
		months := int(plan["fullMonthsAfterThisMonth"].(float64))
		if months == 3 {
			run := plan["runway"].(map[string]any)
			months = int(run["coveredMonths"].(float64))
			c.Status = "Dự tính tối đa 12 tháng"
			c.Detail = fmt.Sprintf("Sau tháng này, đủ ít nhất %d tháng trọn vẹn.", months)
			if m, ok := run["firstShortMonth"].(string); ok {
				c.Detail = fmt.Sprintf("Sau tháng này, đủ thêm %d tháng trọn vẹn.", months)
				c.Rows = append(c.Rows, cardRow{"Thiếu lần đầu " + m[5:] + "/" + m[:4], run["firstShortfall"].(float64), "Sau khi dùng cả dự phòng"})
				c.Rows = append(c.Rows, cardRow{"Cần bù đều mỗi tháng", run["topUpThroughShortMonth"].(float64), "Từ đầu tháng sau đến hết " + m[5:] + "/" + m[:4]})
			} else if q, ok := run["question"].(string); ok {
				question = q
				adjustment = false
				c.Detail += " Chưa đủ dữ liệu để tính tiếp."
			}
		} else {
			if months == 0 {
				c.Detail = "Không đủ cho một tháng trọn vẹn nữa."
			} else {
				c.Detail = fmt.Sprintf("Sau tháng này, đủ thêm %d tháng trọn vẹn.", months)
			}
			c.Rows = append(c.Rows, cardRow{"Tổng cần bù đến hết tháng thứ 3", plan["gapForThreeMoreMonths"].(float64), "Không cộng lại khoản thiếu lần đầu"})
			if net < 0 {
				c.Detail += " Cần bù phần thiếu tháng này trước."
			}
			extra := plan["minimumMonthlyTopUp"].(float64)
			c.Rows = append(c.Rows, cardRow{"Cần bù đều mỗi tháng", extra, "Từ đầu tháng sau, thay cho bù một lần"})
			if extra > 0 && extra >= d.Preferences.Essentials {
				c.Detail += " Chỉ giảm sinh hoạt là không khả thi. Ưu tiên tìm nguồn thu hoặc thương lượng dời hạn trước kỳ trả."
			} else {
				c.Detail += " Có thể kết hợp thu thêm và giảm chi nếu vẫn đủ nhu cầu thiết yếu."
			}
		}
	}
	if adjustment && plan["minimumMonthlyTopUp"] != nil {
		extra := plan["minimumMonthlyTopUp"].(float64)
		if run, ok := plan["runway"].(map[string]any); ok {
			if m, ok := run["firstShortMonth"].(string); ok {
				extra = run["topUpThroughShortMonth"].(float64)
				if extra > 0 && extra >= d.Preferences.Essentials {
					c.Detail += " Chỉ giảm sinh hoạt là không khả thi. Cần thêm nguồn thu hoặc thương lượng dời hạn."
				}
				c.Detail += " Mức bù này chỉ tính đến hết " + m[5:] + "/" + m[:4] + "."
			}
		}
		c.Title = adjustmentTitle
		c.Amount = &extra
		c.Rows = []cardRow{{"Chi thiết yếu mỗi tháng", d.Preferences.Essentials, "Ngoài lịch trả"}}
		if net < 0 {
			c.Rows = append(c.Rows, cardRow{"Cần bù riêng tháng này", -net, "Trước tháng sau"})
		}
		if extra > 0 && extra < d.Preferences.Essentials {
			c.Rows = append(c.Rows, cardRow{"Nếu chỉ giảm chi, còn mỗi tháng", d.Preferences.Essentials - extra, "Chỉ cân nhắc nếu vẫn đủ sống"})
		}
		c.Detail = "Tính từ đầu mỗi tháng theo hạn hóa đơn, không chia đều tổng thiếu. " + c.Detail
	}
	if room.StatementCheck {
		c.Detail += " Cần đối chiếu dư nợ với sao kê trước khi tính phương án trả hết thẻ."
	} else if extra := room.StatementExtra - room.EarlyStatementExtra; extra > 0 {
		full := net - extra
		c.Rows = append(c.Rows, cardRow{"Trả thêm để hết sao kê", extra, "Ngoài mức tối thiểu"}, cardRow{"Cuối tháng nếu trả hết sao kê", full, "Đã trừ phần trả thêm"})
		c.Detail += " Kịch bản gốc chỉ tính mức tối thiểu của thẻ. Dư nợ còn lại có thể phát sinh lãi."
	}
	if trial.cash != nil {
		c.Detail += " Số dư chỉ dùng để tính thử, chưa ghi vào sổ."
	}
	if trial.current != nil && *trial.current == 0 {
		c.Detail += " Tạm tính sinh hoạt ngoài lịch là 0 ₫, vẫn tính các khoản đến hạn."
	}
	if trial.future != nil {
		c.Detail += " Tính thử từ tháng sau với " + vnd(*trial.future) + "/tháng cho sinh hoạt. Giữ nguyên tháng này và ngân sách đã lưu."
	}
	if len(trial.minimums) > 0 {
		c.Detail += " Các mức tối thiểu bạn vừa nêu chỉ dùng để tính thử, chưa ghi vào sổ."
	}
	if trial.support != nil {
		c.Rows = append(c.Rows, cardRow{"Thu thêm giả định mỗi tháng", *trial.support, "Từ đầu tháng sau, chưa ghi sổ"})
		c.Detail += " Chỉ tính khoản thu thử này vào đầu mỗi tháng từ tháng sau, trước khi trả hóa đơn. Không cộng dự thu khác."
	} else {
		c.Detail += " Không tính tiền sắp về."
	}
	c.Detail += " Dùng cả dự phòng, giữ tiền đã dành và tạm ngừng góp mới. " + question
	return reportReply(c)
}

// Use the same calendar as the payment reminders, frozen at today's ledger.
func futureOutflow(d finance.Data, start time.Time, today string, minimums map[string]float64) (float64, string) {
	month := start.Format("2006-01")
	snapshot := d
	var assumed float64
	question := ""
	for _, debt := range d.Debts {
		if debt.Kind == "card" && debt.Balance > 0 && debt.CreatedAt < start.AddDate(0, 1, 0).Format(time.DateOnly) {
			if _, ok := finance.CardStatementFor(debt, month); !ok {
				label := "thẻ"
				if debt.Name != "" {
					label = debt.Name
				}
				question = minimumQuestion(start, label)
				amount, ok := minimums[question]
				if !ok {
					break
				}
				if len(namedDebts(d, spendKey(debt.Name), true)) > 1 {
					question = "Có nhiều thẻ trùng tên. Bạn phân biệt chúng bằng tên riêng trong mục Nợ nhé."
					break
				}
				// Replace any recurring estimate for this card only; never manufacture a statement or payment.
				if len(snapshot.Debts) == len(d.Debts) {
					snapshot.Debts = slices.Clone(snapshot.Debts)
				}
				snapshot.Debts = slices.DeleteFunc(snapshot.Debts, func(v finance.Debt) bool { return v.ID == debt.ID })
				assumed += amount
				question = ""
			}
		}
	}
	rows := scheduleAsOf(snapshot, start, true, today)
	if question == "" {
		question = checkPaymentMarkers(rows)
	}
	return assumed + upcomingOutflows(rows)[month], question
}

func replayDebt(d finance.Data, first time.Time, today string, current float64, minimums map[string]float64) ([3]float64, string) {
	debt := [3]float64{current}
	d = paymentsThrough(d, today)
	// Bills and group contributions already have separate monthly allocations.
	d.CashPlans, d.PhuongGroups, d.Receivables = nil, nil, nil
	for i := 1; i < len(debt); i++ {
		n, question := futureOutflow(d, first.AddDate(0, i, 0), today, minimums)
		if question != "" {
			return debt, question
		}
		debt[i] = n
	}
	return debt, ""
}

func incomeStress(d finance.Data, first time.Time, today string, net, essentials float64, trial stressTrial) map[string]any {
	var support float64
	if trial.support != nil {
		support = *trial.support
	}
	d = paymentsThrough(d, today)
	left, covered := net, 0.0
	monthlyTopUp := 0.0
	costs := map[string]float64{}
	short := ""
	firstGap := max(0, -net)
	if net < 0 {
		short = today[:7]
	}
	var runway map[string]any
	gapThree := firstGap
	for i := 1; i <= 12; i++ {
		start := first.AddDate(0, i, 0)
		month := start.Format("2006-01")
		outflow, question := futureOutflow(d, start, today, trial.minimums)
		if i > 3 {
			if question != "" {
				runway["incompleteFrom"], runway["question"] = month, question
				break
			}
			left += support - (essentials + outflow)
			if left < 0 {
				runway["firstShortMonth"], runway["firstShortfall"] = month, -left
				runway["topUpThroughShortMonth"] = math.Ceil(-left / float64(i))
				break
			}
			runway["coveredMonths"] = float64(i)
			continue
		}
		if question != "" {
			return map[string]any{"monthEndNetIncludingReserve": net, "costsByMonth": costs, "firstShortMonth": short, "firstShortfall": firstGap, "incompleteFrom": month, "question": question}
		}
		costs[month] = essentials + outflow
		left += support - costs[month]
		gapThree = max(gapThree, -left)
		// Cover any current deficit separately. Later deposits cannot pay an earlier bill.
		monthlyTopUp = max(monthlyTopUp, math.Ceil((-left+min(0, net))/float64(i)))
		if left >= 0 && short == "" {
			covered++
		} else if short == "" {
			short = month
			firstGap = -left
		}
		if i == 3 {
			if short != "" {
				break
			}
			runway = map[string]any{"coveredMonths": covered}
		}
	}
	return map[string]any{
		"runway":                      runway,
		"monthEndNetIncludingReserve": net,
		"costsByMonth":                costs,
		"firstShortfall":              firstGap,
		"firstShortMonth":             short,
		"fullMonthsAfterThisMonth":    covered,
		"gapForThreeMoreMonths":       gapThree, "minimumMonthlyTopUp": monthlyTopUp,
		"assumptions": "Three-month budget. If covered, runway checks up to 12 months until a shortfall or missing data. Only explicit monthly support from next month. Uses reserve, protects allocated savings, pauses new contributions. Essentials plus scheduled outflows. Ask about unrecorded bills.",
	}
}

// Use the same paths as spending reports, retaining an actual ledger label.
func coachLabels(items []finance.Transaction, start, end string) map[string]string {
	keys, labels := map[string]string{}, map[string]string{}
	for _, t := range items {
		name := t.Category
		if t.Date < start || t.Date > end || t.Spending() == 0 || name == "" || keys[name] != "" {
			continue
		}
		key := strings.Join(spendPath(name), " > ")
		keys[name] = key
		if old := labels[key]; old == "" || strings.Count(name, ">") > strings.Count(old, ">") {
			labels[key] = name
		}
	}
	for name, key := range keys {
		keys[name] = labels[key]
	}
	return keys
}

// Learn from purchases kept, while cash reports still use the actual refund date.
func refundsThrough(items []finance.Transaction, today string) map[string]float64 {
	refunded := map[string]float64{}
	for _, t := range items {
		if t.RefundOf != "" && t.Date <= today {
			refunded[t.RefundOf] += t.Amount
		}
	}
	return refunded
}

// spendingBehaviorMCP exposes aggregate patterns only, never individual notes or transaction IDs.
func spendingBehaviorMCP(d finance.Data, now time.Time, minimumDebt float64, focus ...string) any {
	month := now.Format("2006-01")
	today := now.Format("2006-01-02")
	_, m, _ := now.Date()
	first := time.Date(now.Year(), m, 1, 0, 0, 0, 0, now.Location())
	incomeByMonth := make(map[string]float64, 3)
	for i := 1; i <= 3; i++ {
		incomeByMonth[first.AddDate(0, -i, 0).Format("2006-01")] = 0
	}
	expenses := 0
	tagged := 0
	essentialSpent := 0.0
	flexibleSpent := 0.0
	impulseSpent := 0.0
	historySum := make(map[string]float64)
	keptThisMonth := make(map[string]float64)
	currentSum := make(map[string]float64)
	recent := now.AddDate(0, 0, -29).Format(time.DateOnly)
	repeats := map[string]flexibleRepeat{}
	historyCount := make(map[string]bool)
	room := spendingRoom(d, now)
	items := d.CashTransactions()
	refunds := refundsThrough(items, today)
	labels := coachLabels(items, first.AddDate(0, -3, 0).Format(time.DateOnly), today)
	for _, t := range items {
		if len(t.Date) < 7 {
			continue
		}
		ym := t.Date[:7]
		_, historical := incomeByMonth[ym]
		if t.Spending() == 0 {
			if historical && t.Type == "income" {
				incomeByMonth[ym] += t.Amount
			}
			continue
		}
		bill := room.paidBillIDs[t.ID] || room.paidBillIDs[t.RefundOf]
		if !bill && t.Need == "flexible" && t.Type == "expense" && t.Date >= recent && t.Date <= today {
			name := labels[t.Category]
			if net := t.Amount - refunds[t.ID]; net > 0 && name != "" && !secretChat.MatchString(name) {
				row := repeats[name]
				row.Category = name
				row.Count++
				row.Total += net
				repeats[name] = row
			}
		}
		if ym == month && t.Date <= today {
			if t.RefundOf == "" {
				expenses++
				if t.Need != "" && t.Trigger != "" {
					tagged++
				}
			}
			if t.Need == "essential" {
				essentialSpent += t.Spending()
			} else if !bill {
				flexibleSpent += t.Spending() // conservative for unclassified purchases
				currentSum[labels[t.Category]] += t.Spending()
				if t.RefundOf == "" {
					kept := t.Amount - refunds[t.ID]
					keptThisMonth[labels[t.Category]] += kept
				}
			}
			if t.Trigger == "impulse" || t.Trigger == "promotion" || t.Trigger == "emotion" {
				impulseSpent += t.Spending()
			}
		}
		if historical && t.RefundOf == "" {
			historyCount[ym] = true
			if !bill && t.Need != "essential" {
				if kept := t.Amount - refunds[t.ID]; kept > 0 {
					historySum[labels[t.Category]] += kept
				}
			}
		}
	}
	for _, loan := range d.Receivables {
		for _, receipt := range loan.Receipts {
			if len(receipt.Date) >= 7 {
				if _, ok := incomeByMonth[receipt.Date[:7]]; ok {
					incomeByMonth[receipt.Date[:7]] += receipt.Interest
				}
			}
		}
	}
	var lowIncome *float64
	for _, total := range incomeByMonth {
		if total <= 0 {
			lowIncome = nil
			break
		}
		if lowIncome == nil || total < *lowIncome {
			lowIncome = &total
		}
	}
	income := d.Preferences.MonthlyIncome
	reserve := d.Preferences.Reserve
	essentials := d.Preferences.Essentials
	phuong := phuongCommitments(d, now)
	phuongDue := phuong[0]
	base := reserve + minimumDebt + phuongDue
	scheduled := room.goalContributions
	bills := room.unpaidBills
	scheduled[0] += room.PaidBills + bills
	next := first.AddDate(0, 1, 0).Format(time.DateOnly)
	third := first.AddDate(0, 2, 0).Format(time.DateOnly)
	end := first.AddDate(0, 3, 0).Format(time.DateOnly)
	for _, p := range d.CashPlans {
		if p.Direction != "out" || p.Status != "planned" || p.DueDate < next || p.DueDate >= end {
			continue
		}
		if p.DueDate < third {
			scheduled[1] += p.Amount
		} else {
			scheduled[2] += p.Amount
		}
	}
	// Cash and monthly income are independent ceilings. Reserve the same unpaid
	// bills in each before taking the lower ceiling, never after the minimum.
	// Paid bills belong to the monthly plan even if their transactions lack a need tag.
	committed := base + essentials + bills + room.PaidBills
	flexibleCap := max(0, income-committed)
	excessEssentials := math.Max(0, room.EssentialUsed-essentials)
	remaining := math.Max(0, flexibleCap-room.flexibleUsed-excessEssentials)
	lastDay := first.AddDate(0, 1, -1).Day()
	daysLeft := lastDay - now.Day() + 1
	if daysLeft < 1 {
		daysLeft = 1
	}
	dayLimit := math.Floor(remaining / float64(daysLeft))
	if income <= 0 {
		flexibleCap = 0
		remaining = 0
		dayLimit = 0
	}
	debt, replayQuestion := replayDebt(d, first, today, minimumDebt, nil)
	replayCosts := scheduled
	var replayReserves [3]float64
	for i := range replayCosts {
		replayReserves[i] = d.Preferences.ReserveFor(incomeByMonth[first.AddDate(0, i-3, 0).Format("2006-01")])
		replayCosts[i] += replayReserves[i] + debt[i] + phuong[i]
	}
	var replay *incomeReplay
	var lowNet, lowAfter *float64
	knownLiving := essentials > 0 || d.Preferences.PlanConfigured
	if lowIncome != nil && knownLiving && !room.Incomplete {
		net := *lowIncome - essentials - minimumDebt - phuongDue - d.Preferences.ReserveFor(*lowIncome)
		lowNet = &net
		after := net - scheduled[0]
		lowAfter = &after
		scenario := replayIncome(incomeByMonth, first, essentials, replayCosts, 0)
		if replayQuestion == "" {
			replay = &scenario
		}
	}
	var noIncome map[string]any
	if room.Forecast != nil && knownLiving {
		net := *room.Cash - room.Saved - room.Due - room.Essentials
		noIncome = incomeStress(d, first, today, net, essentials, stressTrial{})
		if extra := room.StatementExtra - room.EarlyStatementExtra; extra > 0 {
			noIncome["monthEndNetIfStatementsPaid"] = net - extra
			noIncome["cardWarning"] = "Base scenario pays the scheduled minimum. Remaining statement debt may accrue interest."
		}
	}
	goalPlan := room.GoalPlan
	var daily, afterGoals, gap, flexible, fullDaily, fullFlexible *float64
	if room.Spendable != nil && !room.StatementCheck && income > 0 {
		available := min(remaining, *room.Spendable)
		n := math.Floor(available / float64(daysLeft))
		left := max(0, available-goalPlan)
		flexible = &left
		if room.StatementRoom != nil {
			// Apply the additional payment to cash, not to the category cap.
			full := max(0, min(remaining, *room.StatementRoom)-goalPlan)
			perDay := math.Floor(full / float64(daysLeft))
			fullFlexible, fullDaily = &full, &perDay
		}
		after := math.Floor(left / float64(daysLeft))
		short := max(0, goalPlan-available)
		afterGoals, gap = &after, &short
		daily = &n
	} else if room.Spendable != nil && !room.StatementCheck && d.Preferences.PlanConfigured && income == 0 {
		left := max(0, *room.Spendable-goalPlan)
		flexible = &left
		if room.StatementRoom != nil {
			full := max(0, *room.StatementRoom-goalPlan)
			fullFlexible = &full
		}
	}
	// A zero-income month can use existing cash, never an expected deposit.
	// Do not present an unconfigured living allowance as zero.
	var recommendedDaily *float64
	if knownLiving && flexible != nil {
		available := *flexible
		if fullFlexible != nil {
			available = *fullFlexible
		}
		n := math.Floor(available / float64(daysLeft))
		recommendedDaily = &n
	}
	source := "completedMonths"
	sampleMonths := len(historyCount)
	if len(historySum) == 0 {
		sampleMonths = 0
		historySum = keptThisMonth
		source = "currentMonthToDate"
	}
	// Category limits include financing costs like the spending ledger. The
	// overall cash plan already accounts for debt payments separately.
	byDay := map[string]map[string]int64{}
	if len(d.Budgets) > 0 {
		for _, t := range d.SpendingTransactions() {
			if !strings.HasPrefix(t.Date, month) || t.Date > today || t.Spending() == 0 {
				continue
			}
			if byDay[t.Date] == nil {
				byDay[t.Date] = map[string]int64{}
			}
			addBudgetSpend(byDay[t.Date], spendPath(t.Category), int64(t.Spending()))
		}
	}
	spent, activeDays := map[string]int64{}, map[string]int{}
	for _, totals := range byDay {
		for key, amount := range totals {
			spent[key] += amount
			if amount > 0 {
				activeDays[key]++
			}
		}
	}
	caps := budgetDailyLimits(d.Budgets, spent, 1)
	ceiling, overlaps := monthlyBudgetPlan(d, spent)
	var aboveIncome *float64
	if ceiling != nil && (income > 0 || d.Preferences.PlanConfigured) {
		excess := max(0, *ceiling-income)
		aboveIncome = &excess
	}
	purchase := map[string]any{"oneTimeFlexibleCap": flexible, "capIfStatementsPaid": fullFlexible, "categoryUnchecked": true}
	selected := map[string]bool{}
	if len(focus) > 0 && focus[0] != "" {
		matches, shared := matchingBudgets(d.Budgets, focus[0])
		ambiguous := !shared && len(matches) > 1
		var cap *float64
		if flexible != nil && !ambiguous {
			n := *flexible
			cap = &n
		}
		categoryRoom := math.Inf(1)
		for _, b := range matches {
			k := budgetKey(b.Category)
			selected[k] = true
			categoryRoom = min(categoryRoom, caps[k])
		}
		if cap != nil {
			*cap = min(*cap, categoryRoom)
		}
		var fullCap *float64
		if cap != nil && fullFlexible != nil {
			n := min(*cap, *fullFlexible)
			fullCap = &n
		}
		purchase = map[string]any{"capIfStatementsPaid": fullCap, "oneTimeFlexibleCap": cap, "sharedOnly": shared, "ambiguous": ambiguous, "matchedBudgets": len(matches)}
		if len(matches) > 0 && !ambiguous {
			purchase["categoryRoom"] = categoryRoom
		}
	}
	purchase["overallCap"] = flexible
	purchase["overallCapIfStatementsPaid"] = fullFlexible
	limits := []budgetStatus{}
	for _, b := range d.Budgets {
		if !secretChat.MatchString(b.Category) {
			key := budgetKey(b.Category)
			used := float64(spent[key])
			row := budgetStatus{focused: selected[key], Shared: caps[key], Daily: math.Floor(caps[key] / float64(daysLeft)), Category: b.Category, Limit: b.Limit, Remaining: b.Limit - used, ActiveDays: activeDays[key]}
			if flexible != nil {
				limit := min(row.Shared, *flexible)
				row.Purchase = &limit
			}
			// Avoid extrapolating a single bill or the first few days of a month.
			if now.Day() >= 7 && now.Day() < lastDay && row.ActiveDays >= 3 && used > 0 {
				projected := math.Round(used * float64(lastDay) / float64(now.Day()))
				excess := max(0, projected-b.Limit)
				row.Projected, row.Excess = &projected, &excess
			}
			limits = append(limits, row)
		}
	}
	// Keep the requested budget visible without excluding other caps from totals.
	priority := func(row budgetStatus) int {
		if row.focused {
			return 3
		}
		if row.Remaining <= 0 {
			return 2
		}
		if row.Excess != nil && *row.Excess > 0 {
			return 1
		}
		return 0
	}
	sort.SliceStable(limits, func(i, j int) bool {
		a, b := limits[i], limits[j]
		pa, pb := priority(a), priority(b)
		if pa != pb {
			return pa > pb
		}
		if pa == 1 && *a.Excess != *b.Excess {
			return *a.Excess > *b.Excess
		}
		return a.Remaining < b.Remaining
	})
	type category struct {
		Name                     string  `json:"category"`
		HistoricalMonthlyAverage float64 `json:"historicalMonthlyAverage"`
		SpentThisMonth           float64 `json:"spentThisMonth"`
		SuggestedMonthlyLimit    float64 `json:"suggestedMonthlyLimit"`
	}
	var top []category
	allHistorical := 0.0
	for _, value := range historySum {
		allHistorical += math.Max(0, value)
	}
	for name, value := range historySum {
		if value <= 0 || name == "" || secretChat.MatchString(name) {
			continue
		}
		target := 0.0
		if allHistorical > 0 && income > 0 {
			// A single coffee in a new book must not absorb the entire monthly budget.
			observed := value / float64(max(1, sampleMonths))
			target = math.Floor(min(observed, max(0, flexibleCap-goalPlan)*value/allHistorical)/10000) * 10000
		}
		avg := 0.0
		if sampleMonths > 0 {
			avg = math.Round(value / float64(sampleMonths))
		}
		top = append(top, category{Name: name, HistoricalMonthlyAverage: avg, SpentThisMonth: currentSum[name], SuggestedMonthlyLimit: target})
	}
	sort.Slice(top, func(i, j int) bool {
		if historySum[top[i].Name] == historySum[top[j].Name] {
			return top[i].Name < top[j].Name
		}
		return historySum[top[i].Name] > historySum[top[j].Name]
	})
	if len(top) > 6 {
		top = top[:6]
	}
	if top == nil {
		top = []category{}
	}
	cuts := []flexibleRepeat{}
	for _, row := range repeats {
		if row.Count >= 2 {
			cuts = append(cuts, row)
		}
	}
	sort.Slice(cuts, func(i, j int) bool {
		if cuts[i].Total == cuts[j].Total {
			return cuts[i].Category < cuts[j].Category
		}
		return cuts[i].Total > cuts[j].Total
	})
	return map[string]any{
		"repeatedFlexible30d":               cuts[:min(3, len(cuts))],
		"dailyLimitAfterStatementsAndGoals": fullDaily,
		"recommendedDailyLimit":             recommendedDaily, "configuredEssentials": knownLiving,
		"purchaseAdvice":             purchase,
		"nextMonthEstimatedIncluded": room.EarlyEstimated, "estimatedIncluded": room.Estimated,
		"nextMonthDueWithinWeek": room.EarlyDue, "nextMonthPaymentQuestion": room.EarlyQuestion,
		"noIncomeScenario":      noIncome,
		"categoryLimitOverlaps": overlaps, "categoryLimitTotal": ceiling, "categoryLimitsAboveIncome": aboveIncome, "budgetCount": len(d.Budgets),
		"recurringCategoryBudgets": limits[:min(10, len(limits))], "moreBudgets": max(0, len(limits)-10),
		"asOf": today, "currency": "VND", "month": month,
		"monthComparison":                compareMonthSpend(d, now),
		"unpaidCashPlansThroughMonthEnd": bills, "lowIncomeAfterBillsAndGoals": lowAfter,
		"incomeReplay": replay, "replayQuestion": replayQuestion, "debtByMonth": debt, "replayCostsByMonth": replayCosts, "replayReservesByMonth": replayReserves, "phuongByMonth": phuong, "billsAndGoalsByMonth": scheduled,
		"recordedIncomeByMonth": incomeByMonth, "lowestRecordedMonthlyIncome": lowIncome, "lowIncomePlanNet": lowNet, "monthlyBaseExcludingEssentials": base,
		"configuredIncome": income > 0 || d.Preferences.PlanConfigured, "monthlyIncomeAssumed": income,
		"minimumDebtPayments": minimumDebt, "phuongCommitmentThisMonth": phuongDue, "reserveAssumed": reserve, "essentialsAssumed": essentials,
		"estimatedFlexibleMonthlyLimit": flexibleCap, "estimatedFlexibleRemaining": remaining,
		"estimatedFlexibleDailyLimit": dayLimit, "daysLeft": daysLeft,
		"flexiblePurchasesKeptThisMonth": room.flexibleUsed,
		"essentialSpentRecorded":         essentialSpent, "flexibleOrUnclassifiedSpent": flexibleSpent,
		"impulsiveOrEmotionDrivenSpent": impulseSpent, "labeledTransactions": tagged,
		"expenseTransactions": expenses, "completeMonthsWithHistory": len(historyCount),
		"categorySuggestions": top, "suggestionSource": source,
		"cashRoom": room, "dailyLimitWithinCashAndPlan": daily,
		"savingsNeededThroughMonthEnd": goalPlan, "dailyLimitAfterDatedGoals": afterGoals,
		"savingsPlanGap": gap, "overdueGoals": room.overdueGoals, "undatedGoals": room.undated,
		"monthlyNetAfterSpendingAndGoals": room.monthAfterSpending(income-committed-goalPlan, essentials),
		"monthlyPlanShortfall":            max(0, committed-income),
		"flexibleOverspend":               max(0, room.flexibleUsed+excessEssentials-flexibleCap),
		"warning":                         "Read-only advisory estimate. Historic records without behavior tags are treated conservatively as flexible; amounts are self-reported, not bank-verified. No transaction notes or bank credentials are exposed.",
	}
}

// Recompute from the owner's ledger so edits and deletions take effect immediately.
type spendingPattern struct {
	Category string  `json:"category"`
	Count    int     `json:"count90d"`
	Average  float64 `json:"averageVND"`
	Recent   float64 `json:"total30dVND"`
	Prior    float64 `json:"prior30dVND"`
}

func spendingPatterns(d finance.Data, now time.Time) []spendingPattern {
	day := func(n int) string { return now.AddDate(0, 0, -n).Format("2006-01-02") }
	today, start, recent, prior := day(0), day(89), day(29), day(59)
	byCategory := map[string]spendingPattern{}
	items := d.SpendingTransactions()
	refunds := refundsThrough(items, today)
	labels := coachLabels(items, start, today)
	for _, row := range items {
		net := row.Amount - refunds[row.ID]
		if row.Type != "expense" || net <= 0 || row.Date < start || row.Date > today || row.Category == "" {
			continue
		}
		name := labels[row.Category]
		v := byCategory[name]
		v.Category = name
		v.Count++
		v.Average += net
		if row.Date >= recent {
			v.Recent += net
		} else if row.Date >= prior {
			v.Prior += net
		}
		byCategory[name] = v
	}
	var top []spendingPattern
	for _, v := range byCategory {
		if v.Count < 2 || v.Average <= 0 {
			continue
		}
		v.Average = math.Round(v.Average / float64(v.Count))
		top = append(top, v)
	}
	sort.Slice(top, func(i, j int) bool {
		if top[i].Count == top[j].Count {
			return top[i].Category < top[j].Category
		}
		return top[i].Count > top[j].Count
	})
	return top[:min(len(top), 6)]
}

var monthComparisonQuestion = regexp.MustCompile(`^(?:so sánh (?:chi tiêu|tổng chi) tháng này (?:và|với) (?:cùng kỳ )?tháng trước|tháng này (?:tôi |mình )?(?:đã )?(?:chi|tiêu|chi tiêu) (?:nhiều hơn|ít hơn|so với) (?:cùng kỳ )?tháng trước (?:bao nhiêu|thế nào))$`)

func compareMonthSpend(d finance.Data, now time.Time) string {
	now = now.In(spendZone)
	first := now.AddDate(0, 0, 1-now.Day())
	prev := first.AddDate(0, -1, 0)
	days := min(now.Day(), first.AddDate(0, 0, -1).Day())
	var totals [2]float64
	var recorded [2]bool
	deltas := map[string]float64{}
	rows := d.SpendingTransactions()
	for i, start := range []time.Time{prev, first} {
		from, to := start.Format(time.DateOnly), start.AddDate(0, 0, days-1).Format(time.DateOnly)
		for _, t := range rows {
			if t.Date < from || t.Date > to || t.Spending() == 0 {
				continue
			}
			recorded[i] = true
			totals[i] += t.Spending()
			if !secretChat.MatchString(t.Category) {
				path := spendPath(t.Category)
				if i == 0 {
					deltas[path[0]] -= t.Spending()
				} else {
					deltas[path[0]] += t.Spending()
				}
			}
		}
	}
	text := fmt.Sprintf("Chi ròng %d ngày đầu tháng theo sổ · %s: %s · %s: %s.", days, first.Format("01/2006"), vnd(totals[1]), prev.Format("01/2006"), vnd(totals[0]))
	if !recorded[0] || !recorded[1] {
		return text + " Chưa đủ dữ liệu hai kỳ để so sánh. Bạn đã ghi đủ các khoản chưa?"
	}
	diff := totals[1] - totals[0]
	switch {
	case diff > 0:
		text += " Tăng " + vnd(diff) + "."
	case diff < 0:
		text += " Giảm " + vnd(-diff) + "."
	default:
		text += " Tổng chi không đổi."
	}
	var top string
	for name, n := range deltas {
		if n > 0 && (n > deltas[top] || n == deltas[top] && name < top) {
			top = name
		}
	}
	if top != "" {
		text += " Nhóm tăng nhiều nhất: " + spendLabel(top) + " · tăng " + vnd(deltas[top]) + "."
	}
	return text
}

var planQuestion = regexp.MustCompile(`^(cú ơi,? )?(lập|gợi ý|lên|chia) (giúp (mình|tôi) )?ngân sách (sinh hoạt )?(cho )?tháng này( giúp (mình|tôi))?$`)

const planIncome = "Để lập ngân sách tháng này, bạn dự kiến thực nhận bao nhiêu tiền, không tính tiền vay?"
const planLiving = "Trong ngân sách tháng này, bạn cần bao nhiêu cho sinh hoạt thiết yếu ngoài các hóa đơn đã lên lịch?"
const planReserve = "Tháng này bạn muốn để riêng bao nhiêu dự phòng ngoài các mục tiêu tiết kiệm? Nếu không cần, bạn trả lời 0 đồng nhé."
const planPending = "Chưa thể đề xuất mức chi mỗi ngày. Khi biết tổng tiền nhà, hóa đơn và nợ còn thiếu, bạn nhắn số tiền hoặc “Không có” nhé."
const planUnlisted = "Ngoài phần sinh hoạt vừa tính, từ nay đến cuối tháng bạn còn phải trả bao nhiêu tiền nhà, hóa đơn hoặc nợ chưa ghi? Bạn có thể trả lời tổng tiền, “Không có” hoặc “Chưa rõ”."
const planCash = "Để tính thêm mức chi mỗi ngày, bạn đang có bao nhiêu tiền mặt và tiền trong tài khoản?"

const incomeReferenceTitle = "Thu nhập tham khảo"
const livingReferenceTitle = "Sinh hoạt thiết yếu tham khảo"

var acceptReference = regexp.MustCompile(`^(?:(?:cứ |thử )?(?:lấy|dùng|chọn|tính theo) (?:mức|số) (?:đó|này|đấy|gợi ý|tham khảo)(?: đi| nhé)?|đồng ý|ok|được|ừ)$`)

var planAdjustment = regexp.MustCompile(`^(?:tính thử|thử|tính lại với|sửa trong bản tính|nhầm,?) (thu nhập(?: dự kiến)?|sinh hoạt(?: thiết yếu)?|dự phòng|hóa đơn chưa ghi|khoản chưa ghi|tiền còn phải trả chưa ghi) (?:là |thành |còn )?(.+)$`)

var reservePercent = regexp.MustCompile(`^(?:dự phòng |để riêng )?(100|[1-9]?[0-9]) ?%(?: thu nhập)?$`)

func planAnswers(messages []aiMessage) map[string]float64 {
	answers, _ := monthlyPlanThread(messages)
	return answers
}

func monthlyPlanThread(messages []aiMessage) (map[string]float64, []string) {
	return resumeMonthlyPlan(messages, nil)
}

func resumeMonthlyPlan(messages []aiMessage, prior map[string]float64) (map[string]float64, []string) {
	answers := map[string]float64{}
	var prompts []string
	for i := len(messages) - 1; i >= 0; i -= 2 {
		if prior != nil && i == len(messages)-3 {
			// The model supplied the previous assumptions, not a fixed sequence of prompts.
			return mergeBudgetTrial(prior, answers), prompts
		}
		q := normalizedQuestion(messages[i].Content)
		if q == "tính lại ngân sách với số liệu mới" && messages[i].Role == "user" {
			answers["recalculate"] = 1
			slices.Reverse(prompts)
			return answers, prompts
		}
		if planQuestion.MatchString(q) {
			slices.Reverse(prompts)
			return answers, prompts
		}
		if i < 2 || messages[i].Role != "user" || messages[i-1].Role != "assistant" || strings.ContainsAny(messages[i].Content, "?？") {
			break
		}
		key := messages[i-1].Content
		if strings.HasSuffix(key, installmentPrompt) && (q == "chưa trả" || q == "chưa" || q == "chưa thanh toán") {
			prompts = append(prompts, key)
			continue
		}
		if strings.HasSuffix(key, planLiving) || strings.HasSuffix(key, planIncome) {
			if acceptReference.MatchString(q) {
				title, rest, found := strings.Cut(key, ": **")
				value, _, closed := strings.Cut(rest, "**")
				if !found || !closed || title != incomeReferenceTitle && title != livingReferenceTitle {
					return nil, nil
				}
				q = value
			}
			if strings.HasSuffix(key, planIncome) {
				key = planIncome
			} else {
				key = planLiving
			}
		}
		if strings.HasSuffix(key, planUnlisted) || strings.HasSuffix(key, planPending) {
			key = planUnlisted
		}
		if edit := planAdjustment.FindStringSubmatch(q); edit != nil && (strings.HasPrefix(key, "Ngân sách linh hoạt cả tháng:") || key == planUnlisted || key == planIncome || key == planLiving || key == planReserve) {
			switch edit[1] {
			case "thu nhập", "thu nhập dự kiến":
				key = planIncome
			case "sinh hoạt", "sinh hoạt thiết yếu":
				key = planLiving
			case "dự phòng":
				key = planReserve
			case "hóa đơn chưa ghi", "khoản chưa ghi", "tiền còn phải trả chưa ghi":
				key = planUnlisted
			}
			q = edit[2]
		}
		if key == planUnlisted {
			if _, answered := answers[planUnlisted]; !answered {
				switch q {
				case "không có", "không", "không còn":
					answers[planUnlisted] = 0
				case "chưa rõ", "chưa biết":
					answers[planUnlisted] = -1
				default:
					n, ok := chatVND(q, true)
					if !ok {
						return nil, nil
					}
					answers[planUnlisted] = n
				}
			}
			continue
		}
		// Walk newest first: a correction replaces the old amount or percentage.
		if key == planReserve {
			_, fixed := answers[planReserve]
			_, percent := answers["reservePercent"]
			if match := reservePercent.FindStringSubmatch(q); match != nil {
				if !fixed && !percent {
					pct, _ := strconv.Atoi(match[1])
					answers["reservePercent"] = float64(pct)
				}
				continue
			}
		}
		if key == planIncome && (q == "không có thu nhập" || q == "tháng này không có thu nhập") {
			q = "0 đồng"
		}
		n, ok := chatVND(q, true)
		if !ok {
			break
		}
		if strings.HasSuffix(key, planCash) {
			key = planCash
		}
		if key != planIncome && key != planLiving && key != planReserve && key != planCash {
			break
		}
		if _, percent := answers["reservePercent"]; percent && key == planReserve {
			continue
		}
		if _, exists := answers[key]; !exists {
			answers[key] = n
		}
	}
	return nil, nil
}

// Signed room under the income plan, distinct from cash currently on hand.
func (r cashRoom) monthAfterSpending(net, essentials float64) float64 {
	return net - r.flexibleUsed - max(0, r.EssentialUsed-essentials)
}

func (r cashRoom) monthBeforeGoals(p finance.Preferences, debt, phuong float64) float64 {
	return p.MonthlyIncome - p.Essentials - p.Reserve - debt - phuong - r.unpaidBills - r.PaidBills
}

const planDeficit = "Thiếu theo kế hoạch"

func compareMonthlyPlans(old, next *financeCard) string {
	short := func(c *financeCard) float64 {
		var total float64
		for _, row := range c.Rows {
			if row.Label == planDeficit || row.Label == "Vượt trần linh hoạt" {
				total += row.Amount
			}
		}
		return total
	}
	before, after := short(old), short(next)
	switch {
	case before > 0 && after == 0:
		return "Đã bù đủ " + vnd(before) + " còn thiếu trong phương án trước. "
	case before == 0 && after > 0:
		return "Phương án mới thiếu " + vnd(after) + " so với thu nhập dự kiến. "
	case before > after:
		return "Khoản thiếu giảm " + vnd(before-after) + ", còn thiếu " + vnd(after) + ". "
	case after > before:
		return "Khoản thiếu tăng " + vnd(after-before) + ", lên " + vnd(after) + ". "
	case *next.Amount > *old.Amount:
		return "Ngân sách linh hoạt tăng " + vnd(*next.Amount-*old.Amount) + " so với lần tính trước. "
	case *next.Amount < *old.Amount:
		return "Ngân sách linh hoạt giảm " + vnd(*old.Amount-*next.Amount) + " so với lần tính trước. "
	}
	return ""
}

func incomeReference(d finance.Data, now time.Time) aiProposal {
	now = now.In(spendZone)
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)
	low := r["lowestRecordedMonthlyIncome"].(*float64)
	if low == nil {
		return aiProposal{Message: planIncome}
	}
	months := r["recordedIncomeByMonth"].(map[string]float64)
	first := now.AddDate(0, 0, 1-now.Day())
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: now.Format(time.DateOnly),
		Title: incomeReferenceTitle, Status: "Chỉ tính thử", Amount: low,
		Detail: "Cú gợi ý mức thu thấp nhất của 3 tháng đã kết thúc, không tính tiền vay và tiền hoàn. Đây không phải khoản thu chắc chắn. " + planIncome}
	for i := 3; i > 0; i-- {
		m := first.AddDate(0, -i, 0)
		c.Rows = append(c.Rows, cardRow{Label: m.Format("01/2006"), Amount: months[m.Format("2006-01")]})
	}
	return reportReply(c)
}

func livingReference(d finance.Data, now time.Time) aiProposal {
	now = now.In(spendZone)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, spendZone)
	start := first.AddDate(0, -3, 0).Format(time.DateOnly)
	today := now.Format(time.DateOnly)
	bills := map[string]bool{}
	for _, p := range d.CashPlans {
		if p.Direction == "out" && p.LinkedTransactionID != "" {
			bills[p.LinkedTransactionID] = true
		}
	}
	refunds := refundsThrough(d.Transactions, today)
	byMonth := map[string]float64{}
	for _, t := range d.Transactions {
		if t.Date >= start && t.Date <= today && t.Need == "essential" && t.Spending() > 0 && !bills[t.ID] {
			byMonth[t.Date[:7]] += t.Amount - refunds[t.ID]
		}
	}
	var rows []cardRow
	var total float64
	for i := 3; i > 0; i-- {
		m := first.AddDate(0, -i, 0)
		if n := byMonth[m.Format("2006-01")]; n > 0 {
			rows = append(rows, cardRow{Label: m.Format("01/2006"), Amount: n})
			total += n
		}
	}
	if len(rows) < 2 {
		return aiProposal{Message: planLiving}
	}
	amount := math.Ceil(total / float64(len(rows)))
	detail := fmt.Sprintf("Trung bình %d tháng có ghi chi thiết yếu trong 3 tháng gần nhất, đã trừ tiền hoàn và bỏ hóa đơn theo lịch.", len(rows))
	if current := byMonth[today[:7]]; current > amount {
		amount = current
		detail += " Tháng này bạn đã chi cao hơn trung bình, nên Cú lấy số đã chi làm mức tối thiểu."
		rows = append(rows, cardRow{Label: "Đã chi tháng này", Amount: current})
	}
	return reportReply(financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: today,
		Title: livingReferenceTitle, Status: "Chỉ tính thử", Amount: &amount, Rows: rows, Detail: detail + " " + planLiving})
}

func mergeBudgetTrial(prior, answers map[string]float64) map[string]float64 {
	merged := maps.Clone(prior)
	if _, fixed := answers[planReserve]; fixed {
		delete(merged, "reservePercent")
	}
	if _, percent := answers["reservePercent"]; percent {
		delete(merged, planReserve)
	}
	maps.Copy(merged, answers)
	return merged
}

func budgetTrial(d finance.Data, now time.Time, args map[string]any) (aiProposal, bool) {
	return budgetTrialWithPrior(d, now, args, nil, nil)
}

func reviseHousehold(prior, changes map[string]any) (map[string]any, bool) {
	if prior["view"] != "household" || changes["continueHousehold"] != true {
		return nil, false
	}
	next := maps.Clone(prior)
	for _, group := range [][]string{{"trialSaving", "savingPercent", "savingTarget"}, {"noIncomeMonths", "incomeOverrides"}} {
		changed := false
		for _, key := range group {
			if _, set := changes[key]; !set {
				continue
			}
			if changed {
				return nil, false
			}
			changed = true
			for _, old := range group {
				delete(next, old)
			}
		}
	}
	for k, v := range changes {
		switch k {
		case "continueHousehold", "addCosts":
		case "view":
			if v != "household" {
				return nil, false
			}
		case "openingCash", "noIncomeMonths", "incomeOverrides", "trialIncome", "trialSaving", "savingPercent", "savingTarget", "planMonths":
			next[k] = v
		case "monthlyCosts":
			rows, _ := prior[k].([]any)
			updates, _ := v.([]any)
			if len(updates) == 0 || len(updates) > len(rows) {
				return nil, false
			}
			rows = slices.Clone(rows)
			index := map[string]int{}
			for i, item := range rows {
				row, _ := item.(map[string]any)
				label, _ := row["label"].(string)
				index[label] = i
			}
			for _, item := range updates {
				row, _ := item.(map[string]any)
				label, _ := row["label"].(string)
				i, ok := index[label]
				if !ok || len(row) < 2 {
					return nil, false
				}
				old, _ := rows[i].(map[string]any)
				updated := maps.Clone(old)
				maps.Copy(updated, row)
				rows[i] = updated
				delete(index, label)
			}
			next[k] = rows
		default:
			return nil, false
		}
	}
	if raw, exists := changes["addCosts"]; exists {
		additions, _ := raw.([]any)
		rows, _ := next["monthlyCosts"].([]any)
		if len(additions) == 0 || len(rows)+len(additions) > 15 {
			return nil, false
		}
		// The combined plan goes through householdTrial, including duplicate label checks.
		next["monthlyCosts"] = append(slices.Clip(rows), additions...)
	}
	return next, true
}

func householdProjection(now time.Time, args map[string]any) (aiProposal, bool) {
	months, _ := args["planMonths"].(float64)
	if months < 1 || months > 12 || math.Trunc(months) != months {
		return aiProposal{}, false
	}
	opening, valid := args["openingCash"].(float64)
	if _, set := args["openingCash"]; set && (!valid || opening < 0 || opening > 9e15 || math.Trunc(opening) != opening) {
		return aiProposal{}, false
	}
	base := maps.Clone(args)
	for _, k := range []string{"openingCash", "planMonths", "noIncomeMonths", "incomeOverrides", "savingTarget"} {
		delete(base, k)
	}
	costs, _ := args["monthlyCosts"].([]any)
	if len(costs) > 15 {
		return aiProposal{}, false
	}
	starts, expires := make([]float64, len(costs)), make([]float64, len(costs))
	flat := make([]any, len(costs))
	for i, item := range costs {
		row, _ := item.(map[string]any)
		copyRow := maps.Clone(row)
		expires[i] = months
		if raw, exists := row["throughMonth"]; exists {
			end, _ := raw.(float64)
			if end < 1 || end > months || math.Trunc(end) != end {
				return aiProposal{}, false
			}
			expires[i] = end
			delete(copyRow, "throughMonth")
		}
		if raw, exists := row["fromMonth"]; exists {
			start, _ := raw.(float64)
			if start < 1 || start > expires[i] || math.Trunc(start) != start {
				return aiProposal{}, false
			}
			starts[i] = start
			delete(copyRow, "fromMonth")
		}
		flat[i] = copyRow
	}
	base["monthlyCosts"] = flat
	checked, ok := householdTrial(now, base)
	if !ok {
		return aiProposal{}, false
	}
	if _, zero := args["noIncomeMonths"]; zero {
		if _, other := args["incomeOverrides"]; other {
			return aiProposal{}, false
		}
	}
	overrides := map[float64]float64{}
	for _, field := range []string{"noIncomeMonths", "incomeOverrides"} {
		raw, exists := args[field]
		if !exists {
			continue
		}
		list, ok := raw.([]any)
		if !ok || len(list) > int(months) {
			return aiProposal{}, false
		}
		for _, v := range list {
			amount := 0.0
			if field == "incomeOverrides" {
				row, _ := v.(map[string]any)
				amount, ok = row["amount"].(float64)
				if !ok || len(row) != 2 || amount < 0 || amount > 9e15 || math.Trunc(amount) != amount {
					return aiProposal{}, false
				}
				v = row["month"]
			}
			m, _ := v.(float64)
			if _, duplicate := overrides[m]; duplicate || m < 1 || m > months || math.Trunc(m) != m {
				return aiProposal{}, false
			}
			overrides[m] = amount
		}
	}
	target, hasTarget := args["savingTarget"].(float64)
	if _, exists := args["savingTarget"]; exists && (!hasTarget || target < 0 || target > 9e15 || math.Trunc(target) != target || args["trialSaving"] != nil || args["savingPercent"] != nil) {
		return aiProposal{}, false
	}
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: checked.report.Date, Status: fmt.Sprintf("Tính thử %.0f tháng", months)}
	var available, goals, firstGap, firstUnfunded, monthlyAdjustment, peakGap, peakMonth float64
	var flexible, beforeSaving []float64
	for m := 1.0; m <= months; m++ {
		income := checked.report.Rows[0].Amount
		if replacement, exists := overrides[m]; exists {
			income = replacement
		}
		expense := 0.0
		for i, end := range expires {
			if m >= starts[i] && m <= end {
				expense += checked.report.Rows[i+1].Amount
			}
		}
		save, _ := args["trialSaving"].(float64)
		if pct, ok := args["savingPercent"].(float64); ok {
			save = finance.PercentReserve(income, int(pct))
		}
		if hasTarget {
			save = float64(int64(target) / int64(months))
			if int64(m) <= int64(target)%int64(months) {
				save++
			}
		}
		if math.Abs(available+(income-expense)) > 9e15 || goals+save > 9e15 || income-expense-save < -9e15 {
			return aiProposal{}, false
		}
		available += income - expense
		goals += save
		if available-goals < -9e15 {
			return aiProposal{}, false
		}
		balance := opening + (available - goals)
		if opening+available > 9e15 {
			return aiProposal{}, false
		}
		// Cap cumulative contributions at the planned amount and cash before saving.
		flexible = append(flexible, goals+min(0, balance))
		beforeSaving = append(beforeSaving, opening+available)
		if balance < 0 {
			if firstUnfunded == 0 {
				firstUnfunded = m
			}
			if -balance > peakGap {
				peakGap, peakMonth = -balance, m
			}
			// A fixed net adjustment must cover every prefix, not just the final balance.
			monthlyAdjustment = max(monthlyAdjustment, math.Ceil(-balance/m))
		}
		if firstGap == 0 && income-expense-save < 0 {
			firstGap = m
		}
		c.Rows = append(c.Rows, cardRow{fmt.Sprintf("Tháng %.0f", m), income - expense - save, fmt.Sprintf("Thu %s · Chi %s · Để dành %s", vnd(income), vnd(expense), vnd(save))})
	}
	// Work backwards so each deficit uses the nearest prior surplus only once.
	c.HouseholdHold = make([]float64, len(c.Rows))
	for i := len(c.Rows) - 1; i >= 0; i-- {
		row := &c.Rows[i]
		hold := min(max(0, row.Amount), c.OpeningBuffer)
		if hold > 0 {
			c.HouseholdHold[i] = hold
			row.Detail += " · Giữ lại " + vnd(hold) + " từ phần dư để bù kỳ sau"
		}
		c.OpeningBuffer = max(0, c.OpeningBuffer-row.Amount)
		if c.OpeningBuffer > 9e15 {
			return aiProposal{}, false
		}
	}
	used := min(opening, c.OpeningBuffer)
	c.OpeningBuffer -= used
	net := opening + (available - goals)
	c.HouseholdNet = &net
	amount := math.Abs(net)
	c.Amount = &amount
	c.Title = "Còn lại cuối kỳ"
	if net < 0 {
		c.Title = "Thiếu cuối kỳ"
	}
	c.Detail = fmt.Sprintf("Nếu giữ lại toàn bộ phần dư, thu trừ chi cả kỳ là %s. Mục tiêu để dành: %s.", vnd(available), vnd(goals))
	if opening > 0 {
		c.Detail += fmt.Sprintf(" Tiền đầu kỳ %s đã tính vào số cuối kỳ, cần dùng %s để bù các tháng thiếu.", vnd(opening), vnd(used))
	}
	if firstGap > 0 && c.OpeningBuffer == 0 && used == 0 {
		c.Detail += fmt.Sprintf(" Từ tháng %.0f cần dùng phần dư trước đó. Đừng coi toàn bộ tiền dư từng tháng là tiền có thể tiêu.", firstGap)
	}
	if c.OpeningBuffer > 0 {
		c.Detail += fmt.Sprintf(" Với %s đầu kỳ, đến tháng %.0f sẽ thiếu tiền. Cần bổ sung %s từ đầu kỳ. Không cộng khoản này vào phần thiếu cuối kỳ.", vnd(opening), firstUnfunded, vnd(c.OpeningBuffer))
		if peakMonth > 1 && monthlyAdjustment < c.OpeningBuffer {
			c.Detail += fmt.Sprintf(" Hoặc tăng phần dư sau tiết kiệm ít nhất %s mỗi tháng từ tháng 1 đến hết tháng %.0f và giữ lại để bù thiếu.", vnd(monthlyAdjustment), peakMonth)
		}
		if goals > 0 {
			// Savings stay locked: each earlier ceiling must respect all later shortfalls.
			for i := len(flexible) - 2; i >= 0; i-- {
				flexible[i] = min(flexible[i], flexible[i+1])
			}
			total := flexible[len(flexible)-1]
			if flexible[0] < 0 {
				c.Detail += " Vẫn thiếu " + vnd(-flexible[0]) + " ngay cả khi tạm ngừng tiết kiệm."
			} else if total == 0 {
				c.Detail += " Nếu tạm ngừng tiết kiệm, bạn vừa đủ trang trải các khoản đã nêu."
			} else {
				for i := len(flexible) - 1; i >= 0; i-- {
					beforeSaving[i] -= flexible[i]
					if i > 0 {
						flexible[i] -= flexible[i-1]
					}
				}
				c.FlexibleBalance = beforeSaving
				c.FlexibleSaving = flexible
				c.Detail += " Nếu được đổi lịch, giữ phần dư cho các tháng sau và góp tổng " + vnd(total) + " mà không cần thêm tiền."
				if total < goals {
					c.Detail += " Còn cách mục tiêu " + vnd(goals-total) + "."
				}
				for i, n := range flexible {
					c.Rows[i].Detail += " · Phương án khác: góp " + vnd(n) + ", còn cuối tháng " + vnd(c.FlexibleBalance[i])
				}
			}
		}
	}
	c.Detail += " Chỉ tính các khoản đã nêu, chưa thay đổi sổ."
	reply := reportReply(c)
	reply.snapshot.Household = args
	return reply, true
}

// Deliberately has no ledger input: the quoted costs may already exist in the book.
func householdTrial(now time.Time, args map[string]any) (aiProposal, bool) {
	income, ok := args["trialIncome"].(float64)
	costs, _ := args["monthlyCosts"].([]any)
	goal, saving := args["trialSaving"]
	rawPercent, percentage := args["savingPercent"]
	if !ok || income < 0 || income > 9e15 || math.Trunc(income) != income || len(costs) == 0 || len(costs) > 15 || len(args) != 3 && !((saving || percentage) && len(args) == 4) {
		return aiProposal{}, false
	}
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: now.In(spendZone).Format(time.DateOnly), Status: "Tính thử mỗi tháng", Detail: "Chỉ tính các khoản bạn nêu, chưa đối chiếu số dư hay thay đổi sổ."}
	c.Rows = []cardRow{{"Thu nhập", income, ""}}
	seen := map[string]bool{}
	total := 0.0
	if percentage {
		pct, valid := rawPercent.(float64)
		if !valid || saving || pct < 0 || pct > 100 || math.Trunc(pct) != pct {
			return aiProposal{}, false
		}
		goal = finance.PercentReserve(income, int(pct))
	}
	if saving || percentage {
		costs = append(slices.Clip(costs), map[string]any{"label": "Tiết kiệm", "amount": goal})
	}
	for _, item := range costs {
		row, _ := item.(map[string]any)
		if len(row) != 2 {
			return aiProposal{}, false
		}
		label, _ := row["label"].(string)
		label = strings.Join(strings.Fields(label), " ")
		key := strings.ToLower(label)
		n, ok := row["amount"].(float64)
		if !ok || n < 0 || n > 9e15-total || math.Trunc(n) != n || label == "" || len([]rune(label)) > 60 || secretChat.MatchString(label) || seen[key] {
			return aiProposal{}, false
		}
		seen[key] = true
		total += n
		c.Rows = append(c.Rows, cardRow{label, n, ""})
	}
	if percentage {
		c.Rows[len(c.Rows)-1].Detail = fmt.Sprintf("%.0f%% thu nhập", rawPercent)
	}
	left := income - total
	c.HouseholdNet = &left
	c.Title = "Còn lại mỗi tháng"
	if left < 0 {
		c.Title = "Thiếu mỗi tháng"
		if percentage {
			c.Detail = "Với thu nhập hiện tại, cần giảm chi " + vnd(-left) + "/tháng để giữ tỷ lệ tiết kiệm. " + c.Detail
		} else {
			c.Detail = "Cần giảm chi hoặc tăng thu ít nhất " + vnd(-left) + " mỗi tháng để cân đối. " + c.Detail
		}
		if target, ok := goal.(float64); ok && target > 0 {
			c.Detail = "Nếu giữ nguyên các khoản chi đã nêu, mức có thể dành ra là " + vnd(max(0, target+left)) + "/tháng. " + c.Detail
		}
	}
	magnitude := math.Abs(left)
	c.Amount = &magnitude
	reply := reportReply(c)
	reply.snapshot.Household = args
	return reply, true
}

func budgetTrialWithPrior(d finance.Data, now time.Time, args map[string]any, prior map[string]float64, bills []float64) (aiProposal, bool) {
	if args["view"] == "household" {
		if _, project := args["planMonths"]; project {
			return householdProjection(now, args)
		}
		return householdTrial(now, args)
	}
	if args["view"] == "extraDebt" {
		return extraDebtTrial(d, now, args)
	}
	if raw, edit := args["replaceBill"]; edit {
		change, _ := raw.(map[string]any)
		from, _ := change["from"].(float64)
		to, _ := change["to"].(float64)
		if _, full := args["unlistedBills"]; full || args["continueTrial"] != true || len(change) != 2 || from <= 0 || to <= 0 {
			return aiProposal{}, false
		}
		values := make([]any, len(bills))
		matches := 0
		for i, amount := range bills {
			values[i] = amount
			if amount == from {
				values[i] = to
				matches++
			}
		}
		if matches != 1 {
			return aiProposal{}, false
		}
		args = maps.Clone(args)
		delete(args, "replaceBill")
		args["unlistedBills"] = values
	}
	fields := map[string]string{"reservePercent": "reservePercent", "trialIncome": planIncome, "trialEssentials": planLiving, "trialReserve": planReserve, "trialCash": planCash, "unlistedBills": planUnlisted}
	answers := map[string]float64{}
	for key, raw := range args {
		if key == "continueTrial" {
			continue
		}
		prompt, ok := fields[key]
		if !ok {
			return aiProposal{}, false
		}
		values := []any{raw}
		if key == "unlistedBills" {
			bills = nil
			if raw == nil && args["continueTrial"] == true {
				answers[planUnlisted] = -1
				continue
			}
			values, ok = raw.([]any)
			if !ok || len(values) > 50 {
				return aiProposal{}, false
			}
		}
		var total float64
		for _, v := range values {
			n, ok := v.(float64)
			if !ok || n < 0 || n != math.Trunc(n) || n > 9e15-total {
				return aiProposal{}, false
			}
			if key == "unlistedBills" {
				bills = append(bills, n)
			}
			total += n
		}
		answers[prompt] = total
	}
	if pct, ok := answers["reservePercent"]; ok {
		if _, fixed := answers[planReserve]; fixed || pct > 100 {
			return aiProposal{}, false
		}
	}
	if reuse, ok := args["continueTrial"]; ok {
		if reuse != true || prior == nil {
			return aiProposal{}, false
		}
		answers = mergeBudgetTrial(prior, answers)
	}
	// Apply the explicit scenario balance in this copy, even if the ledger has one.
	if _, ok := answers[planCash]; ok {
		d.CashOpening = nil
	}
	reply := monthlyPlanReply(d, now, answers)
	reply.snapshot.Bills = bills
	reply.trial = answers
	return reply, true
}

func monthlyPlanReply(d finance.Data, now time.Time, answers map[string]float64, prompts ...string) aiProposal {
	p := &d.Preferences
	if _, fixed := answers[planReserve]; !fixed && p.ReservePercent > 0 && answers["recalculate"] != 1 {
		if _, explicit := answers["reservePercent"]; !explicit {
			answers = mergeBudgetTrial(map[string]float64{"reservePercent": float64(p.ReservePercent)}, answers)
		}
	}
	for _, item := range []struct {
		prompt string
		value  *float64
	}{{planIncome, &p.MonthlyIncome}, {planLiving, &p.Essentials}, {planReserve, &p.Reserve}} {
		if pct, ok := answers["reservePercent"]; ok && item.prompt == planReserve {
			p.ReservePercent = int(pct)
			p.Reserve = finance.PercentReserve(p.MonthlyIncome, int(pct))
		} else if n, ok := answers[item.prompt]; ok {
			*item.value = n
			if item.prompt == planReserve {
				p.ReservePercent = 0
			}
		} else if answers["recalculate"] == 1 || *item.value == 0 && !p.PlanConfigured {
			if item.prompt == planIncome {
				return incomeReference(d, now)
			}
			if item.prompt == planLiving {
				return livingReference(d, now)
			}
			return aiProposal{Message: item.prompt}
		}
	}
	if cash, ok := answers[planCash]; ok {
		d = withTrialCash(d, now, &cash)
	}
	// Reserve the full trial amount now; the user has not supplied due dates.
	unlisted, answered := answers[planUnlisted]
	if unlisted > 0 {
		d.CashPlans = append(slices.Clone(d.CashPlans), finance.CashPlan{ID: "trial-unlisted", Title: "Khoản cần giữ lại", Direction: "out", Amount: unlisted, DueDate: now.In(spendZone).Format("2006-01-02"), Status: "planned"})
	}
	// Only the user's recurring reserve belongs in the editable settings row.
	reserve := p.Reserve
	var arrears []cardRow
	if len(prompts) > 0 {
		var question string
		d, arrears, question = reconcileArrears(d, now.In(spendZone), prompts)
		if question != "" {
			return aiProposal{Message: question}
		}
	}
	r := mcpFinanceOutputAt(d, "analyze_spending_behavior", now).(map[string]any)
	room := r["cashRoom"].(cashRoom)
	if room.Incomplete {
		return aiProposal{Message: room.question}
	}
	debt, phuong := r["monthlyDebtAllocation"].(float64), r["phuongCommitmentThisMonth"].(float64)
	net := room.monthBeforeGoals(*p, debt, phuong) - room.GoalPlan
	limit := max(0, net)
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: r["asOf"].(string), Title: "Ngân sách linh hoạt cả tháng", Amount: &limit, Status: "Tính thử"}
	c.Rows = []cardRow{{"Thu nhập dự kiến", p.MonthlyIncome, "Không gồm tiền vay"}, {"Sinh hoạt thiết yếu", p.Essentials, "Ngoài hóa đơn"}, {"Dự phòng", reserve, ""}}
	c.Rows = append(c.Rows, arrears...)
	if pct, ok := answers["reservePercent"]; ok {
		c.ReservePercent = int(pct)
		c.Rows[2].Detail = fmt.Sprintf("%.0f%% thu nhập dự kiến", pct)
	}
	cardCosts := r["cardCostsPaidThisMonth"].(float64)
	for _, row := range []cardRow{{"Nợ và phường", debt + phuong - cardCosts, "Vay đã trả và còn đến hạn, thẻ chỉ tính phần còn theo lịch"}, {"Lãi và phí thẻ đã trả", cardCosts, "Gồm phí đáo thẻ, không gồm gốc"}, {"Hóa đơn", room.unpaidBills + room.PaidBills, "Đã trả sau hoàn tiền và còn phải trả, gồm quá hạn"}, {"Góp mục tiêu", room.GoalPlan, "Các mục tiêu có hạn từ hôm nay"}} {
		if row.Amount > 0 {
			c.Rows = append(c.Rows, row)
		}
	}
	c.Detail = "Chỉ tính thử, chưa đổi sổ."
	used := r["flexiblePurchasesKeptThisMonth"].(float64)
	excess := max(0, room.EssentialUsed-p.Essentials)
	remaining := limit - used - excess
	if used > 0 {
		c.Rows = append(c.Rows, cardRow{"Đã chi linh hoạt", used, "Sau hoàn tiền, gồm chi chưa phân loại"})
	}
	if excess > 0 {
		c.Rows = append(c.Rows, cardRow{"Sinh hoạt vượt dự tính", excess, "Trừ vào phần linh hoạt"})
	}
	if remaining < 0 {
		c.Rows = append(c.Rows, cardRow{"Vượt trần linh hoạt", -remaining, "Tạm dừng khoản chưa cần thiết"})
	} else if remaining < limit {
		c.Rows = append(c.Rows, cardRow{"Còn theo kế hoạch", remaining, "Từ hôm nay đến cuối tháng"})
	}
	// Reducing a future contribution cannot undo purchases already made.
	if shortfall := -room.monthAfterSpending(net, p.Essentials); shortfall > 0 {
		if net < 0 {
			c.Rows = append(c.Rows, cardRow{planDeficit, -net, ""})
			if remaining < 0 {
				c.Detail += " Tính cả phần vượt trần linh hoạt, tháng này thiếu " + vnd(shortfall) + "."
			}
		}
		c.Status = planDeficit
		// A percentage reserve rises with income; only the unreserved part covers costs.
		if pct, ok := answers["reservePercent"]; ok && pct == 100 {
			c.Detail += " Để riêng 100% thu nhập thì không còn tiền cho các khoản bắt buộc. Hãy thử tỷ lệ thấp hơn."
		} else {
			required := p.MonthlyIncome + shortfall
			if pct > 0 {
				required = math.Ceil((required - reserve) * 100 / (100 - pct))
			}
			c.Detail += " Để cân bằng mà vẫn giữ mức dự phòng đã chọn, cần thực nhận ít nhất " + vnd(required) + "/tháng."
		}
		if room.GoalPlan > 0 {
			c.Detail += " Nếu giảm phần góp mục tiêu tháng này " + vnd(min(shortfall, room.GoalPlan)) + ", "
			if gap := shortfall - room.GoalPlan; gap > 0 {
				c.Detail += "vẫn thiếu " + vnd(gap) + " sau khi giữ dự phòng. Ưu tiên sinh hoạt và hạn trả."
			} else {
				c.Detail += "kế hoạch tháng sẽ cân bằng. Cần xem lại hạn mục tiêu."
			}
		} else {
			c.Detail += " Ưu tiên sinh hoạt và hạn trả trước khi góp thêm."
		}
	}
	if room.overdueGoals+room.undated > 0 {
		c.Detail += " Chưa tính mục tiêu quá hạn hoặc chưa có hạn."
	}
	if room.Due > 0 {
		room.addGapRows(&c)
	}
	if unlisted > 0 {
		c.Detail += " Đã giữ riêng " + vnd(unlisted) + " trong dòng hóa đơn cho các khoản chưa ghi. Khoản này chỉ tính cho tháng này."
	}
	canSpendSavings := p.MonthlyIncome == 0 && room.Left != nil && room.flexibleCash() > 0
	if unlisted < 0 || (!answered && (remaining > 0 || canSpendSavings)) {
		c.Title = "Tạm tính trước các khoản chưa ghi"
		if unlisted < 0 {
			c.Detail += " " + planPending
		} else {
			c.Detail += " " + planUnlisted
		}
		return reportReply(c)
	}
	switch {
	case room.EarlyQuestion != "":
		c.Detail += " " + room.EarlyQuestion
	case room.StatementCheck:
		c.Detail += " Cần đối chiếu sao kê trước khi tính mức chi ngày."
	case room.Cash == nil:
		c.Detail += " " + planCash
	default:
		if room.EarlyDue > 0 {
			c.Rows = append(c.Rows, earlyPaymentRow(room.EarlyDue, room.EarlyEstimated))
		}
		if gap := room.FullPlanGap; gap != nil && *gap > 0 {
			c.Rows = append(c.Rows, cardRow{"Thiếu so với số dư hiện có", *gap, "Để giữ đủ dự trù, chưa tính tiền sắp về. Không cộng với mức thiếu theo tháng hoặc theo lịch."})
			if c.Status == "Tính thử" {
				c.Status = "Chưa đủ tiền hiện có"
			}
			c.Detail += " Tạm hoãn chi linh hoạt đến khi tiền về."
		} else if available := room.flexibleCash(); available < remaining || p.MonthlyIncome == 0 {
			c.Rows = append(c.Rows, cardRow{"Có thể chi từ tiền hiện có", available, "Đã giữ các khoản cần trả, sinh hoạt, dự phòng và tiết kiệm"})
		}
		daily := r["dailyLimitAfterDatedGoals"].(*float64)
		if full := r["dailyLimitAfterStatementsAndGoals"].(*float64); full != nil {
			daily = full
		}
		if daily == nil {
			n := room.cashOnlyDaily(r["daysLeft"].(int))
			daily = &n
			c.Detail += " Không có thu nhập tháng này, mức ngày chỉ dựa trên tiền hiện có."
		}
		c.Rows = append(c.Rows, cardRow{"Tối đa mỗi ngày", *daily, "Từ hôm nay đến cuối tháng, theo tiền hiện có và phần còn lại"})
		if room.StatementExtra > 0 {
			c.Detail += " Mức ngày giữ thêm tiền trả đủ sao kê."
		}
	}
	return reportReply(c)
}
