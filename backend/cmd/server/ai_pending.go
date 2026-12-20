package main

import (
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Only the fields needed to bind a proposal. Never accept an image, OCR text or asset ID here.
type pendingPhoto struct {
	Amount   int64  `json:"amount"`
	Date     string `json:"date"`
	Outgoing bool   `json:"outgoing"`
}

type draftExpense struct {
	Category string `json:"category"`
	Amount   int64  `json:"amount,omitempty"`
	Date     string `json:"date"`
	Wallet   string `json:"wallet,omitempty"`
}

type pendingBatch struct {
	Known   []draftExpense `json:"known"`
	Missing draftExpense   `json:"missing"`
}

func validDraftDate(date string) bool {
	_, err := time.Parse(time.DateOnly, date)
	return err == nil
}

func (b pendingBatch) valid() bool {
	if len(b.Known) < 1 || len(b.Known) > 11 {
		return false
	}
	for i, row := range append(b.Known[:len(b.Known):len(b.Known)], b.Missing) {
		if !validDraftDate(row.Date) || row.Amount < 0 || row.Amount > 9e15 || i < len(b.Known) && row.Amount == 0 ||
			strings.TrimSpace(row.Category) == "" || len(row.Category) > 400 || len(row.Wallet) > 400 || disclosedSecret.MatchString(row.Category) {
			return false
		}
	}
	return true
}

func resolvePending(call *aiCall, photo *pendingPhoto, batch *pendingBatch, text string) bool {
	var args map[string]any
	if json.Unmarshal([]byte(call.Arguments), &args) != nil || args == nil {
		return false
	}
	switch call.Name {
	case "photo_record_transaction", "photo_record_transfer", "photo_record_shared_expense":
		if photo == nil || args["amount"] != nil || args["date"] != nil || photo.Outgoing && args["type"] == "income" {
			return false
		}
		if call.Name == "photo_record_transaction" {
			q := spendKey(text)
			for _, span := range amountToken.FindAllStringIndex(q, -1) {
				token := q[span[0]:span[1]]
				// "2 tô", "2 đứa" and "2 trái" are counts, not currency.
				if next, _ := utf8.DecodeRuneInString(q[span[1]:]); unicode.IsLetter(next) {
					continue
				}
				if amount, ok := chatVND(token, true); ok && amount != float64(photo.Amount) {
					return false
				}
			}
		}
		args["amount"], args["date"] = photo.Amount, photo.Date
		call.Name = strings.TrimPrefix(call.Name, "photo_")
	case "complete_expenses":
		if batch == nil || len(args) != 1 {
			return false
		}
		missing := batch.Missing
		if amount, ok := singleVND(text); ok && amount > 0 && args["amount"] == amount {
			missing.Amount = int64(amount)
		} else if args["acceptSuggested"] != true || missing.Amount == 0 || amountToken.MatchString(text) {
			return false
		}
		items := make([]map[string]any, 0, len(batch.Known)+1)
		for _, row := range append(batch.Known, missing) {
			item := map[string]any{"category": row.Category, "amount": row.Amount, "date": row.Date, "type": "expense"}
			if row.Wallet != "" {
				item["wallet"] = row.Wallet
			}
			items = append(items, item)
		}
		args = map[string]any{"items": items}
		call.Name = "record_transactions"
	default:
		return false
	}
	raw, _ := json.Marshal(args)
	call.Arguments = string(raw)
	return true
}
