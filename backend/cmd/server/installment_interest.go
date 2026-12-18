package main

import "fmt"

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
		return "", "Bạn còn bao nhiêu kỳ phải trả, tính cả kỳ cuối?"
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
		return summary + "\nChênh lệch gốc: " + vnd(total-principal) + " (lãi và phí)", "Trong các kỳ này có tổng cộng bao nhiêu tiền phí hoặc bảo hiểm? Nếu không có, bạn nói “không phí” nhé."
	}
	interest := total - principal - fees
	if args["interestExpected"] == float64(0) && interest != 0 {
		return "", "Bạn nói không lãi nhưng tổng trả vẫn cao hơn gốc và phí. Kỳ cuối phải trả bao nhiêu?"
	}
	return summary + "\nLãi còn lại: " + vnd(interest) + " · Phí: " + vnd(fees), ""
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
