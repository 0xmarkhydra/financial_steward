package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Only the fields needed to bind a proposal. Never accept an image, OCR text or asset ID here.
type pendingPhoto struct {
	Position          int     `json:"position,omitempty"`
	Amount            int64   `json:"amount"`
	Date              string  `json:"date"`
	Outgoing          bool    `json:"outgoing"`
	DraftID           string  `json:"draftId,omitempty"`
	SuggestedCategory string  `json:"suggestedCategory,omitempty"`
	Examples          int     `json:"examples,omitempty"`
	Confidence        float64 `json:"confidence,omitempty"`
}

var photoID = regexp.MustCompile(`^photo-[0-9]{1,20}-[0-9]{1,8}$`)

func (p pendingPhoto) valid() bool {
	if p.Position < 0 || p.Position > 100000 || !validDraftDate(p.Date) || p.Amount <= 0 || p.Amount > 9e15 || p.DraftID != "" && !photoID.MatchString(p.DraftID) {
		return false
	}
	if p.SuggestedCategory == "" {
		return p.Examples == 0 && p.Confidence == 0
	}
	return p.Outgoing && p.DraftID != "" && strings.TrimSpace(p.SuggestedCategory) != "" && utf8.RuneCountInString(p.SuggestedCategory) <= 100 && !strings.ContainsAny(p.SuggestedCategory, "\r\n") && !secretChat.MatchString(p.SuggestedCategory) && (p.Examples == 1 && p.Confidence == 0.65 || p.Examples >= 2 && p.Examples <= 8 && p.Confidence == 0.9)
}

func validPhotoContext(selected *pendingPhoto, others []pendingPhoto) bool {
	if len(others) == 0 {
		return true
	}
	if len(others) > 12 || selected == nil || selected.DraftID == "" || selected.Position < 1 {
		return false
	}
	ids := map[string]bool{selected.DraftID: true}
	positions := map[int]bool{selected.Position: true}
	for _, p := range others {
		if !p.valid() || p.DraftID == "" || ids[p.DraftID] || p.Position < 1 || positions[p.Position] {
			return false
		}
		ids[p.DraftID] = true
		positions[p.Position] = true
	}
	return true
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

var extraTransferFee = regexp.MustCompile(`(?:^|[ ,;])(?:phí(?: chuyển khoản)?(?: thêm| riêng| là)?|thêm phí|fee)[: ]+$`)
var includedFee = regexp.MustCompile(`(?:gồm|bao|tính cả|cả|kèm) (?:cả )?phí|(?:including|includes) (?:the )?fee`)
var photoGross = regexp.MustCompile(`(?:^|[ ,;])(?:tổng(?: cộng| tiền| bill| hóa đơn)?|hết|total)(?: là)?[: ]+$`)

func photoAmountsMatch(name string, args map[string]any, photo pendingPhoto, text string) bool {
	if foreignAmount.MatchString(text) {
		return false
	}
	q := spendKey(text)
	fee, _ := args["fee"].(float64)
	feeSeen := false
	shares, _ := args["shares"].([]any)
	for _, span := range amountToken.FindAllStringIndex(q, -1) {
		// "2 tô", "2 đứa" and "2 trái" are counts, not currency.
		if next, _ := utf8.DecodeRuneInString(q[span[1]:]); unicode.IsLetter(next) {
			continue
		}
		n, ok := chatVND(q[span[0]:span[1]], true)
		if !ok {
			continue
		}
		prefix := q[:span[0]]
		if name == "photo_record_transfer" && extraTransferFee.MatchString(prefix) {
			if fee != n || feeSeen || includedFee.MatchString(q) {
				return false
			}
			feeSeen = true
			continue
		}
		if n == float64(photo.Amount) {
			continue
		}
		if name != "photo_record_shared_expense" || photoGross.MatchString(prefix) {
			return false
		}
		if args["equal"] == true {
			if n*float64(len(shares)+1) != float64(photo.Amount) {
				return false
			}
			continue
		}
		matched := args["personalAmount"] == n
		for _, v := range shares {
			row, _ := v.(map[string]any)
			if row["amount"] == n {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return fee == 0 || feeSeen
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
		if !photoAmountsMatch(call.Name, args, *photo, text) {
			return false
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
