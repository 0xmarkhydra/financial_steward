package finance

import (
	"errors"
	"sort"
	"strings"
	"unicode"
)

func (v Transfer) Postings() map[string]int64 {
	return map[string]int64{v.From: -(v.Amount + v.Fee), v.To: v.Amount}
}

func ValidWallet(name string) bool {
	if len(name) > 140 || strings.Join(strings.Fields(name), " ") != name || strings.IndexFunc(name, unicode.IsLetter) < 0 {
		return false
	}
	digits := 0
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
		if unicode.IsDigit(r) {
			digits++
		}
	}
	return digits <= 4
}
func ValidTransferAccounts(from, to string) bool {
	for _, name := range []string{from, to} {
		if name == "" || len(name) > 140 || strings.Join(strings.Fields(name), " ") != name || strings.ContainsRune(name, 0) {
			return false
		}
	}
	return !strings.EqualFold(from, to)
}

type WalletOpening struct {
	Name   string `json:"name"`
	Date   string `json:"date"`
	Amount int64  `json:"amount"`
}
type WalletBalance struct {
	Name    string `json:"name"`
	Date    string `json:"date,omitempty"`
	Balance *int64 `json:"balance"`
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

// Spending includes financing costs, never the principal already represented by a purchase.
// Keep payment IDs separate from transaction IDs, which can coincide in imported books.
func (d Data) SpendingTransactions() []Transaction {
	rows := d.CashTransactions()
	for _, p := range d.Payments {
		cost := p.Interest + p.Fee
		if cost == 0 {
			continue
		}
		category := "Lãi và phí vay"
		if p.CardMethod == "rollover" {
			category = "Phí đáo thẻ"
		} else if p.Interest == 0 {
			category = "Phí vay và thẻ"
		} else if p.Fee == 0 {
			category = "Lãi vay và thẻ"
		}
		rows = append(rows, Transaction{ID: "payment:" + p.ID, Date: p.Date, Amount: cost, Type: "expense", Category: "Ngân hàng > " + category})
	}
	return rows
}

// CashMovement is based only on recorded cash events; debts imported as opening
// balances, credit purchases, and planned cash flows are deliberately excluded.
type CashMovementResult struct{ Net, Borrowed float64 }

// ForEachCashFlow visits actual VND movements, including both sides of transfers.
func (d Data) ForEachCashFlow(add func(date, wallet string, delta int64, borrowed bool)) {
	for _, e := range d.Investments {
		if e.Cash() != 0 {
			add(e.Date, e.Wallet, e.Cash(), false)
		}
	}
	for _, t := range d.Transactions {
		if t.CardID != "" {
			continue
		}
		n := int64(t.Amount)
		if t.Type != "income" {
			n = -n
		}
		add(t.Date, t.Wallet, n, false)
	}
	for _, t := range d.Transfers {
		add(t.Date, t.From, -t.Amount-t.Fee, false)
		add(t.Date, t.To, t.Amount, false)
	}
	for _, p := range d.Payments {
		add(p.Date, p.Wallet, -int64(p.Principal)-int64(p.Interest)-int64(p.Fee), false)
	}
	for _, e := range d.PhuongEntries {
		n := int64(e.Amount)
		if e.Kind != "payout" {
			n = -n
		}
		add(e.Date, e.Wallet, n, false)
	}
	for _, l := range d.Receivables {
		if l.CardID == "" && l.Origin != "opening" {
			add(l.Date, l.Wallet, -int64(l.Amount), false)
		}
		for _, p := range l.Receipts {
			add(p.Date, p.Wallet, int64(p.Amount)+int64(p.Interest), false)
		}
	}
	for _, v := range d.Debts {
		if v.Origin == "new_cash" {
			add(v.CreatedAt, v.Wallet, int64(v.CashReceived), true)
		}
	}
}
func CashMovement(d Data, from, to string) CashMovementResult {
	var net, borrowed float64
	d.ForEachCashFlow(func(date, wallet string, n int64, loan bool) {
		if date >= from && date <= to {
			net += float64(n)
			if loan {
				borrowed += float64(n)
			}
		}
	})
	return CashMovementResult{net, borrowed}
}
func (d Data) validateWallets() error {
	names := map[string]bool{}
	for _, w := range d.WalletOpenings {
		if !ValidWallet(w.Name) || !validDate(w.Date) || w.Amount < -9e15 || w.Amount > 9e15 || names[strings.ToLower(w.Name)] {
			return errors.New("invalid wallet opening")
		}
		names[strings.ToLower(w.Name)] = true
	}
	// Existing transfers predate wallet labels and may contain non-nickname accounts.
	d.Transfers = nil
	invalid := false
	d.ForEachCashFlow(func(_, name string, _ int64, _ bool) {
		if name != "" {
			if !ValidWallet(name) {
				invalid = true
			}
			names[strings.ToLower(name)] = true
		}
	})
	if name := d.Preferences.DefaultWallet; name != "" {
		if !ValidWallet(name) {
			return errors.New("invalid default wallet")
		}
		names[strings.ToLower(name)] = true
	}
	if invalid || len(names) > 100 {
		return errors.New("invalid wallet or too many wallets")
	}
	return nil
}
func (d Data) WalletBalances(today string) []WalletBalance {
	wallets := map[string]WalletBalance{}
	if name := d.Preferences.DefaultWallet; name != "" {
		wallets[strings.ToLower(name)] = WalletBalance{Name: name}
	}
	for _, w := range d.WalletOpenings {
		if w.Date <= today {
			amount := w.Amount
			wallets[strings.ToLower(w.Name)] = WalletBalance{w.Name, w.Date, &amount}
		}
	}
	d.ForEachCashFlow(func(date, name string, n int64, _ bool) {
		if !ValidWallet(name) || date > today {
			return
		}
		key := strings.ToLower(name)
		w, ok := wallets[key]
		if !ok {
			wallets[key] = WalletBalance{Name: name}
		} else if w.Balance != nil && date >= w.Date {
			*w.Balance += n
		}
	})
	rows := make([]WalletBalance, 0, len(wallets))
	for _, w := range wallets {
		rows = append(rows, w)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}
func (d *Data) SetWalletBalance(name, date string, current int64) error {
	if !ValidWallet(name) || !validDate(date) || current < 0 || current > 9e15 {
		return errors.New("invalid wallet balance")
	}
	opening := WalletOpening{name, date, current}
	d.ForEachCashFlow(func(day, w string, n int64, _ bool) {
		if day == date && strings.EqualFold(name, w) {
			opening.Amount -= n
		}
	})
	for i, w := range d.WalletOpenings {
		if strings.EqualFold(name, w.Name) {
			opening.Name = w.Name
			d.WalletOpenings[i] = opening
			return nil
		}
	}
	d.WalletOpenings = append(d.WalletOpenings, opening)
	return nil
}
func CurrentCash(d Data, today string) *float64 {
	if d.CashOpening == nil || d.CashOpening.Date > today {
		return nil
	}
	value := d.CashOpening.Amount + CashMovement(d, d.CashOpening.Date, today).Net
	return &value
}
