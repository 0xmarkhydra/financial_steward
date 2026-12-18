package main

import (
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
	msg := compareStatement(doc, d)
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
	if _, msg := checkTable(doc, d, importCandidates(d)); !strings.Contains(msg, "trùng") || !strings.Contains(msg, "50.000 ₫") {
		t.Fatal(msg)
	}
}
