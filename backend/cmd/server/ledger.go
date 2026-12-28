package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"financialsteward/backend/internal/finance"
	"log"
	"maps"
	"math/big"
	"strings"
	"time"
)

// Each component is one balanced VND pair. Only actual events generate pairs.
// Amounts are always positive; a reversal swaps the two accounts.
type leg struct{ Kind, ID, Part string }
type pair struct {
	Day, Debit, Credit string
	Amount             int64
}
type book map[leg]pair

func postings(d finance.Data) book {
	b := make(book, len(d.Transactions)+len(d.Payments)+len(d.Debts))
	put := func(kind, id, part, day, debit, credit string, n int64) {
		if n != 0 {
			b[leg{kind, id, part}] = pair{day, debit, credit, n}
		}
	}
	cash := func(wallet string) string { return "cash:" + strings.ToLower(wallet) }
	for _, t := range d.Transactions {
		account := cash(t.Wallet)
		if t.CardID != "" {
			account = "debt:" + t.CardID
		}
		debit, credit := "expense:"+t.Category, account
		if t.RefundOf != "" {
			debit, credit = account, debit
		} else if t.Type == "income" {
			debit, credit = account, "income:"+t.Category
		}
		put("transaction", t.ID, "amount", t.Date, debit, credit, int64(t.Amount))
	}
	positions := map[string]finance.Position{}
	for _, e := range d.Investments {
		p := positions[e.Name]
		principal, gain, loss := p.Apply(e)
		positions[e.Name] = p
		asset, w := "investment:"+e.Name, cash(e.Wallet)
		switch e.Operation {
		case "opening":
			put("investment", e.ID, "opening", e.Date, asset, "equity:opening", e.Amount)
		case "invest":
			put("investment", e.ID, "fund", e.Date, asset, w, e.Amount)
		case "fee":
			put("investment", e.ID, "fee", e.Date, "fee:investment", w, e.Amount)
		default:
			put("investment", e.ID, "principal", e.Date, w, asset, principal)
			put("investment", e.ID, "profit", e.Date, w, "income:investment", gain)
			put("investment", e.ID, "pending", e.Date, w, "pending:investment", e.Amount-principal-gain)
			put("investment", e.ID, "loss", e.Date, "loss:investment", asset, loss)
		}
	}
	for _, t := range d.Transfers {
		put("transfer", t.ID, "amount", t.Date, cash(t.To), cash(t.From), t.Amount)
		put("transfer", t.ID, "fee", t.Date, "fee:transfer", cash(t.From), t.Fee)
	}
	for _, v := range d.Debts {
		account := "debt:" + v.ID
		other := "equity:opening"
		if v.Origin == "new_cash" {
			put("debt", v.ID, "received", v.CreatedAt, cash(v.Wallet), account, int64(v.CashReceived))
			other = "pending:disbursement"
		} else if v.Origin == "non_cash" {
			other = "pending:noncash"
		}
		put("debt", v.ID, "other", v.CreatedAt, other, account, int64(v.Original)-int64(v.CashReceived))
	}
	for _, p := range d.Payments {
		put("payment", p.ID, "principal", p.Date, "debt:"+p.DebtID, cash(p.Wallet), int64(p.Principal))
		put("payment", p.ID, "interest", p.Date, "interest:paid", cash(p.Wallet), int64(p.Interest))
		put("payment", p.ID, "fee", p.Date, "fee:debt", cash(p.Wallet), int64(p.Fee))
	}
	for _, r := range d.DebtReconciliations {
		delta := int64(r.Before) - int64(r.After)
		debit, credit := "debt:"+r.DebtID, "equity:debt_reconciliation"
		if delta < 0 {
			delta, debit, credit = -delta, credit, debit
		}
		put("debt_reconciliation", r.ID, "principal", r.AsOf, debit, credit, delta)
	}
	for _, v := range d.Receivables {
		account := "receivable:" + v.ID
		source := cash(v.Wallet)
		if v.Origin == "opening" {
			source = "equity:opening"
		}
		if v.CardID != "" {
			source = "debt:" + v.CardID
		}
		put("receivable", v.ID, "principal", v.Date, account, source, int64(v.Amount))
		for _, p := range v.Receipts {
			put("loan_receipt", p.ID, "principal", p.Date, cash(p.Wallet), account, int64(p.Amount))
			put("loan_receipt", p.ID, "interest", p.Date, cash(p.Wallet), "interest:received", int64(p.Interest))
		}
	}
	for _, p := range d.PhuongEntries {
		debit, credit := "phuong:"+p.GroupID, cash(p.Wallet)
		if p.Kind == "payout" {
			debit, credit = credit, debit
		} else if p.Kind == "fee" {
			debit = "fee:phuong"
		}
		put("phuong_entry", p.ID, p.Kind, p.Date, debit, credit, int64(p.Amount))
	}
	return b
}

// financial_states is locked by the caller. A revision gap after an older
// deployment is repaired from the last posted book, never by deleting history.
func syncLedger(ctx context.Context, tx *sql.Tx, user string, rev int64, before, after finance.Data, source string, added []finance.Transaction) error {
	var old book
	if added == nil {
		old = postings(before)
	} else {
		after = finance.Data{Transactions: added}
	}
	if err := ensureLedger(ctx, tx, user, rev-1, func() book {
		if added != nil {
			return postings(before)
		}
		return old
	}); err != nil {
		return err
	}
	if err := appendPairs(ctx, tx, user, rev, old, postings(after), source); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE ledger_checkpoint SET revision=$2 WHERE user_id=$1", user, rev)
	return err
}

func ensureLedger(ctx context.Context, tx *sql.Tx, user string, rev int64, snapshot func() book) error {
	var checkpoint int64
	err := tx.QueryRowContext(ctx, "SELECT revision FROM ledger_checkpoint WHERE user_id=$1", user).Scan(&checkpoint)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	var prior book
	if err == nil {
		if checkpoint == rev {
			return nil
		}
		if checkpoint > rev {
			return errors.New("ledger ahead of state")
		}
		prior, err = readLedger(ctx, tx, user)
		if err != nil {
			return err
		}
	}
	if err = appendPairs(ctx, tx, user, rev, prior, snapshot(), "snapshot"); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO ledger_checkpoint(user_id,revision) VALUES($1,$2)
 ON CONFLICT(user_id) DO UPDATE SET revision=excluded.revision`, user, rev)
	return err
}

func appendPairs(ctx context.Context, tx *sql.Tx, user string, rev int64, old, next book, source string) error {
	type entry struct {
		leg
		pair
		Reversal bool
	}
	var changes []entry
	for k, p := range old {
		if next[k] != p {
			p.Debit, p.Credit = p.Credit, p.Debit
			changes = append(changes, entry{k, p, true})
		}
	}
	for k, p := range next {
		if old[k] != p {
			changes = append(changes, entry{k, p, false})
		}
	}
	for len(changes) > 0 {
		n := min(len(changes), 2000)
		raw, err := json.Marshal(changes[:n])
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO ledger_pairs(user_id,revision,source,kind,record_id,part,day,debit,credit,amount,reversal)
 SELECT $1,$2,$3,"Kind","ID","Part","Day","Debit","Credit","Amount","Reversal" FROM jsonb_to_recordset($4::jsonb)
 AS v("Kind" text,"ID" text,"Part" text,"Day" date,"Debit" text,"Credit" text,"Amount" bigint,"Reversal" boolean)`, user, rev, source, raw)
		if err != nil {
			return err
		}
		changes = changes[n:]
	}
	return nil
}

// Fold the actual postings, including all corrections, not just the newest row.
func readLedger(ctx context.Context, tx *sql.Tx, user string) (book, error) {
	rows, err := tx.QueryContext(ctx, `SELECT kind,record_id,part,to_char(day,'YYYY-MM-DD'),
 CASE WHEN reversal THEN credit ELSE debit END, CASE WHEN reversal THEN debit ELSE credit END,
 amount, sum(CASE WHEN reversal THEN -1 ELSE 1 END) AS copies
 FROM ledger_pairs WHERE user_id=$1 GROUP BY 1,2,3,4,5,6,7
 HAVING sum(CASE WHEN reversal THEN -1 ELSE 1 END) <> 0`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	b := book{}
	for rows.Next() {
		var k leg
		var p pair
		var copies int
		if err = rows.Scan(&k.Kind, &k.ID, &k.Part, &p.Day, &p.Debit, &p.Credit, &p.Amount, &copies); err != nil {
			return nil, err
		}
		if copies != 1 || b[k].Amount != 0 {
			return nil, errors.New("unmatched ledger reversal")
		}
		b[k] = p
	}
	return b, rows.Err()
}

type ledgerCheck struct {
	Revision int64  `json:"revision"`
	Pairs    int    `json:"activePairs"`
	Matched  bool   `json:"matched"`
	Message  string `json:"message"`
}

func reconciles(d finance.Data, b book) bool {
	// Compare principal and cash independently of the journal or posting count.
	balances := map[string]*big.Int{}
	add := func(key string, n int64) {
		if balances[key] == nil {
			balances[key] = new(big.Int)
		}
		balances[key].Add(balances[key], big.NewInt(n))
	}
	dated := func(day, account string) string {
		if strings.HasPrefix(account, "cash:") {
			return "cash:" + day + ":" + strings.TrimPrefix(account, "cash:")
		}
		return account
	}
	for _, p := range b {
		add(dated(p.Day, p.Debit), p.Amount)
		add(dated(p.Day, p.Credit), -p.Amount)
	}
	for _, v := range d.Debts {
		add("debt:"+v.ID, int64(v.Balance))
	}
	for _, v := range d.Receivables {
		add("receivable:"+v.ID, -int64(v.Amount))
		for _, p := range v.Receipts {
			add("receivable:"+v.ID, int64(p.Amount))
		}
	}
	d.ForEachCashFlow(func(day, wallet string, n int64, _ bool) { add(dated(day, "cash:"+strings.ToLower(wallet)), -n) })
	for key, n := range balances {
		if n.Sign() != 0 && (strings.HasPrefix(key, "cash:") || strings.HasPrefix(key, "debt:") || strings.HasPrefix(key, "receivable:")) {
			return false
		}
	}
	return true
}

func (a *server) checkLedger(ctx context.Context, user string) (ledgerCheck, error) {
	var result ledgerCheck
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var raw []byte
	if err = tx.QueryRowContext(ctx, "SELECT revision,data FROM financial_states WHERE user_id=$1 FOR UPDATE", user).Scan(&result.Revision, &raw); err != nil {
		return result, err
	}
	d, err := finance.Decode(raw)
	if err != nil {
		return result, err
	}
	result, err = verifyBook(ctx, tx, user, result.Revision, d)
	if err != nil || !result.Matched {
		return result, err
	}
	return result, tx.Commit()
}

func verifyBook(ctx context.Context, tx *sql.Tx, user string, revision int64, d finance.Data) (ledgerCheck, error) {
	result := ledgerCheck{Revision: revision}
	want := postings(d)
	if err := ensureLedger(ctx, tx, user, result.Revision, func() book { return want }); err != nil {
		return result, err
	}
	b, err := readLedger(ctx, tx, user)
	if err != nil {
		return result, err
	}
	result.Pairs = len(b)
	result.Matched = maps.Equal(want, b) && reconciles(d, b)
	switch {
	case !result.Matched:
		result.Message = "Sổ và bút toán chưa khớp. Cú chưa điều chỉnh số dư. Hãy kiểm tra các lần sửa và thanh toán gần đây."
	case result.Pairs == 0:
		result.Message = "Chưa có giao dịch thực tế để đối soát."
	default:
		result.Message = "Đã đối soát **" + formatCount(result.Pairs) + " bút toán**. Biến động tiền, dư nợ và khoản phải thu khớp với sổ. Chưa đối chiếu với ngân hàng."
	}
	return result, nil
}

// One pass in primary-key order per deployment. Each book commits independently;
// busy accounts stay on the foreground fallback or the next deployment.
func (a *server) backfillBooks(ctx context.Context) {
	cursor := "00000000-0000-0000-0000-000000000000"
	done, failed := 0, 0
	defer func() { log.Printf("financial backfill: ready=%d failed=%d", done, failed) }()
	for ctx.Err() == nil {
		step, cancel := context.WithTimeout(ctx, 30*time.Second)
		user, err := a.backfillNext(step, cursor)
		cancel()
		if err != nil {
			failed++
		} else if user != "" {
			done++
		}
		if user == "" {
			return
		}
		cursor = user
	}
}

func (a *server) backfillNext(ctx context.Context, cursor string) (string, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var user string
	var revision int64
	var raw []byte
	var rebuild bool
	err = tx.QueryRowContext(ctx, `SELECT s.user_id,s.revision,s.data,
 (i.revision IS DISTINCT FROM s.revision OR i.path_version IS DISTINCT FROM 4)
 FROM financial_states s LEFT JOIN spend_index i USING(user_id)
 LEFT JOIN ledger_checkpoint l USING(user_id)
 WHERE s.user_id>$1 AND s.revision>0 AND
 (l.revision IS DISTINCT FROM s.revision OR i.revision IS DISTINCT FROM s.revision OR i.path_version IS DISTINCT FROM 4)
 ORDER BY s.user_id LIMIT 1 FOR UPDATE OF s SKIP LOCKED`, cursor).Scan(&user, &revision, &raw, &rebuild)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	d, err := finance.Decode(raw)
	if err != nil {
		return user, err
	}
	report, err := verifyBook(ctx, tx, user, revision, d)
	if err != nil {
		return user, err
	}
	if !report.Matched {
		return user, errors.New("ledger mismatch")
	}
	if rebuild {
		if err = syncSpendIndex(ctx, tx, user, revision, nil, d.SpendingTransactions(), true); err != nil {
			return user, err
		}
	}
	return user, tx.Commit()
}
