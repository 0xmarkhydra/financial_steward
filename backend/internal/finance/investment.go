package finance

import (
	"errors"
	"strings"
)

// Each row is one cash event. Replaying in date order also handles corrections.
type Investment struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Operation string       `json:"operation"`
	Date      string       `json:"date"`
	Wallet    string       `json:"wallet,omitempty"`
	Amount    int64        `json:"amount"`
	Interest  int64        `json:"interest,omitempty"`
	Note      string       `json:"note,omitempty"`
	Source    *Transaction `json:"source,omitempty"`
}

func (e Investment) Cash() int64 {
	switch e.Operation {
	case "invest", "fee":
		return -e.Amount
	case "opening":
		return 0
	}
	return e.Amount
}

type Position struct {
	Invested, Received, Remaining, Profit, Fees int64
	Known, Closed                               bool
}

func (p *Position) Apply(e Investment) (principal, gain, loss int64) {
	switch e.Operation {
	case "invest", "opening":
		p.Invested += e.Amount
		p.Remaining += e.Amount
		p.Known = true
	case "fee":
		p.Fees += e.Amount
	case "recover", "close":
		p.Received += e.Amount
		if p.Known {
			principal = min(p.Remaining, e.Amount-e.Interest)
			p.Remaining -= principal
			gain = e.Amount - principal
		} else {
			gain = e.Interest
		}
		if e.Operation == "close" {
			loss = p.Remaining
			p.Remaining = 0
			p.Closed = true
		}
	}
	p.Profit += gain - loss
	if e.Operation == "fee" {
		p.Profit -= e.Amount
	}
	return
}

func (d Data) Positions(day string) map[string]Position {
	out := map[string]Position{}
	for _, e := range d.Investments {
		if e.Date > day {
			break
		}
		p := out[e.Name]
		p.Apply(e)
		out[e.Name] = p
	}
	return out
}

func (d Data) validateInvestments(ids map[string]bool) error {
	if len(d.Investments) > 10000 {
		return errors.New("too many investment entries")
	}
	positions := map[string]Position{}
	names := map[string]string{}
	last := ""
	var total int64
	for _, e := range d.Investments {
		key := strings.ToLower(e.Name)
		if !unique(ids, e.ID) || e.Name == "" || len(e.Name) > 100 || strings.Join(strings.Fields(e.Name), " ") != e.Name || names[key] != "" && names[key] != e.Name || !validDate(e.Date) || e.Date < last || e.Amount < 0 || e.Amount > 9000000000000000-total || e.Amount == 0 && e.Operation != "close" || e.Interest < 0 || e.Interest > e.Amount || len(e.Note) > 2000 || e.Wallet != "" && !ValidWallet(e.Wallet) {
			return errors.New("Dữ liệu đầu tư không hợp lệ.")
		}
		names[key] = e.Name
		last = e.Date
		total += e.Amount
		p, exists := positions[e.Name]
		if p.Closed {
			return errors.New("Khoản đã kết thúc. Hãy chọn tên khác cho khoản mới.")
		}
		switch e.Operation {
		case "opening", "invest", "fee":
			if e.Interest != 0 || e.Operation == "opening" && (exists || e.Wallet != "") {
				return errors.New("Kiểm tra vốn ban đầu và ngày đầu tư.")
			}
		case "recover", "close":
			if e.Operation == "close" && !p.Known {
				return errors.New("Cần bổ sung vốn trước khi chốt lãi/lỗ.")
			}
		default:
			return errors.New("invalid investment operation")
		}
		if t := e.Source; t != nil && (t.ID != e.ID || t.Date != e.Date || t.Wallet != e.Wallet || t.Amount != float64(e.Amount) || t.CardID != "" || t.RefundOf != "" || !(e.Operation == "invest" && t.Type == "expense" || e.Operation == "recover" && t.Type == "income")) {
			return errors.New("invalid investment source")
		}
		p.Apply(e)
		positions[e.Name] = p
	}
	return nil
}
