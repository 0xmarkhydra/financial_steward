package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"regexp"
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
		detail := "Cho vay · " + l.Date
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
