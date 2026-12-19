package main

import (
	"context"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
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

func TestStatementDirectionAndPrivacy(t *testing.T) {
	doc := "Ngày;Ghi nợ;Ghi có;Loại;Nội dung;Số tài khoản;Số dư;Trạng thái\n" +
		"19/12/2026;50000;;Thu;Xe;999999999;5000000;Thành công\n" +
		"19/12/2026;;60000;Chi;Ăn;999999999;5000000;Thành công\n" +
		"19/12/2026;90000;;Chi;Taxi;999999999;5000000;Bị từ chối\n" +
		"19/12/2026;85.000,00;;Chi;Trà sữa;999999999;5000000;Thành công"
	s, ok := parseStatement(doc)
	if !ok || len(s.invalid) != 2 || s.preflight(doc, finance.Empty()) == "" {
		t.Fatal("conflicting direction accepted")
	}
	selected, _ := s.newRows(finance.Empty(), "2026-12-19")
	if len(selected.rows) != 1 || selected.rows[0].delta != -85000 {
		t.Fatal(selected.rows)
	}
	got := selected.document()
	if !strings.Contains(got, "Trà sữa") || !strings.Contains(got, "85000") || strings.Contains(got, "999999999") || strings.Contains(got, "5000000") {
		t.Fatal(got)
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
		if !ok || strings.Contains(table.document(), "REF00") || !strings.Contains(table.document(), "Dòng nguồn") {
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

func TestSelectNewStatementRows(t *testing.T) {
	const day = "2026-12-19"
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{ID: "old", Date: day, Type: "expense", Amount: 50e3},
		{ID: "edited", Date: day, Type: "expense", Amount: 55e3},
		{ID: "unlinked", Date: day, Type: "expense", Amount: 70e3},
	}
	doc := "Ngày,Loại,Số tiền,Nội dung,Mã giao dịch\n" +
		"2026-12-19,Chi,50000,OLD,REF001\n" +
		"2026-12-19,Chi,50000,NEW,REF002\n" +
		"2026-12-19,Chi,50000,EDITED,REF003\n" +
		"2026-12-19,Chi,70000,UNLINKED,REF004\n" +
		"2026-12-19,Chi,80000,DELETED,REF005\n" +
		"2026-12-19,Chi,95000,REPEAT,REF006\n" +
		"2026-12-19,Chi,95000,REPEAT,REF006\n" +
		"2026-12-20,Chi,65000,FUTURE,REF007\n" +
		"31/02/2026,Chi,55000,INVALID,REF008\n2026-12-19,Chi,65000,ALSO,REF008"
	s, ok := parseStatement(doc)
	if !ok {
		t.Fatal(doc)
	}
	s.tagged = map[string]bool{"old": true, "edited": true}
	s.linked = map[string]string{"REF001": "old", "REF003": "edited", "REF005": "gone"}
	next, summary := s.newRows(d, day)
	if len(next.rows) != 1 || next.lines[0] != 2 || next.ref(0) != "REF002" || !strings.HasPrefix(summary, "1 dòng đã có · 8 dòng cần kiểm tra:") {
		t.Fatal(next, summary)
	}
	for _, want := range []string{"3 (mã cũ", "4 (có thể trùng sổ)", "5 (đã xóa khỏi sổ)", "6, 7 (mã lặp trong tệp)", "8 (ngày trong tương lai)", "9, 10 (kiểm tra ngày"} {
		if !strings.Contains(summary, want) || strings.Contains(summary, "REF") {
			t.Fatal(summary)
		}
	}
	if text := next.document(); !strings.Contains(text, "NEW") || strings.Contains(text, "REF") || strings.Count(text, "\n") != 2 {
		t.Fatal(text)
	}
	if problem := next.preflight(doc, d); problem != "" {
		t.Fatal(problem)
	}
	call := aiCall{Name: "record_transaction", Arguments: `{"sourceRow":1,"amount":50000,"date":"2026-12-19","type":"expense","category":"Ăn"}`}
	refs, problem := next.validateCall(&call, d)
	if problem != "" || len(refs) != 1 || refs[0] != "REF002" {
		t.Fatal(refs, problem)
	}
	if !newRowsRequest.MatchString(normalizedQuestion("[Tài liệu] Chỉ ghi dòng mới")) || newRowsRequest.MatchString("[tài liệu] đừng ghi dòng mới") {
		t.Fatal("intent")
	}
}

func TestStatementSplitDebit(t *testing.T) {
	const date = "2026-12-12"
	doc := "Ngày,Loại,Số tiền,Mã GD\n2026-12-12,Chi,600000,BILL01"
	table, _ := parseStatement(doc)
	for _, card := range []string{"", "card"} {
		d := finance.Empty()
		d.Transactions = []finance.Transaction{{ID: "meal", CardID: card, Type: "expense", Category: "Ăn", Amount: 200000, Date: date}}
		d.Receivables = []finance.Receivable{
			{BillID: "meal", CardID: card, Date: date, Amount: 200000, Receipts: []finance.LoanReceipt{{Date: date, Amount: 50000}}},
			{BillID: "meal", CardID: card, Date: date, Amount: 200000},
		}
		if next, _ := table.newRows(d, date); len(next.rows) != 0 || table.preflight(doc, d) == "" {
			t.Fatal("duplicate gross", card)
		}
		got := cashCandidates(d, false)
		if (got[movement{date, -600000}] == 1) != (card == "") || got[movement{date, -200000}] != 0 || got[movement{date, 50000}] != 1 {
			t.Fatal(got)
		}
	}
}

func TestEmailStatement(t *testing.T) {
	for _, ref := range []string{"GD123456", ""} {
		doc := bankEmailHeader + "2025-09-03\tChi\t86400\tCà phê\t" + ref + "\tEmail ngân hàng"
		table, ok := parseStatement(doc)
		if !ok || len(table.rows) != 1 || table.ref(0) != ref || table.rows[0] != (movement{"2025-09-03", -86400}) {
			t.Fatal(table)
		}
		model := table.document()
		if strings.Contains(model, "GD123456") || strings.Contains(model, "Mã giao dịch") || !strings.Contains(model, "Cà phê") {
			t.Fatal(model)
		}
	}
}

func TestNewStatementBatches(t *testing.T) {
	const day = "2026-12-19"
	doc := "Ngày\tMã GD\tGhi nợ\tGhi có"
	for i := 1; i <= 15; i++ {
		doc += fmt.Sprintf("\n%s\tREF%03d\t50000\t", day, i)
	}
	doc = strings.Replace(doc, "REF015", "REF001", 1)
	for _, raw := range []string{doc, strings.TrimSpace(doc)} {
		s, ok := parseStatement(raw)
		if !ok || len(s.rows) != 15 || len(s.invalid) != 0 {
			t.Fatal(s)
		}
		d := finance.Empty()
		if s.preflight(raw, d) == "" {
			t.Fatal("partial import without new-only request")
		}
		batch, note := s.newRows(d, day)
		if len(batch.rows) != 12 || batch.ref(0) != "REF002" || batch.ref(11) != "REF013" || !strings.Contains(note, "1, 15") || !strings.Contains(note, "Còn 1 dòng mới") {
			t.Fatal(note, batch.refs)
		}
		s.linked = map[string]string{}
		s.tagged = map[string]bool{}
		for _, ref := range batch.refs {
			s.linked[ref] = ref
			s.tagged[ref] = true
			d.Transactions = append(d.Transactions, finance.Transaction{ID: ref, Date: day, Type: "expense", Amount: 50000})
		}
		last, summary := s.newRows(d, day)
		if len(last.rows) != 1 || last.ref(0) != "REF014" || !strings.Contains(summary, "12 dòng đã có") || last.preflight(raw, d) != "" {
			t.Fatal(summary, last.refs)
		}
	}
	if _, ok := parseStatement(strings.Replace(doc, "50000\t\n", "50000\n", 1)); ok {
		t.Fatal("accepted malformed interior row")
	}
}

func TestStatementNonSpendingRows(t *testing.T) {
	const day = "2026-12-19"
	doc := "Số tiền,Ngày,Loại,Nội dung,Mã GD"
	for i, label := range []string{"Chuyển khoản nội bộ", "HOAN TIEN DON HANG", "Thanh toán dư nợ thẻ tín dụng", "TRA NO VAY", "Chờ xử lý", "Tổng cộng", "Trà sữa"} {
		kind := "Chi"
		if i == 1 {
			kind = "Thu"
		}
		doc += fmt.Sprintf("\n%d,%s,%s,%s,REF%03d", 50000+i, day, kind, label, i)
	}
	s, ok := parseStatement(doc)
	d := finance.Empty()
	if !ok || len(s.special) != 6 || !strings.Contains(s.preflight(doc, d), "Dòng 1") || !strings.Contains(s.compare(d), "7 dòng") {
		t.Fatal(s)
	}
	next, msg := s.newRows(d, day)
	if len(next.rows) != 1 || next.ref(0) != "REF006" || !strings.Contains(next.document(), "Trà sữa") || strings.Contains(next.document(), "HOAN") || !strings.Contains(msg, "2 (hoàn tiền") || !strings.Contains(msg, "3 (trả thẻ") {
		t.Fatal(msg, next.document())
	}
	malformed := doc + "\n300,2026-12-19,Chi"
	broken, _ := parseStatement(malformed)
	if broken.preflight(malformed, d) == "" || broken.preflight("Ngày giao dịch | Ghi nợ | Ghi có", d) == "" {
		t.Fatal("malformed statement fell back to free text")
	}
}

func TestStatementStatus(t *testing.T) {
	d := finance.Empty()
	for _, status := range []string{"Hủy", "Chờ duyệt", "Đang chờ xác nhận", "NOT COMPLETED", "", "IN_PROGRESS", "99", "Thành công nhưng đã hủy"} {
		doc := "Ngày,Chi,Trạng thái giao dịch,Mã GD\n2026-12-12,50000," + status + ",BANK01\n2026-12-12,70000,Đã hạch toán,BANK02"
		table, ok := parseStatement(doc)
		batch, summary := table.newRows(d, "2026-12-19")
		if !ok || len(batch.rows) != 1 || batch.ref(0) != "BANK02" || !strings.Contains(summary, "1 (chưa xác nhận thành công)") || table.preflight(doc, d) == "" || !strings.Contains(table.compare(d), "kiểm tra trạng thái") || strings.Contains(table.compare(d), "cùng số tiền") {
			t.Fatal(status, summary, table)
		}
	}
}
