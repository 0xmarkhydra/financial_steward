package main

import (
	"financialsteward/backend/internal/finance"
	"regexp"
	"strings"
	"time"
)

var roomQuestion = regexp.MustCompile(`^(cuối tháng( này)?( tôi| mình)?( còn (lại )?bao nhiêu( tiền)?)?|(tháng này,? |từ giờ đến cuối tháng )?(tôi |mình |em |anh |chị )?((còn )?(được |có thể )(chi|tiêu|xài)( thêm)? bao nhiêu( tiền)?|còn (chi|tiêu|xài) được bao nhiêu( tiền)?|còn bao nhiêu( tiền)? (để (chi|tiêu|xài)|(chi|tiêu|xài) được))( nữa)?( tháng này| đến cuối tháng)?)$`)

type cashRoom struct {
	Carry      float64  `json:"priorUnpaidCashPlans"`
	Saved      float64  `json:"allocatedSavings"`
	Cash       *float64 `json:"cashBalanceRecorded"`
	Due        float64  `json:"unpaidThroughMonthEnd"`
	Overdue    float64  `json:"overdueIncluded"`
	Incoming   float64  `json:"expectedIncomeRemaining"`
	Essentials float64  `json:"essentialRemainingOutsideSchedule"`
	Reserve    float64  `json:"reserve"`
	Left       *float64 `json:"afterKnownCommitments"`
	Spendable  *float64 `json:"spendableNow"`
	Forecast   *float64 `json:"monthEndBySchedule"`
	Incomplete bool     `json:"incompleteObligations"`
	question   string
}

func checkPaymentMarkers(rows []mcpDeadline) string {
	for _, row := range rows {
		switch row.Kind {
		case "card_bank_minimum_check":
			return "Ngân hàng đã ghi nhận đủ khoản tối thiểu của thẻ đáo hạn chưa?"
		case "rollover":
			return "Bạn cần tự trả bao nhiêu tiền cho kỳ đáo hạn?"
		}
	}
	return ""
}

// Don't roll an unmatched prior installment into this month's payment:
// the lender may have already rescheduled it or applied an early payment.
func priorShortfall(v finance.Debt, payments []finance.Payment, now time.Time) (string, float64) {
	month := now.Format("2006-01")
	for _, row := range v.Installments {
		if row.Date >= month+"-01" {
			break
		}
		if left := finance.InstallmentRemaining(v, row, payments); left > 0 {
			return row.Date[8:] + "/" + row.Date[5:7] + "/" + row.Date[:4], left
		}
	}
	if v.FixedPlan == nil {
		return "", 0
	}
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
	}
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	for i := v.FixedMonth(now); i > 0; i-- {
		t := first.AddDate(0, -i, 0)
		if left := v.MonthlyDue(t, 0) - paid[t.Format("2006-01")]; left > 0 {
			return t.Format("01/2006"), left
		}
	}
	return "", 0
}

func calculateRoom(d finance.Data, now time.Time) cashRoom {
	now = now.In(spendZone)
	today := now.Format(time.DateOnly)
	first := today[:7] + "-01"
	r := cashRoom{Cash: finance.CurrentCash(d, today), Reserve: d.Preferences.Reserve, question: missingPaymentQuestion(d, now)}
	for _, g := range d.SavingsGoals {
		r.Saved += g.Saved
	}
	for _, p := range d.CashPlans {
		if p.Status == "planned" && p.Direction == "out" && p.DueDate < first {
			r.Carry += p.Amount
			r.Due += p.Amount
			r.Overdue += p.Amount
		}
	}
	rows := paymentSchedule(d, now, true)
	if r.question == "" {
		r.question = checkPaymentMarkers(rows)
	}
	for _, row := range rows {
		switch {
		case outflowLabels[row.Kind] != "":
			r.Due += row.Amount
			if row.Date < today {
				r.Overdue += row.Amount
			}
		case row.Date >= today && (row.Kind == "scheduled_receivable" || row.Kind == "loan_receivable" || row.Kind == "phuong_payout_expected"):
			r.Incoming += row.Amount
		}
	}
	r.Incomplete = r.question != ""
	var net float64
	for _, t := range d.Transactions {
		if t.Need == "essential" && t.Date >= first && t.Date <= today {
			net += t.Spending()
		}
	}
	r.Essentials = max(0, d.Preferences.Essentials-max(0, net))
	if r.Cash != nil {
		left := *r.Cash - r.Due - r.Reserve - r.Essentials - r.Saved
		forecast := *r.Cash - r.Due + r.Incoming
		r.Left = &left
		if !r.Incomplete {
			r.Forecast = &forecast
			available := max(0, left)
			r.Spendable = &available
		}
	}
	return r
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
	if !r.Incomplete {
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
	}
	if r.Incoming > 0 {
		c.Rows = append(c.Rows, cardRow{"Dự thu", r.Incoming, "Chưa nhận"})
	}
	if !forecast && !r.Incomplete {
		c.Rows = append(c.Rows, cardRow{"Cuối tháng theo lịch", *r.Forecast, "Chưa trừ chi ngoài lịch"})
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

func roomReply(d finance.Data, now time.Time, q string) aiProposal {
	r := calculateRoom(d, now)
	if r.Cash == nil {
		return aiProposal{Message: askCash}
	}
	c := r.card(now.In(spendZone).Format(time.DateOnly), strings.HasPrefix(q, "cuối tháng"))
	if r.Incomplete {
		c.Detail += " " + r.question
	}
	return reportReply(c)
}

func reportReply(c financeCard) aiProposal {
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
