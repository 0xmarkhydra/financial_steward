package finance

import "strings"

func (v Transfer) Postings() map[string]int64 {
	return map[string]int64{v.From: -(v.Amount + v.Fee), v.To: v.Amount}
}

func ValidTransferAccounts(from, to string) bool {
	for _, name := range []string{from, to} {
		if name == "" || len(name) > 140 || strings.Join(strings.Fields(name), " ") != name || strings.ContainsRune(name, 0) {
			return false
		}
	}
	return !strings.EqualFold(from, to)
}

// A transfer has two opposite principal postings. Only the fee leaves the household.
// Project it for reports without creating a separately editable expense.
func (d Data) CashTransactions() []Transaction {
	rows := d.Transactions[:len(d.Transactions):len(d.Transactions)]
	for _, t := range d.Transfers {
		if t.Fee > 0 {
			rows = append(rows, Transaction{ID: t.ID, Date: t.Date, Amount: float64(t.Fee), Type: "expense", Category: "Phí chuyển tiền"})
		}
	}
	return rows
}

// CashMovement is based only on recorded cash events; debts imported as opening
// balances, credit purchases, and planned cash flows are deliberately excluded.
type CashMovementResult struct{ Net, Borrowed float64 }

func CashMovement(d Data, from, to string) CashMovementResult {
	var out CashMovementResult
	inRange := func(date string) bool { return date >= from && date <= to }
	for _, t := range d.CashTransactions() {
		if inRange(t.Date) {
			if t.Type == "income" {
				out.Net += t.Amount
			} else {
				out.Net -= t.Amount
			}
		}
	}
	for _, p := range d.Payments {
		if inRange(p.Date) {
			out.Net -= p.Principal + p.Interest + p.Fee
		}
	}
	for _, e := range d.PhuongEntries {
		if inRange(e.Date) {
			if e.Kind == "payout" {
				out.Net += e.Amount
			} else {
				out.Net -= e.Amount
			}
		}
	}
	for _, l := range d.Receivables {
		if inRange(l.Date) {
			out.Net -= l.Amount
		}
		for _, p := range l.Receipts {
			if inRange(p.Date) {
				out.Net += p.Amount + p.Interest
			}
		}
	}
	for _, v := range d.Debts {
		if v.Origin == "new_cash" && inRange(v.CreatedAt) {
			out.Borrowed += v.CashReceived
			out.Net += v.CashReceived
		}
	}
	return out
}
func CurrentCash(d Data, today string) *float64 {
	if d.CashOpening == nil || d.CashOpening.Date > today {
		return nil
	}
	value := d.CashOpening.Amount + CashMovement(d, d.CashOpening.Date, today).Net
	return &value
}
