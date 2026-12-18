package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"financialsteward/backend/internal/finance"
)

// A receipt reference is valid for one specific chat turn and ledger revision.
// The server interprets the user's words. Model output cannot supply a new target.
type receiptTurn struct {
	Owner    string `json:"owner"`
	Thread   string `json:"conversationId"`
	Record   string `json:"transactionId"`
	Revision int64  `json:"revision"`
	Text     string `json:"text"`
}

var changeAmount = regexp.MustCompile(`^(?:đổi|sửa|chỉnh)(?: (?:khoản|giao dịch) vừa rồi)? (?:thành|lại thành|là) ([1-9][0-9]{0,11}) *(k|nghìn|ngàn|tr|triệu|đ|đồng|₫|vnd)$`)
var deleteLatest = regexp.MustCompile(`^(?:xóa|xoá|hủy|huỷ) (?:khoản|giao dịch) (?:vừa rồi|vừa ghi|vừa thêm|vừa sửa|này|đó)$`)

func (t receiptTurn) key(op string, rev int64) string {
	return fmt.Sprintf("turn-%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%s/%d", t.Thread, t.Record, op, rev))))
}
func (t receiptTurn) command() (string, map[string]any) {
	text := strings.TrimRight(strings.ToLower(strings.Join(strings.Fields(t.Text), " ")), ".!")
	args := map[string]any{"reason": text, "confirmed": true}
	var op string
	switch {
	case deleteLatest.MatchString(text):
		op = "void_financial_record"
		args["kind"] = "transaction"
		args["recordId"] = t.Record
	case text == "hoàn tác" || text == "hoàn tác xóa" || text == "khôi phục khoản vừa xóa":
		op = "restore_transaction"
		args["transactionId"] = t.Record
	default:
		m := changeAmount.FindStringSubmatch(text)
		if m == nil {
			return "", nil
		}
		n, _ := strconv.ParseInt(m[1], 10, 64)
		switch m[2] {
		case "k", "nghìn", "ngàn":
			n *= 1000
		case "tr", "triệu":
			n *= 1000000
		}
		if n > 9_000_000_000_000_000 {
			return "", nil
		}
		op = "correct_transaction"
		args["transactionId"] = t.Record
		args["amount"] = float64(n)
	}
	args["requestKey"] = t.key(op, t.Revision)
	return op, args
}

func (a *server) receiptCommand(w http.ResponseWriter, r *http.Request, s session) {
	var turn receiptTurn
	if !decode(w, r, &turn) {
		return
	}
	name, args := turn.command()
	if turn.Owner != s.user.ID || !validReminderUUID(turn.Thread) || !validReminderUUID(turn.Record) || turn.Revision < 1 || len(turn.Text) > 240 || name == "" {
		fail(w, 400, "Cần chỉ rõ một giao dịch và thao tác.")
		return
	}
	result, err := a.writeWithTurn(r.Context(), s.user.ID, name, args, &turn.Revision, &turn, nil)
	if err != nil {
		fail(w, 409, "Hãy kiểm tra lại giao dịch trong sổ.")
		return
	}
	response(w, 200, result)
}

func (t receiptTurn) check(ctx context.Context, tx *sql.Tx, owner, op string, rev int64) error {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT messages->-1->'card' FROM ai_chats WHERE user_id=$1 AND id=$2 AND messages->-1->>'role'='assistant' FOR UPDATE`, owner, t.Thread).Scan(&raw)
	if err != nil {
		return err
	}
	var card financeCard
	if json.Unmarshal(raw, &card) != nil || card.Type != "transaction" || card.Version != 1 || card.ID != t.Record || card.Revision != rev || (op == "restore_transaction") != (card.Status == "Đã xóa") {
		return errors.New("stale or ambiguous receipt")
	}
	return nil
}

// The deleted row stays in the original write receipt. Restore only that
// server snapshot, never transaction fields supplied by a caller.
func (t receiptTurn) restore(ctx context.Context, tx *sql.Tx, owner string, d *finance.Data) (any, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT result->'record'->'affectedRecord' FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2 AND result->'record'->>'operation'='void_financial_record' AND result->>'revision'=$3`, owner, t.key("void_financial_record", t.Revision-1), strconv.FormatInt(t.Revision, 10)).Scan(&raw)
	if err != nil {
		return nil, err
	}
	var v finance.Transaction
	if json.Unmarshal(raw, &v) != nil || v.ID != t.Record {
		return nil, errors.New("missing archived transaction")
	}
	for _, r := range d.Transactions {
		if r.ID == v.ID {
			return nil, errors.New("already restored")
		}
	}
	if err := adjustCard(d, v.CardID, v.Spending()); err != nil {
		return nil, err
	}
	d.Transactions = append(d.Transactions, v)
	return v, d.Validate()
}

func (t receiptTurn) appendChat(ctx context.Context, tx *sql.Tx, owner string, card financeCard) error {
	reply := map[string]any{"role": "assistant", "content": card.Status + " · " + card.Title + " · " + vnd(*card.Amount), "card": card}
	if card.Status != "Đã xóa" {
		reply["transactionIds"] = []string{card.ID}
	}
	data, err := json.Marshal([]any{map[string]string{"role": "user", "content": t.Text}, reply})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE ai_chats SET messages=messages || $3::jsonb,updated_at=now() WHERE user_id=$1 AND id=$2`, owner, t.Thread, data)
	return err
}
