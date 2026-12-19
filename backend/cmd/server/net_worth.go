package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"regexp"
	"strings"
)

var worthQuestion = regexp.MustCompile(`^(cú ơi,? )?(tính |xem |cho (tôi|mình) xem )?(tổng )?(tài sản (ròng|thuần)|giá trị tài sản ròng|net worth)( (hiện tại|hôm nay|bây giờ))?( của (tôi|mình|em|anh|chị))?( (hiện tại|hôm nay|bây giờ))?( (đang |là |còn )?(bao nhiêu|bao nhiêu tiền))?$`)

const askWorthCash = "Để tính tài sản ròng, bạn muốn lưu tổng số dư hiện tại của tiền mặt và các tài khoản là bao nhiêu?"

func futureAdjustments(d finance.Data, today string) map[string]float64 {
	future := map[string]float64{}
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

var loanQuestion = regexp.MustCompile(`^(?:cú ơi,? )?(?:ai (?:đang |còn )?nợ (?:tôi|mình|em|anh|chị)(?: bao nhiêu)?|(.{1,140}?) (?:đang |còn )?nợ (?:tôi|mình|em|anh|chị) bao nhiêu(?: tiền)?)$`)

func loanReply(d finance.Data, name, today string) string {
	var rows []string
	var total float64
	count := 0
	for _, l := range d.Receivables {
		if l.Date > today || name != "" && spendKey(l.Borrower) != name {
			continue
		}
		t := loanProgress(l, today)
		if name == "" && t.Remaining == 0 {
			continue
		}
		total += t.Remaining
		count++
		if len(rows) >= 12 {
			continue
		}
		line := "- " + l.Borrower + " · " + l.Date + " · Còn " + vnd(t.Remaining)
		if l.BillID != "" {
			line += " · Chia hóa đơn"
		}
		if t.Remaining > 0 && l.DueDate != "" {
			line += " · Hạn " + l.DueDate
		}
		if name != "" {
			line += " · Đã thu gốc " + vnd(t.Repaid) + " · Lãi " + vnd(t.Interest)
		}
		rows = append(rows, line)
	}
	if count == 0 {
		if name != "" {
			return ""
		}
		return "Theo sổ, bạn không còn khoản gốc nào phải thu."
	}
	if count > len(rows) {
		rows = append(rows, fmt.Sprintf("Còn %d khoản khác đã tính trong tổng.", count-len(rows)))
	}
	return fmt.Sprintf("Còn phải thu **%s** tiền gốc · %d khoản\n\n%s", vnd(total), count, strings.Join(rows, "\n"))
}
