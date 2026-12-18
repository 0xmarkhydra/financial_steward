package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"maps"
	"strings"
)

func fixedPlan(principal, payment, count, last, fees float64) *finance.FixedPlan {
	p := &finance.FixedPlan{Months: int(count), LastPayment: last, Fees: fees}
	p.EstimatedAnnualRate = p.AnnualRate(principal, payment)
	return p
}

func annualRateText(p *finance.FixedPlan) string {
	label := strings.Replace(fmt.Sprintf("%.2f", p.EstimatedAnnualRate), ".", ",", 1)
	if p.EstimatedAnnualRate == 0 {
		return "Lãi suất ước tính ≈ 0%/năm"
	}
	s := "Lãi suất ≈ " + label + "%/năm · Dư nợ giảm dần"
	if p.Fees > 0 {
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
		return "", "Để tính lãi suất (%/năm), bạn còn bao nhiêu kỳ phải trả, tính cả kỳ cuối?"
	}
	if !different {
		last = payment
	}
	total := (count-1)*payment + last
	if last <= 0 || total > 9e15 || total < principal || total-principal < fees {
		return "", "Tổng tiền các kỳ chưa khớp dư gốc và phí. Bạn kiểm tra số kỳ còn lại, tiền kỳ cuối và tổng phí nhé?"
	}
	summary = fmt.Sprintf("Còn %.0f kỳ · Tổng trả %s", count, vnd(total))
	if different && last != payment {
		summary += " (kỳ cuối " + vnd(last) + ")"
	}
	if !known {
		summary += "\nChênh lệch gốc: " + vnd(total-principal) + " (lãi và phí)"
		if total > principal {
			cost := fixedPlan(principal, payment, count, last, 0).EstimatedAnnualRate
			summary += strings.Replace(fmt.Sprintf("\nChi phí gồm lãi và phí ≈ %.2f%%/năm trên dư nợ giảm dần", cost), ".", ",", 1)
		}
		return summary, "Để tách riêng lãi suất (%/năm), tổng phí và bảo hiểm trong các kỳ này là bao nhiêu? Nếu không có, bạn nói “không phí” nhé."
	}
	interest := total - principal - fees
	if args["interestExpected"] == float64(0) && interest != 0 {
		return "", "Bạn nói không lãi nhưng tổng trả vẫn cao hơn gốc và phí. Kỳ cuối phải trả bao nhiêu?"
	}
	summary += "\nLãi còn lại: " + vnd(interest) + " · Phí: " + vnd(fees)
	if apr, _ := args["apr"].(float64); apr == 0 && args["interestExpected"] != float64(0) {
		summary += "\n" + annualRateText(fixedPlan(principal, payment, count, last, fees))
	}
	return summary, ""
}

func hasInstallmentQuote(args map[string]any) bool {
	return args["fixedPayment"] != nil || args["remainingPayments"] != nil || args["lastPayment"] != nil || args["includedFees"] != nil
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

// A changed contract or fees outside the plan need reconciliation.
func remainingInterest(d finance.Debt, payments []finance.Payment) (float64, bool) {
	p := d.FixedPlan
	if p == nil || d.Balance <= 0 {
		return 0, false
	}
	left, fees := p.Total(d.Minimum)-d.Original-p.Fees, p.Fees
	for _, payment := range payments {
		if payment.DebtID == d.ID {
			left -= payment.Interest
			fees -= payment.Fee
		}
	}
	return left, left >= 0 && fees >= 0
}

func planArgs(v finance.Debt, args map[string]any) map[string]any {
	a := maps.Clone(args)
	a["amount"], a["apr"] = v.Original, v.APR
	if v.InterestFree {
		a["interestExpected"] = float64(0)
	}
	return a
}

func completePlan(v *finance.Debt, payments []finance.Payment, args map[string]any, today string) string {
	if v.Kind == "card" || v.RepaymentType != "installment" || v.DueDay < 1 || v.FixedPlan != nil || len(v.Installments) > 0 || v.Balance != v.Original || v.InterestExpected > 0 {
		return "Chưa thể bổ sung lịch này. Bạn muốn tính thử lãi suất trên dư gốc hiện tại không?"
	}
	for _, p := range payments {
		if p.DebtID == v.ID {
			return "Khoản đã có thanh toán. Bạn muốn tính thử lãi suất cho các kỳ còn lại không?"
		}
	}
	if summary, question := installmentQuote(planArgs(*v, args)); question != "" {
		return strings.TrimSpace(summary + "\n" + question)
	}
	first, _ := args["firstDueDate"].(string)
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
	v.FixedPlan = fixedPlan(v.Original, v.Minimum, args["remainingPayments"].(float64), last, args["includedFees"].(float64))
	v.FixedPlan.FirstDueDate = first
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
	if v.RepaymentType == "interest_only" && v.Minimum > 0 && v.Original > 0 {
		return strings.Replace(fmt.Sprintf("Lãi suất ≈ %.2f%%/năm trên gốc ban đầu", v.Minimum*1200/v.Original), ".", ",", 1)
	}
	return ""
}
