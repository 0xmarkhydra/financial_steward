package finance

// CashMovement is based only on recorded cash events; debts imported as opening
// balances, credit purchases, and planned cash flows are deliberately excluded.
type CashMovementResult struct{ Net, Borrowed float64 }

func CashMovement(d Data, from, to string) CashMovementResult {
	var out CashMovementResult
	inRange := func(date string) bool { return date >= from && date <= to }
	for _, t := range d.Transactions {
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
