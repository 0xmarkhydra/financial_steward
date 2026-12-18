package main

import (
	"financialsteward/backend/internal/finance"
	"regexp"
)

var worthQuestion = regexp.MustCompile(`^(cú ơi,? )?(tính |xem |cho (tôi|mình) xem )?(tổng )?(tài sản (ròng|thuần)|giá trị tài sản ròng|net worth)( (hiện tại|hôm nay|bây giờ))?( của (tôi|mình|em|anh|chị))?( (hiện tại|hôm nay|bây giờ))?( (đang |là |còn )?(bao nhiêu|bao nhiêu tiền))?$`)

const askWorthCash = "Để tính tài sản ròng, bạn muốn lưu tổng số dư hiện tại của tiền mặt và các tài khoản là bao nhiêu?"

func netWorth(d finance.Data, today string) map[string]any {
	cash := finance.CurrentCash(d, today)
	var loans, cards, due float64
	future := map[string]float64{}
	for _, l := range d.Receivables {
		if l.Date > today {
			if l.CardID != "" {
				future[l.CardID] -= l.Amount
			}
			continue
		}
		due += l.Amount
		for _, p := range l.Receipts {
			if p.Date <= today {
				due -= p.Amount
			}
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
	var amount *float64
	if cash != nil {
		net := *cash + due - loans - cards
		amount = &net
	}
	return map[string]any{
		"currency": "VND", "asOf": today, "cashBalanceRecorded": cash, "receivablePrincipal": due,
		"loanPrincipal": loans, "cardBalance": cards, "netWorthRecorded": amount,
		"note": "Recorded cash plus outstanding receivable principal minus loans and card balances. No other asset valuations, projected income, or future interest. Null means missing total cash.",
	}
}

func worthReply(d finance.Data, today string) aiProposal {
	c := reportCard("query_net_worth", netWorth(d, today), d)
	if c.Amount == nil {
		return aiProposal{Message: askWorthCash}
	}
	return reportReply(c)
}
