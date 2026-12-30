package main

import (
	"financialsteward/backend/internal/finance"
	"fmt"
	"slices"
	"strings"
)

func changeInvestment(d *finance.Data, e finance.Investment, args map[string]any, today string) (any, error) {
	next := *d
	rows := slices.Clone(d.Investments)
	last := -1
	for i, v := range rows {
		if strings.EqualFold(v.Name, e.Name) {
			e.Name = v.Name
			last = i
		}
	}
	if e.Operation == "undo" {
		if last < 0 || args["amount"] != nil || args["transactionId"] != nil {
			return nil, fmt.Errorf("Không tìm thấy lần ghi đầu tư cần hoàn tác.")
		}
		old := rows[last]
		if old.Source != nil {
			next.Transactions = append(slices.Clip(d.Transactions), *old.Source)
		}
		rows = slices.Delete(rows, last, last+1)
		e.Amount = old.Amount
		e.Date = old.Date
		e.Wallet = old.Wallet
	} else {
		if id, ok := args["transactionId"].(string); ok {
			i := slices.IndexFunc(d.Transactions, func(t finance.Transaction) bool { return t.ID == id })
			if i < 0 || args["amount"] != nil || args["wallet"] != nil {
				return nil, fmt.Errorf("Chọn đúng một giao dịch đã ghi.")
			}
			t := d.Transactions[i]
			if t.Date > today || t.CardID != "" || t.RefundOf != "" || slices.ContainsFunc(d.Receivables, func(l finance.Receivable) bool { return l.BillID == id }) {
				return nil, fmt.Errorf("Không thể chuyển giao dịch có liên kết.")
			}
			e.ID, e.Date, e.Amount, e.Wallet, e.Note, e.Source = t.ID, t.Date, int64(t.Amount), t.Wallet, t.Note, &t
			next.Transactions = slices.Delete(slices.Clone(d.Transactions), i, i+1)
		} else if e.Operation != "opening" && e.Wallet == "" && e.Date == today && e.Amount > 0 {
			e.Wallet = d.Preferences.DefaultWallet
		}
		if e.Operation == "close" && args["amount"] == nil {
			return nil, fmt.Errorf("Khi kết thúc, bạn nhận thêm bao nhiêu? Nếu đã nhận đủ, nhập 0.")
		}
		at := len(rows)
		for at > 0 && (rows[at-1].Date > e.Date || rows[at-1].Date == e.Date && e.Operation == "opening") {
			at--
		}
		rows = slices.Insert(rows, at, e)
	}
	next.Investments = rows
	if err := next.Validate(); err != nil {
		return nil, err
	}
	*d = next
	return e, nil
}

var investmentLabels = map[string]string{"opening": "Vốn ban đầu", "invest": "Bỏ vốn", "recover": "Thu hồi", "fee": "Phí", "close": "Kết thúc", "undo": "Hoàn tác"}

func investmentText(d finance.Data, e finance.Investment, today string) string {
	money := func(n int64) string { return vnd(float64(n)) }
	text := investmentLabels[e.Operation] + " " + e.Name + " · " + money(e.Amount) + " · " + e.Date
	if e.Wallet != "" {
		text += " · " + e.Wallet
	}
	if e.Source != nil {
		text += " · Chuyển từ " + e.Source.Category + ", số dư không đổi"
	}
	var p finance.Position
	for _, v := range d.Investments {
		if v.Name != e.Name || v.Date > today {
			continue
		}
		principal, gain, loss := p.Apply(v)
		if e.ID == v.ID && (v.Operation == "recover" || v.Operation == "close") && p.Known {
			text += "\nHoàn vốn " + money(principal) + " · Lãi lần này " + money(gain)
			if loss > 0 {
				text += " · Vốn mất " + money(loss)
			}
		}
	}
	if e.Operation == "undo" && p == (finance.Position{}) {
		return text
	}
	if !p.Known {
		return text + "\nChưa rõ vốn · Đã nhận " + money(p.Received)
	}
	label := "Lãi"
	if p.Profit < 0 {
		label = "Lỗ"
	}
	rate := strings.ReplaceAll(fmt.Sprintf("%.2f%%", 100*float64(p.Profit)/float64(p.Invested)), ".", ",")
	text += "\nĐã bỏ " + money(p.Invested) + " · Đã nhận " + money(p.Received) + "\n" + label + " lũy kế " + money(p.Profit) + " (" + rate + ")"
	if p.Closed {
		return text + " · Đã kết thúc"
	}
	return text + "\nVốn chưa thu hồi " + money(p.Remaining)
}

func investmentReport(d finance.Data, needle, today string) map[string]any {
	positions := d.Positions(today)
	for name := range positions {
		if !strings.Contains(searchText(name), needle) {
			delete(positions, name)
		}
	}
	rows := []finance.Investment{}
	for _, e := range d.Investments {
		if _, ok := positions[e.Name]; ok && e.Date <= today {
			rows = append(rows, e)
		}
	}
	return map[string]any{"positions": positions, "records": rows[max(0, len(rows)-50):], "currency": "VND", "asOf": today, "note": "Latest 50 movements; Known=false means capital and profit are unknown."}
}
