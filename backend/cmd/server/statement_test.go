package main

import (
	"context"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
)

func TestCompareStatement(t *testing.T) {
	const day = "2026-12-12"
	d := finance.Empty()
	d.Transfers = []finance.Transfer{{Date: day, Amount: 2e6, Fee: 5000}}
	d.Payments = []finance.Payment{{Date: day, Principal: 3e5, Interest: 2e4}}
	d.Transactions = []finance.Transaction{{Date: day, Amount: 5e4, Type: "expense"}}
	doc := "Ngày giao dịch;Ghi nợ;Ghi có;Nội dung\r\n12/12/2026;2.005.000,00;;SECRET\n2026-12-12;0;2,000,000;ignored\n2026-12-12;320000;;private\n12/12/2026;50 000;;note\n12/12/2026;50.000;;copy\n12/12/2026;;70000;salary\n31/02/2026;33;;invalid"
	if !statementRequest.MatchString(normalizedQuestion("[Tài liệu] Đối chiếu sao kê với sổ")) {
		t.Fatal("wrong intent")
	}
	table, _ := parseStatement(doc)
	msg := table.compare(d)
	if !strings.Contains(msg, "3 có thể khớp · 1 chưa thấy · 2 cần phân biệt · 1 chưa đọc được") || strings.Contains(msg, "SECRET") || !strings.Contains(msg, "70.000 ₫") {
		t.Fatal(msg)
	}
	for _, v := range []string{"10,5", "1.20.000", "1e10", "USD", "1,000.000", "9000000000000001"} {
		if _, ok := statementAmount(v); ok {
			t.Fatal(v)
		}
	}
	for _, doc := range []string{"Date,Amount\n2026-12-12,150000", "Ngày\tGhi nợ\tGhi có\n12/12/2026\t10\t20", "Date,Debit,Currency\n2026-12-12,222,USD"} {
		if s, ok := parseStatement(doc); !ok || len(s.invalid) != 1 {
			t.Fatal(doc, s)
		}
	}
}

func TestImportStatement(t *testing.T) {
	d := finance.Empty()
	doc := "sheet1\nA1: Ngày | B1: Ghi nợ | C1: Ghi có\nA2: 2026-12-12 | B2: 50000\nA3: 2026-12-13 | C3: 75000"
	c := aiCall{Name: "record_transactions", Arguments: `{"items":[{"date":"2026-12-13","amount":75000,"type":"income","category":"Lương"},{"date":"2026-12-12","amount":50000,"type":"expense","category":"Ăn"}]}`}
	if msg := importCheck(c, d, doc); msg != "" {
		t.Fatal(msg)
	}
	for _, bad := range []string{strings.Replace(doc, "50000", "50001", 1), strings.Replace(doc, "C3:", "B3:", 1), doc + "\nA4: 2026-12-14 | C4: 10", doc + "\nsheet2", strings.Replace(doc, "C3:", "C2:", 1)} {
		if importCheck(c, d, bad) == "" {
			t.Fatal("unsafe proposal", bad)
		}
	}
	d.Payments = []finance.Payment{{Date: "2026-12-12", Principal: 45000, Fee: 5000}}
	if importCheck(c, d, doc) == "" {
		t.Fatal("debt paid twice")
	}
	table, _ := parseStatement(doc)
	if msg := table.preflight(doc, d); !strings.Contains(msg, "trùng") || !strings.Contains(msg, "50.000 ₫") {
		t.Fatal(msg)
	}
}

func importCheck(call aiCall, d finance.Data, doc string) string {
	s, _ := parseStatement(doc)
	if msg := s.preflight(doc, d); msg != "" {
		return msg
	}
	_, msg := s.validateCall(&call, d)
	return msg
}

func testStatementRefs(t *testing.T, a *server, owner, other string) {
	ctx := context.Background()
	const doc = "Ngày,Loại,Số tiền,Nội dung,Mã giao dịch\n2026-01-01,Chi,50000,Ăn,REF001\n2026-01-01,Chi,50000,Taxi,REF002"
	load := func(user string, d finance.Data) statement {
		table, ok := parseStatement(doc)
		if !ok || strings.Contains(table.redacted, "REF00") || !strings.Contains(table.redacted, "Dòng nguồn") {
			t.Fatal(table)
		}
		if err := a.linkStatement(ctx, user, d, &table); err != nil {
			t.Fatal(err)
		}
		return table
	}
	d := finance.Empty()
	table := load(owner, d)
	if msg := table.preflight(doc, d); msg != "" {
		t.Fatal(msg)
	}
	const args = `{"items":[{"sourceRow":2,"date":"2026-01-01","type":"expense","category":"Taxi","amount":50000},{"sourceRow":1,"date":"2026-01-01","type":"expense","category":"Ăn","amount":50000}]}`
	for _, bad := range []string{strings.Replace(args, "2,", "1,", 1), strings.Replace(args, `"sourceRow":2,`, "", 1)} {
		if _, msg := table.validateCall(&aiCall{Name: "record_transactions", Arguments: bad}, d); msg == "" {
			t.Fatal("ambiguous binding")
		}
	}
	call := aiCall{Name: "record_transactions", Arguments: args}
	refs, msg := table.validateCall(&call, d)
	if msg != "" || refs[0] != table.refs[1] || refs[1] != table.refs[0] || strings.Contains(call.Arguments, "sourceRow") {
		t.Fatal(msg, refs)
	}
	action := aiAction{Name: call.Name, StatementRefs: refs}
	if err := json.Unmarshal([]byte(call.Arguments), &action.Args); err != nil {
		t.Fatal(err)
	}
	write := func(key string) error {
		action.Args["requestKey"] = key
		_, err := a.writeWithTurn(ctx, owner, action.Name, action.Args, nil, nil, &action)
		return err
	}
	if err := write("stmt-first"); err != nil {
		t.Fatal(err)
	}
	if err := write("stmt-first"); err != nil {
		t.Fatal(err)
	}
	if err := write("stmt-second"); err == nil {
		t.Fatal("reused reference accepted")
	}
	var raw []byte
	if err := a.db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	d, err := finance.Decode(raw)
	if err != nil || len(d.Transactions) != 2 || strings.Contains(string(raw), "REF00") {
		t.Fatal(d, err)
	}
	table = load(owner, d)
	if table.linked[refs[0]] != d.Transactions[0].ID || !strings.Contains(table.compare(d), "2 khớp mã") {
		t.Fatal(table.compare(d))
	}
	d.Transactions[0].Amount++
	if !strings.Contains(table.compare(d), "Dòng 2") || !strings.Contains(table.compare(d), "50.001 ₫") || !strings.Contains(table.compare(d), "1 mã cần kiểm tra") || !strings.Contains(table.preflight(doc, d), "trùng") {
		t.Fatal(table.compare(d))
	}
	if alt := load(other, finance.Empty()); len(alt.linked) > 0 || alt.refs[0] == table.refs[0] {
		t.Fatal("cross-user reference")
	}
	if msg := load(owner, finance.Empty()).compare(finance.Empty()); !strings.Contains(msg, "2 mã cần kiểm tra") || strings.Count(msg, "Đã xóa khỏi sổ") != 2 {
		t.Fatal("deleted transactions must not silently reappear")
	}
}
