package main

import (
	"fmt"
	"regexp"
	"strings"

	"financialsteward/backend/internal/finance"
)

var sharedIntent = regexp.MustCompile(`(chia đều|chia bill|chia tiền|chia hóa đơn|chia hoá đơn|trả hộ|trả giùm|ứng hộ|trả thay|thanh toán hộ)`)

var billWords = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func (b sharedBill) namedIn(messages []aiMessage) bool {
	words := func(s string) string { return " " + billWords.ReplaceAllString(spendKey(s), " ") + " " }
	var recent string
	for _, msg := range messages[max(0, len(messages)-5):] {
		if msg.Role == "user" {
			recent += words(msg.Content)
		}
	}
	for _, r := range b.Others {
		if !strings.Contains(recent, words(r.Borrower)) {
			return false
		}
	}
	return true
}

type sharedBill struct {
	Personal finance.Transaction  `json:"personal"`
	Others   []finance.Receivable `json:"others"`
}

func (b sharedBill) summary() string {
	var names []string
	var due float64
	for _, r := range b.Others {
		names = append(names, r.Borrower+": "+vnd(r.Amount))
		due += r.Amount
	}
	return fmt.Sprintf("Phần của bạn: %s\nCần thu lại: %s\n%s", vnd(b.Personal.Amount), vnd(due), strings.Join(names, " · "))
}

// The gross bill is a check, not an extra ledger entry.
func recordSharedBill(d *finance.Data, args map[string]any, recordID, date string) (any, error) {
	amount := args["amount"].(float64)
	category := strings.TrimSpace(args["category"].(string))
	wallet, _ := args["wallet"].(string)
	rows := args["shares"].([]any)
	own, _ := args["personalAmount"].(float64)
	equal := args["equal"] == true
	if equal {
		count := float64(len(rows) + 1)
		if args["personalAmount"] != nil || int64(amount)%int64(count) != 0 {
			return nil, fmt.Errorf("bill: Không thể chia đều chính xác. Bạn cho biết phần của bạn và từng người bằng đồng nhé.")
		}
		own = amount / count
	}
	if own <= 0 || own >= amount || len(category) > 100 || spendKey(category) == "khác" || spendKey(category) == "chưa rõ" {
		return nil, fmt.Errorf("bill: Bạn trả cho việc gì, phần của bạn bao nhiêu và ai cần gửi lại tiền?")
	}
	bill := sharedBill{Personal: finance.Transaction{ID: recordID, Type: "expense", Category: category, Date: date, Wallet: wallet, Amount: own, Note: "Chia hóa đơn"}}
	seen := map[string]bool{"tôi": true, "mình": true, "bản thân": true, "tớ": true}
	left := int64(amount) - int64(own)
	for i, row := range rows {
		m := row.(map[string]any)
		name := m["name"].(string)
		key := spendKey(name)
		if seen[key] || !finance.ValidWallet(name) || !spendName.MatchString(name) {
			return nil, fmt.Errorf("bill: Cho Cú tên riêng của từng người cần trả lại tiền, không gồm bạn nhé.")
		}
		seen[key] = true
		share := own
		if !equal {
			share = m["amount"].(float64)
		}
		left -= int64(share)
		bill.Others = append(bill.Others, finance.Receivable{ID: fmt.Sprintf("%s-%d", recordID, i+1), Borrower: name, Amount: share, Date: date, Wallet: wallet, Note: "Chia hóa đơn · " + category, Receipts: []finance.LoanReceipt{}})
	}
	if left != 0 {
		return nil, fmt.Errorf("bill: Tổng các phần chưa khớp %s. Bạn kiểm tra lại tiền của từng người nhé.", vnd(amount))
	}
	next := *d
	next.Transactions = append(d.Transactions[:len(d.Transactions):len(d.Transactions)], bill.Personal)
	next.Receivables = append(d.Receivables[:len(d.Receivables):len(d.Receivables)], bill.Others...)
	if err := next.Validate(); err != nil {
		return nil, err
	}
	*d = next
	return bill, nil
}
