package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"strings"
	"time"
)

func mcpToolResult(out any, failed bool) any {
	b, _ := json.Marshal(out)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(b)}}, "isError": failed}
}
func mcpExtraTools() []any {
	str := map[string]any{"type": "string"}
	date := map[string]any{"type": "string", "format": "date", "description": "YYYY-MM-DD; omit actual transaction dates only for today in Vietnam"}
	money := map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000, "description": "Whole VND"}
	integer := map[string]any{"type": "integer"}
	enum := func(values ...string) any { return map[string]any{"type": "string", "enum": values} }
	var tools []any
	add := func(name, description string, props map[string]any, required []string, write bool) {
		if write {
			props["requestKey"] = map[string]any{"type": "string", "minLength": 8, "maxLength": 100, "description": "Unique operation key; reuse EXACTLY on retry"}
			required = append(required, "requestKey")
		}
		tools = append(tools, map[string]any{"name": name, "description": description, "inputSchema": map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}, "annotations": map[string]any{"readOnlyHint": !write, "destructiveHint": name == "void_financial_record" || name == "correct_transaction", "idempotentHint": true, "openWorldHint": false}})
	}
	add("list_financial_records", "List recorded debts, receivables, transactions, cash plans and phuong groups. Use IDs for later writes. Requires expanded consent.", map[string]any{"kind": enum("debt", "receivable", "transaction", "cash_plan", "phuong_group", "rollover", "payment", "phuong_entry", "preferences", "budget")}, []string{"kind"}, false)
	add("record_transaction", "Record actual income or expense only; never use for loan principal. No bank transfer.", map[string]any{"type": enum("income", "expense"), "amount": money, "category": str, "date": date, "note": str, "need": enum("essential", "flexible"), "trigger": enum("planned", "impulse", "promotion", "emotion", "social")}, []string{"type", "amount", "category"}, true)
	add("record_loan_given", "Record money already lent to another person. Omit unknown due date; not an expense or transfer.", map[string]any{"borrower": str, "amount": money, "date": date, "dueDate": date, "note": str}, []string{"borrower", "amount"}, true)
	add("record_loan_repayment", "Record actual principal received, including partial repayment. Resolve loan ID first.", map[string]any{"loanId": str, "amount": money, "date": date}, []string{"loanId", "amount"}, true)
	add("record_debt", "Record a debt owed by the user. Amount is outstanding principal at start of tracking. Does not record income.", map[string]any{"name": str, "lender": str, "kind": enum("bank", "card", "personal", "installment", "other"), "amount": money, "minimum": money, "apr": map[string]any{"type": "number", "minimum": 0, "maximum": 1000}, "dueDay": integer, "date": date, "note": str}, []string{"name", "amount", "kind", "dueDay"}, true)
	add("record_debt_payment", "Record actual debt payment; supply separate principal, interest and fees. Resolve debt ID first.", map[string]any{"debtId": str, "principal": money, "interest": money, "fee": money, "date": date, "period": str, "note": str}, []string{"debtId", "principal", "interest", "fee"}, true)
	add("create_cash_plan", "Schedule expected future receipt or payment; not actual cash.", map[string]any{"title": str, "direction": enum("in", "out"), "amount": money, "dueDate": date, "note": str}, []string{"title", "direction", "amount", "dueDate"}, true)
	add("set_budget", "Set or update monthly category budget.", map[string]any{"category": str, "amount": money}, []string{"category", "amount"}, true)
	add("record_phuong_entry", "Record actual contribution, payout or fee for an existing phuong group. Resolve group ID first.", map[string]any{"groupId": str, "round": integer, "kind": enum("contribution", "payout", "fee"), "amount": money, "date": date, "note": str}, []string{"groupId", "round", "kind", "amount"}, true)
	add("create_phuong_group", "Record a phuong arrangement; no payment or transfer. Do not guess rounds or cycle.", map[string]any{"name": str, "organizer": str, "role": enum("member", "organizer"), "contribution": money, "cycle": enum("daily", "weekly", "monthly"), "startDate": date, "rounds": integer, "payoutRound": integer, "payoutExpected": money, "note": str}, []string{"name", "role", "contribution", "cycle", "startDate", "rounds"}, true)
	add("create_rollover", "Schedule a debt maturity/rollover marker, not a payment or refinance action. Resolve debt ID.", map[string]any{"debtId": str, "kind": enum("card", "loan"), "dueDate": date, "amount": money, "fee": money, "funding": enum("own", "bank_transfer", "refinance", "other"), "note": str}, []string{"debtId", "kind", "dueDate", "amount", "funding"}, true)
	add("update_rollover_status", "Mark an existing rollover completed or cancelled, without recording cash or changing debt principal.", map[string]any{"rolloverId": str, "status": enum("completed", "cancelled"), "date": date}, []string{"rolloverId", "status"}, true)
	add("settle_cash_plan", "Record an actual completed receipt/payment once, linked to the cash plan. Not for loan principal, phuong or debt repayments; use their dedicated tools.", map[string]any{"planId": str, "amount": money, "date": date, "category": str}, []string{"planId", "amount", "category"}, true)
	add("cancel_cash_plan", "Cancel an uncompleted expected cashflow only. No money movement.", map[string]any{"planId": str}, []string{"planId"}, true)
	add("set_loan_due_date", "Set the explicitly agreed repayment date for an existing loan.", map[string]any{"loanId": str, "dueDate": date}, []string{"loanId", "dueDate"}, true)
	add("update_financial_preferences", "Update only provided budget assumptions. Do not invent missing income or reserves.", map[string]any{"monthlyIncome": money, "essentials": money, "reserve": money, "strategy": enum("avalanche", "snowball")}, []string{}, true)
	add("correct_transaction", "Correct an existing standalone income/expense record. Resolve ID and get explicit user confirmation of changes first; preserve unprovided fields.", map[string]any{"transactionId": str, "amount": money, "category": str, "date": date, "note": str, "reason": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"transactionId", "reason", "confirmed"}, true)
	add("void_financial_record", "Remove an erroneous standalone transaction, debt payment, loan repayment or phuong entry; requires explicit user confirmation and reason. Restores debt principal where applicable. Does not reverse any real bank transfer.", map[string]any{"kind": enum("transaction", "payment", "loan_receipt", "phuong_entry"), "recordId": str, "reason": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"kind", "recordId", "reason", "confirmed"}, true)
	return tools
}
func isMCPExtra(name string) bool {
	for _, t := range mcpExtraTools() {
		if t.(map[string]any)["name"] == name {
			return true
		}
	}
	return false
}
func validateExtra(name string, args map[string]any) error {
	for _, t := range mcpExtraTools() {
		tool := t.(map[string]any)
		if tool["name"] != name {
			continue
		}
		schema := tool["inputSchema"].(map[string]any)
		props := schema["properties"].(map[string]any)
		for _, k := range schema["required"].([]string) {
			if _, ok := args[k]; !ok {
				return fmt.Errorf("missing %s", k)
			}
		}
		for k, v := range args {
			p, ok := props[k].(map[string]any)
			if !ok {
				return fmt.Errorf("unknown argument %s", k)
			}
			switch p["type"] {
			case "string":
				s, ok := v.(string)
				if !ok || strings.TrimSpace(s) == "" || len(s) > 2000 {
					return fmt.Errorf("invalid %s", k)
				}
				if vals, ok := p["enum"].([]string); ok {
					found := false
					for _, x := range vals {
						if s == x {
							found = true
						}
					}
					if !found {
						return fmt.Errorf("invalid %s", k)
					}
				}
				if p["format"] == "date" {
					d, e := time.Parse("2006-01-02", s)
					if e != nil || d.Format("2006-01-02") != s {
						return fmt.Errorf("invalid %s", k)
					}
				}
			case "boolean":
				if _, ok := v.(bool); !ok {
					return fmt.Errorf("invalid %s", k)
				}
			case "number", "integer":
				n, ok := v.(float64)
				if !ok || n < 0 || n > 9000000000000000 || (p["type"] == "integer" && n != float64(int64(n))) {
					return fmt.Errorf("invalid %s", k)
				}
			}
		}
		return nil
	}
	return fmt.Errorf("unknown tool")
}
func applyMCPWrite(d *finance.Data, name string, args map[string]any, recordID, today string) (any, error) {
	if err := validateExtra(name, args); err != nil {
		return nil, err
	}
	s := func(k string) string { v, _ := args[k].(string); return strings.TrimSpace(v) }
	n := func(k string) float64 { v, _ := args[k].(float64); return v }
	date := s("date")
	if date == "" {
		date = today
	}
	if date > today {
		return nil, fmt.Errorf("actual transaction date cannot be in future")
	}
	amount := n("amount")
	var output any
	switch name {
	case "record_transaction":
		v := finance.Transaction{ID: recordID, Type: s("type"), Amount: amount, Category: s("category"), Date: date, Note: s("note"), Need: s("need"), Trigger: s("trigger")}
		d.Transactions = append(d.Transactions, v)
		output = v
	case "record_loan_given":
		v := finance.Receivable{ID: recordID, Borrower: s("borrower"), Amount: amount, Date: date, DueDate: s("dueDate"), Note: s("note"), Receipts: []finance.LoanReceipt{}}
		d.Receivables = append(d.Receivables, v)
		output = v
	case "record_loan_repayment":
		found := false
		for i := range d.Receivables {
			l := &d.Receivables[i]
			if l.ID != s("loanId") {
				continue
			}
			found = true
			l.Receipts = append(l.Receipts, finance.LoanReceipt{ID: recordID, Amount: amount, Date: date})
			output = *l
			break
		}
		if !found {
			return nil, fmt.Errorf("loan not found")
		}
	case "record_debt":
		if amount <= 0 {
			return nil, fmt.Errorf("amount must be positive")
		}
		v := finance.Debt{ID: recordID, Name: s("name"), Lender: s("lender"), Kind: s("kind"), Original: amount, Balance: amount, APR: n("apr"), Minimum: n("minimum"), DueDay: int(n("dueDay")), CreatedAt: date, Note: s("note")}
		d.Debts = append(d.Debts, v)
		output = v
	case "record_debt_payment":
		v := finance.Payment{ID: recordID, DebtID: s("debtId"), Date: date, Period: s("period"), Principal: n("principal"), Interest: n("interest"), Fee: n("fee"), Note: s("note")}
		found := false
		for i := range d.Debts {
			if d.Debts[i].ID == v.DebtID {
				found = true
				d.Debts[i].Balance -= v.Principal
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("debt not found")
		}
		d.Payments = append(d.Payments, v)
		output = v
	case "create_cash_plan":
		v := finance.CashPlan{ID: recordID, Title: s("title"), Direction: s("direction"), Amount: amount, DueDate: s("dueDate"), Status: "planned", Note: s("note")}
		d.CashPlans = append(d.CashPlans, v)
		output = v
	case "set_budget":
		v := finance.Budget{Category: s("category"), Limit: amount}
		found := false
		for i := range d.Budgets {
			if d.Budgets[i].Category == v.Category {
				d.Budgets[i] = v
				found = true
				break
			}
		}
		if !found {
			d.Budgets = append(d.Budgets, v)
		}
		output = v
	case "record_phuong_entry":
		v := finance.PhuongEntry{ID: recordID, GroupID: s("groupId"), Round: int(n("round")), Kind: s("kind"), Amount: amount, Date: date, Note: s("note")}
		d.PhuongEntries = append(d.PhuongEntries, v)
		output = v
	case "create_phuong_group":
		v := finance.PhuongGroup{ID: recordID, Name: s("name"), Organizer: s("organizer"), Role: s("role"), Contribution: n("contribution"), Cycle: s("cycle"), StartDate: s("startDate"), Rounds: int(n("rounds")), PayoutRound: int(n("payoutRound")), PayoutExpected: n("payoutExpected"), Status: "active", Note: s("note")}
		d.PhuongGroups = append(d.PhuongGroups, v)
		output = v
	case "create_rollover":
		v := finance.Rollover{ID: recordID, DebtID: s("debtId"), Kind: s("kind"), DueDate: s("dueDate"), Amount: amount, Fee: n("fee"), Funding: s("funding"), Status: "planned", Note: s("note")}
		d.Rollovers = append(d.Rollovers, v)
		output = v
	case "update_rollover_status":
		for i := range d.Rollovers {
			v := &d.Rollovers[i]
			if v.ID != s("rolloverId") {
				continue
			}
			if v.Status != "planned" {
				return nil, fmt.Errorf("rollover already closed")
			}
			v.Status = s("status")
			if v.Status == "completed" {
				v.CompletedAt = date
			}
			output = *v
			break
		}
	case "settle_cash_plan", "cancel_cash_plan":
		for i := range d.CashPlans {
			v := &d.CashPlans[i]
			if v.ID != s("planId") {
				continue
			}
			if v.Status != "planned" {
				return nil, fmt.Errorf("cash plan already closed")
			}
			if name == "cancel_cash_plan" {
				v.Status = "cancelled"
			} else {
				typ := "expense"
				if v.Direction == "in" {
					typ = "income"
				}
				d.Transactions = append(d.Transactions, finance.Transaction{ID: recordID, Type: typ, Amount: amount, Category: s("category"), Date: date, Note: "Theo lịch: " + v.Title})
				v.Status = "completed"
				v.CompletedAt = date
				v.LinkedTransactionID = recordID
			}
			output = *v
			break
		}
	case "set_loan_due_date":
		for i := range d.Receivables {
			v := &d.Receivables[i]
			if v.ID == s("loanId") {
				v.DueDate = s("dueDate")
				output = *v
				break
			}
		}
	case "update_financial_preferences":
		p := &d.Preferences
		changed := false
		if _, ok := args["monthlyIncome"]; ok {
			p.MonthlyIncome = n("monthlyIncome")
			changed = true
		}
		if _, ok := args["essentials"]; ok {
			p.Essentials = n("essentials")
			changed = true
		}
		if _, ok := args["reserve"]; ok {
			p.Reserve = n("reserve")
			changed = true
		}
		if _, ok := args["strategy"]; ok {
			p.Strategy = s("strategy")
			changed = true
		}
		if !changed {
			return nil, fmt.Errorf("provide at least one preference")
		}
		output = *p
	case "correct_transaction":
		if args["confirmed"] != true {
			return nil, fmt.Errorf("explicit confirmation required")
		}
		for _, p := range d.CashPlans {
			if p.LinkedTransactionID == s("transactionId") {
				return nil, fmt.Errorf("linked cash plan transaction cannot be corrected separately")
			}
		}
		for i := range d.Transactions {
			v := &d.Transactions[i]
			if v.ID != s("transactionId") {
				continue
			}
			changed := false
			if _, ok := args["amount"]; ok {
				v.Amount = amount
				changed = true
			}
			if _, ok := args["category"]; ok {
				v.Category = s("category")
				changed = true
			}
			if _, ok := args["date"]; ok {
				v.Date = date
				changed = true
			}
			if _, ok := args["note"]; ok {
				v.Note = s("note")
				changed = true
			}
			if !changed {
				return nil, fmt.Errorf("provide at least one correction")
			}
			output = *v
			break
		}
	case "void_financial_record":
		if args["confirmed"] != true {
			return nil, fmt.Errorf("explicit confirmation required")
		}
		target := s("recordId")
		switch s("kind") {
		case "transaction":
			for _, p := range d.CashPlans {
				if p.LinkedTransactionID == target {
					return nil, fmt.Errorf("linked cash plan transaction cannot be voided separately")
				}
			}
			for i, v := range d.Transactions {
				if v.ID == target {
					output = v
					d.Transactions = append(d.Transactions[:i], d.Transactions[i+1:]...)
					break
				}
			}
		case "payment":
			for i, v := range d.Payments {
				if v.ID == target {
					for j := range d.Debts {
						if d.Debts[j].ID == v.DebtID {
							d.Debts[j].Balance += v.Principal
							break
						}
					}
					output = v
					d.Payments = append(d.Payments[:i], d.Payments[i+1:]...)
					break
				}
			}
		case "loan_receipt":
			for i := range d.Receivables {
				l := &d.Receivables[i]
				for j, v := range l.Receipts {
					if v.ID == target {
						output = v
						l.Receipts = append(l.Receipts[:j], l.Receipts[j+1:]...)
						break
					}
				}
				if output != nil {
					break
				}
			}
		case "phuong_entry":
			for i, v := range d.PhuongEntries {
				if v.ID == target {
					output = v
					d.PhuongEntries = append(d.PhuongEntries[:i], d.PhuongEntries[i+1:]...)
					break
				}
			}
		}
	default:
		return nil, fmt.Errorf("unknown write tool")
	}
	if output == nil {
		return nil, fmt.Errorf("record not found")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return output, nil
}
func (a *server) mcpExtra(ctx context.Context, userID, name string, args map[string]any) (any, error) {
	if err := validateExtra(name, args); err != nil {
		return nil, err
	}
	if name == "list_financial_records" {
		var raw []byte
		if err := a.db.QueryRowContext(ctx, "SELECT data FROM financial_states WHERE user_id=$1", userID).Scan(&raw); err != nil {
			return nil, fmt.Errorf("cannot load records")
		}
		d, err := finance.Decode(raw)
		if err != nil {
			return nil, err
		}
		var records any
		switch args["kind"] {
		case "debt":
			records = d.Debts
		case "receivable":
			records = d.Receivables
		case "transaction":
			if len(d.Transactions) > 100 {
				records = d.Transactions[len(d.Transactions)-100:]
			} else {
				records = d.Transactions
			}
		case "cash_plan":
			records = d.CashPlans
		case "phuong_group":
			records = d.PhuongGroups
		case "rollover":
			records = d.Rollovers
		case "payment":
			records = d.Payments
		case "phuong_entry":
			records = d.PhuongEntries
		case "preferences":
			records = d.Preferences
		case "budget":
			records = d.Budgets
		}
		return map[string]any{"records": records, "currency": "VND", "note": "Recorded data only; transaction list limited to last 100 stored entries"}, nil
	}
	key, _ := args["requestKey"].(string)
	if len(key) < 8 || len(key) > 100 || strings.TrimSpace(key) != key {
		return nil, fmt.Errorf("invalid requestKey")
	}
	payload, _ := json.Marshal(args)
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(append([]byte(name+":"), payload...)))
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot begin write")
	}
	defer tx.Rollback()
	var raw []byte
	var revision int64
	if err = tx.QueryRowContext(ctx, "SELECT revision,data FROM financial_states WHERE user_id=$1 FOR UPDATE", userID).Scan(&revision, &raw); err != nil {
		return nil, fmt.Errorf("cannot load financial state")
	}
	var storedFingerprint string
	var stored []byte
	err = tx.QueryRowContext(ctx, "SELECT fingerprint,result FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2", userID, key).Scan(&storedFingerprint, &stored)
	if err == nil {
		if fingerprint != storedFingerprint {
			return nil, fmt.Errorf("requestKey already used with different arguments")
		}
		return json.RawMessage(stored), nil
	}
	if err != sql.ErrNoRows {
		return nil, fmt.Errorf("cannot check request receipt")
	}
	previous, err := finance.Decode(raw)
	if err != nil {
		return nil, err
	}
	next, err := finance.Decode(raw)
	if err != nil {
		return nil, err
	}
	recordID, err := id()
	if err != nil {
		return nil, fmt.Errorf("cannot generate record ID")
	}
	today := time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02")
	record, err := applyMCPWrite(&next, name, args, recordID, today)
	if err != nil {
		return nil, err
	}
	revision++
	raw, err = json.Marshal(next)
	if err != nil {
		return nil, fmt.Errorf("cannot serialize state")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE financial_states SET data=$1,revision=$2,updated_at=now() WHERE user_id=$3", raw, revision, userID); err != nil {
		return nil, fmt.Errorf("cannot update state")
	}
	for _, c := range financeStateChanges(previous, next) {
		if _, err = tx.ExecContext(ctx, "INSERT INTO financial_journal (user_id,revision,event_type,action,record_id,title,amount) VALUES ($1,$2,$3,$4,$5,$6,$7)", userID, revision, c.Kind, c.Action, c.ID, c.Title, c.Amount); err != nil {
			return nil, fmt.Errorf("cannot write audit journal")
		}
	}
	if name == "void_financial_record" || name == "correct_transaction" {
		record = map[string]any{"affectedRecord": record, "reason": args["reason"], "operation": name}
	}
	result := map[string]any{"saved": true, "revision": revision, "record": record, "currency": "VND", "note": "Recorded only; no money transferred"}
	raw, err = json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("cannot serialize receipt")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO mcp_write_receipts(user_id,request_key,fingerprint,result) VALUES($1,$2,$3,$4)", userID, key, fingerprint, raw); err != nil {
		return nil, fmt.Errorf("cannot store receipt")
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit uncertain; retry with same requestKey")
	}
	return result, nil
}
