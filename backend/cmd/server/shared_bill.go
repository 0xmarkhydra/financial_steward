package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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

var shareSuffix = regexp.MustCompile(`(?: (?:nợ|gửi lại|trả lại)(?: (?:tôi|mình))?)?(?: là)?[: ]+$`)

// Reject an explicit conflicting allocation even when the bill still balances.
func (b sharedBill) matchesAmounts(text string) bool {
	q := " " + spendKey(text)
	for _, span := range amountToken.FindAllStringIndex(q, -1) {
		if next, _ := utf8.DecodeRuneInString(q[span[1]:]); unicode.IsLetter(next) {
			continue
		}
		n, ok := chatVND(q[span[0]:span[1]], true)
		if !ok {
			continue
		}
		prefix := shareSuffix.ReplaceAllString(q[:span[0]], "")
		prefix = " " + strings.TrimSpace(billWords.ReplaceAllString(prefix, " "))
		if strings.HasSuffix(prefix, " phần tôi") || strings.HasSuffix(prefix, " phần mình") || strings.HasSuffix(prefix, " phần của tôi") || strings.HasSuffix(prefix, " phần của mình") {
			if b.Personal.Amount != n {
				return false
			}
			continue
		}
		longest := 0
		var expected float64
		for _, person := range b.Others {
			name := " " + billWords.ReplaceAllString(spendKey(person.Borrower), " ")
			if len(name) > longest && strings.HasSuffix(prefix, name) {
				longest, expected = len(name), person.Amount
			}
		}
		if longest > 0 && expected != n {
			return false
		}
	}
	return true
}

type sharedBill struct {
	CardName string               `json:"cardName,omitempty"`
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
	source := ""
	if b.CardName != "" {
		source = fmt.Sprintf("Thẻ %s · Tăng dư nợ %s · Tiền mặt không đổi\n", b.CardName, vnd(b.Personal.Amount+due))
	}
	return source + fmt.Sprintf("Phần của bạn: %s\nCần thu lại: %s\n%s", vnd(b.Personal.Amount), vnd(due), strings.Join(names, " · "))
}

// The gross bill is a check, not an extra ledger entry.
func recordSharedBill(d *finance.Data, args map[string]any, recordID, date string) (any, error) {
	amount := args["amount"].(float64)
	category := strings.TrimSpace(args["category"].(string))
	wallet, _ := args["wallet"].(string)
	card, _ := args["debtId"].(string)
	if card != "" && wallet != "" {
		return nil, fmt.Errorf("bill: Bạn trả bằng thẻ tín dụng hay từ ví? Chỉ chọn một nguồn tiền.")
	}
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
	bill := sharedBill{Personal: finance.Transaction{ID: recordID, CardID: card, Type: "expense", Category: category, Date: date, Wallet: wallet, Amount: own, Note: "Chia hóa đơn"}}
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
		bill.Others = append(bill.Others, finance.Receivable{BillID: recordID, CardID: card, ID: fmt.Sprintf("%s-%d", recordID, i+1), Borrower: name, Amount: share, Date: date, Wallet: wallet, Note: "Chia hóa đơn · " + category, Receipts: []finance.LoanReceipt{}})
	}
	if left != 0 {
		return nil, fmt.Errorf("bill: Tổng các phần chưa khớp %s. Bạn kiểm tra lại tiền của từng người nhé.", vnd(amount))
	}
	next := *d
	if card != "" {
		next.Debts = slices.Clone(d.Debts)
		if err := adjustCard(&next, card, amount); err != nil {
			return nil, fmt.Errorf("bill: Bạn đã dùng thẻ tín dụng nào trong sổ?")
		}
		for _, v := range next.Debts {
			if v.ID == card {
				bill.CardName = v.Name
				break
			}
		}
	}
	next.Transactions = append(d.Transactions[:len(d.Transactions):len(d.Transactions)], bill.Personal)
	next.Receivables = append(d.Receivables[:len(d.Receivables):len(d.Receivables)], bill.Others...)
	if err := next.Validate(); err != nil {
		return nil, err
	}
	*d = next
	return bill, nil
}

func (b sharedBill) deletionSummary() string {
	gross := b.Personal.Amount
	names := []string{}
	for _, r := range b.Others {
		gross += r.Amount
		names = append(names, r.Borrower+": "+vnd(r.Amount))
	}
	effect := "Hủy khoản tiền ra đã ghi"
	if b.Personal.CardID != "" {
		effect = "Giảm dư nợ thẻ"
	}
	return fmt.Sprintf("%s · %s\nXóa phần của bạn %s và các khoản phải thu: %s\n%s %s. Không chuyển tiền thật.", b.Personal.Category, b.Personal.Date, vnd(b.Personal.Amount), strings.Join(names, " · "), effect, vnd(gross))
}

func voidSharedBill(d *finance.Data, target string) (any, error) {
	i := slices.IndexFunc(d.Transactions, func(t finance.Transaction) bool { return t.ID == target && t.Type == "expense" })
	if i < 0 {
		return nil, fmt.Errorf("bill: Không tìm thấy hóa đơn cần xóa.")
	}
	bill := sharedBill{Personal: d.Transactions[i]}
	gross := bill.Personal.Amount
	for _, r := range d.Receivables {
		if r.BillID != target {
			continue
		}
		if len(r.Receipts) > 0 {
			return nil, fmt.Errorf("bill: Đã nhận tiền từ %s. Hãy đối chiếu khoản đã thu trước khi xóa hóa đơn.", r.Borrower)
		}
		bill.Others = append(bill.Others, r)
		gross += r.Amount
	}
	if len(bill.Others) == 0 {
		return nil, fmt.Errorf("bill: Đây không phải hóa đơn đã chia.")
	}
	for _, t := range d.Transactions {
		if t.RefundOf == target {
			return nil, fmt.Errorf("bill: Hóa đơn có khoản hoàn. Hãy đối chiếu khoản hoàn trước.")
		}
	}
	next := *d
	next.Debts = slices.Clone(d.Debts)
	if err := adjustCard(&next, bill.Personal.CardID, -gross); err != nil {
		return nil, fmt.Errorf("bill: Dư nợ thẻ sẽ âm. Hãy đối chiếu khoản đã trả trước.")
	}
	next.Transactions = slices.Delete(slices.Clone(d.Transactions), i, i+1)
	next.Receivables = slices.DeleteFunc(slices.Clone(d.Receivables), func(r finance.Receivable) bool { return r.BillID == target })
	if err := next.Validate(); err != nil {
		return nil, err
	}
	*d = next
	return bill, nil
}
