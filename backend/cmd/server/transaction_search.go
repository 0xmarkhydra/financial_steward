package main

import (
	"cmp"
	"errors"
	"financialsteward/backend/internal/finance"
	"fmt"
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
	categoryMatches, walletMatches := map[string]bool{}, map[string]bool{}
	categoryQuery := query
	for alias, canonical := range categoryAliases {
		if query == searchText(alias) {
			categoryQuery = searchText(canonical)
			break
		}
	}
	compare := func(i, j int) int {
		a, b := &d.Transactions[i], &d.Transactions[j]
		if a.Date != b.Date {
			return cmp.Compare(b.Date, a.Date)
		}
		return cmp.Compare(b.ID, a.ID)
	}
	cursor := -1
	if after != "" {
		cursor = slices.IndexFunc(d.Transactions, func(t finance.Transaction) bool { return t.ID == after })
	}
	cursorMatched := after == ""
	count, remaining := 0, 0
	matches := make([]int, 0, int(limit)+1)
	var spent, income, refunds big.Int
	for i, t := range d.Transactions {
		if t.Date < from || to != "" && t.Date > to || amount != 0 && t.Amount != amount && int64(t.Amount)+shares[t.ID] != int64(amount) {
			continue
		}
		kind := t.Type
		if t.RefundOf != "" {
			kind = "refund"
		}
		if direction != "" && direction != kind {
			continue
		}
		if wallet != "" {
			match, known := walletMatches[t.Wallet]
			if !known {
				match = searchText(t.Wallet) == wallet
				walletMatches[t.Wallet] = match
			}
			if !match {
				continue
			}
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
		count++
		n := big.NewInt(int64(t.Amount))
		switch kind {
		case "expense":
			spent.Add(&spent, n)
		case "income":
			income.Add(&income, n)
		case "refund":
			refunds.Add(&refunds, n)
		}
		if i == cursor {
			cursorMatched = true
		}
		if cursor >= 0 && compare(i, cursor) <= 0 {
			continue
		}
		// Keep only this page in date/ID order. Totals still cover every match.
		remaining++
		if len(matches) == int(limit) && compare(i, matches[len(matches)-1]) >= 0 {
			continue
		}
		pos, _ := slices.BinarySearchFunc(matches, i, compare)
		matches = slices.Insert(matches, pos, i)
		matches = matches[:min(len(matches), int(limit))]
	}
	if !cursorMatched {
		return nil, errors.New("cursor no longer matches; restart search")
	}
	result := map[string]any{"currency": "VND", "matchCount": count, "expenseVND": spent.String(), "incomeVND": income.String(), "refundVND": refunds.String(), "netExpenseVND": new(big.Int).Sub(&spent, &refunds).String()}
	page := make([]finance.Transaction, len(matches))
	for i, index := range matches {
		page[i] = d.Transactions[index]
		page[i].Note = ""
	}
	if remaining > len(page) {
		result["nextAfterId"] = page[len(page)-1].ID
	}
	result["records"] = transactionRows(page, d)
	return result, nil
}

// A model-selected ID proves a lookup, not which identical entry the user meant.
func transactionChoice(d finance.Data, tool string, args map[string]any, receipt string, revision int64) *financeCard {
	var id string
	switch tool {
	case "correct_transaction", "record_refund":
		id, _ = args["transactionId"].(string)
	case "void_financial_record":
		if args["kind"] != "transaction" {
			return nil
		}
		id, _ = args["recordId"].(string)
	}
	if id == "" || id == receipt {
		return nil
	}
	i := slices.IndexFunc(d.Transactions, func(t finance.Transaction) bool { return t.ID == id })
	if i < 0 {
		return nil
	}
	target := d.Transactions[i]
	if target.RefundOf != "" {
		return nil
	}
	count := 0
	for _, t := range d.Transactions {
		if t.RefundOf == "" && t.Date == target.Date && t.Amount == target.Amount && t.Type == target.Type && strings.EqualFold(t.Category, target.Category) {
			count++
		}
	}
	if count < 2 {
		return nil
	}
	amount := target.Amount
	if target.Type == "expense" {
		amount = -amount
	}
	return &financeCard{Version: 1, Type: "transaction_choice", Title: "Chọn giao dịch", Date: target.Date, Category: target.Category, Amount: &amount, Currency: "VND", Revision: revision,
		Detail: fmt.Sprintf("Có %d khoản %s cùng ngày %s, mỗi khoản %s. Chưa thay đổi sổ. Bạn chọn đúng giao dịch trong danh sách nhé.", count, target.Category, target.Date, vnd(target.Amount))}
}
