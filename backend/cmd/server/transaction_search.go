package main

import (
	"cmp"
	"errors"
	"financialsteward/backend/internal/finance"
	"math/big"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func searchText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if r == 'đ' {
			return 'd'
		}
		return r
	}, norm.NFD.String(spendKey(s)))
}

type billPart struct {
	Borrower string  `json:"borrower"`
	Amount   float64 `json:"amount"`
	Received float64 `json:"received"`
}
type foundTransaction struct {
	finance.Transaction
	Shares    []billPart `json:"billShares,omitempty"`
	BillTotal int64      `json:"billTotal,omitempty"`
	Refunded  float64    `json:"alreadyRefunded,omitempty"`
}

func transactionRows(rows []finance.Transaction, d finance.Data) []foundTransaction {
	out := make([]foundTransaction, len(rows))
	positions := make(map[string]int, len(rows))
	for i, t := range rows {
		out[i].Transaction = t
		positions[t.ID] = i
	}
	for _, l := range d.Receivables {
		if i, ok := positions[l.BillID]; ok {
			share := billPart{Borrower: l.Borrower, Amount: l.Amount}
			for _, r := range l.Receipts {
				share.Received += r.Amount
			}
			if len(out[i].Shares) == 0 {
				out[i].BillTotal = int64(out[i].Amount)
			}
			out[i].Shares = append(out[i].Shares, share)
			out[i].BillTotal += int64(l.Amount)
		}
	}
	for _, t := range d.Transactions {
		if t.RefundOf != "" {
			if i, ok := positions[t.RefundOf]; ok {
				out[i].Refunded += t.Amount
			}
		}
	}
	return out
}

func searchTransactions(d finance.Data, args map[string]any) (any, error) {
	text := func(k string) string { v, _ := args[k].(string); return v }
	from, to, after := text("fromDate"), text("toDate"), text("afterId")
	query, wallet, direction := searchText(text("query")), searchText(text("wallet")), text("direction")
	amount, _ := args["amount"].(float64)
	limit, ok := args["limit"].(float64)
	if !ok {
		limit = 10
	}
	if limit < 1 || limit > 25 {
		return nil, errors.New("invalid page size")
	}
	cards, borrowers := map[string]bool{}, map[string]bool{}
	shares := map[string]int64{}
	for _, l := range d.Receivables {
		if l.BillID != "" {
			shares[l.BillID] += int64(l.Amount)
			if query != "" && strings.Contains(searchText(l.Borrower), query) {
				borrowers[l.BillID] = true
			}
		}
	}
	if query != "" {
		for _, v := range d.Debts {
			if v.Kind == "card" && strings.Contains(searchText(v.Name), query) {
				cards[v.ID] = true
			}
		}
	}
	// Search the complete snapshot without changing insertion order in the book.
	categoryMatches := map[string]bool{}
	categoryQuery := searchText(categoryKey(query))
	var matches []int
	var spent, income, refunds big.Int
	for i, t := range d.Transactions {
		if t.Date < from || to != "" && t.Date > to || amount != 0 && t.Amount != amount && int64(t.Amount)+shares[t.ID] != int64(amount) {
			continue
		}
		kind := t.Type
		if t.RefundOf != "" {
			kind = "refund"
		}
		if direction != "" && direction != kind || wallet != "" && searchText(t.Wallet) != wallet {
			continue
		}
		if query != "" && !cards[t.CardID] && !borrowers[t.ID] {
			match, known := categoryMatches[t.Category]
			if !known {
				path := searchText(strings.Join(spendPath(t.Category), " > "))
				match = strings.Contains(searchText(t.Category), query) || strings.Contains(path, categoryQuery)
				categoryMatches[t.Category] = match
			}
			if !match {
				continue
			}
		}
		matches = append(matches, i)
		n := big.NewInt(int64(t.Amount))
		switch kind {
		case "expense":
			spent.Add(&spent, n)
		case "income":
			income.Add(&income, n)
		case "refund":
			refunds.Add(&refunds, n)
		}
	}
	slices.SortFunc(matches, func(i, j int) int {
		a, b := d.Transactions[i], d.Transactions[j]
		if a.Date != b.Date {
			return cmp.Compare(b.Date, a.Date)
		}
		return cmp.Compare(b.ID, a.ID)
	})
	result := map[string]any{"currency": "VND", "matchCount": len(matches), "expenseVND": spent.String(), "incomeVND": income.String(), "refundVND": refunds.String(), "netExpenseVND": new(big.Int).Sub(&spent, &refunds).String()}
	if after != "" {
		i := slices.IndexFunc(matches, func(i int) bool { return d.Transactions[i].ID == after })
		if i < 0 {
			return nil, errors.New("cursor no longer matches; restart search")
		}
		matches = matches[i+1:]
	}
	page := make([]finance.Transaction, min(len(matches), int(limit)))
	for i, index := range matches[:len(page)] {
		page[i] = d.Transactions[index]
		page[i].Note = ""
	}
	if len(matches) > len(page) {
		result["nextAfterId"] = page[len(page)-1].ID
	}
	result["records"] = transactionRows(page, d)
	return result, nil
}
