package main

import (
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestPhotoImportProblem(t *testing.T) {
	for _, tc := range []struct {
		text, items string
		block       bool
	}{
		{"thì lưu lại ngày 20 đi", `{"date":"2026-12-21","amount":164000}`, true},
		{"lưu ngày 20/12/2026", `{"date":"2026-11-20","amount":164000}`, true},
		{"lưu ngày 20", `{"date":"2026-12-20","amount":164000}`, false},
		{"lưu ngày 20", `{"items":[{"date":"2026-12-20","amount":164000},{"date":"2026-12-21","amount":15000}]}`, true},
		{"lưu đi", `{"items":[{"date":"2026-12-20","amount":179000},{"date":"2026-12-20","amount":15000},{"date":"2026-12-20","amount":164000}]}`, true},
		{"lưu đi", `{"items":[{"date":"2026-12-20","amount":15000},{"date":"2026-12-20","amount":164000}]}`, false},
	} {
		call := aiCall{Name: "record_transaction", Arguments: tc.items}
		if strings.Contains(tc.items, "items") {
			call.Name = "record_transactions"
		}
		if msg := photoImportProblem("[Ảnh] "+tc.text, &call, finance.Empty()); (msg != "") != tc.block {
			t.Errorf("%s %s: %q", tc.text, tc.items, msg)
		}
	}
}

func TestPhotoDateAnswer(t *testing.T) {
	turns := []aiMessage{{"user", "[Ảnh] lưu đi"}, {"assistant", "Chưa ghi sổ. Ngày nào?"}, {"user", "[Ảnh] 20/12"}}
	if photoDateAnswer(turns) != "ngày 20/12" {
		t.Fatal("lost pending save")
	}
	turns[0].Content = "[Ảnh] phân tích"
	if photoDateAnswer(turns) != "" {
		t.Fatal("analysis is not consent")
	}
}

func TestPhotoOverlap(t *testing.T) {
	expense := finance.Transaction{ID: "photo-a", Type: "expense", Amount: 63000, Date: "2026-12-21"}
	old := []finance.Transaction{expense}
	other := expense
	other.Amount++
	for _, text := range []string{"ghi 63k", "không phải khoản mới, 63k", "Khoản mới, 63k?"} {
		if photoOverlap(old, old, text) == "" {
			t.Fatal(text)
		}
	}
	if photoOverlap(old, old, "Khoản mới, ăn sáng 63k") != "" {
		t.Fatal("new")
	}
	if photoOverlap(old, []finance.Transaction{other}, "") != "" {
		t.Fatal("different amount")
	}
	batch := []finance.Transaction{other, expense}
	if photoOverlap(old, batch, "Khoản mới, ăn sáng 63k") == "" || photoOverlap(old, batch, "Các khoản mới, ghi cả hai") != "" {
		t.Fatal("batch")
	}
	for _, field := range []string{"date", "type", "id"} {
		v := expense
		switch field {
		case "date":
			v.Date = "2026-12-20"
		case "type":
			v.Type = "income"
		case "id":
			v.ID = "manual"
		}
		if photoOverlap([]finance.Transaction{v}, old, "") != "" {
			t.Fatal(field)
		}
	}
}

func TestPhotoOverlapGroupsEveryCollision(t *testing.T) {
	a := finance.Transaction{ID: "photo-a", Type: "expense", Date: "2026-12-21", Amount: 63000, Category: "Ăn sáng"}
	b := a
	b.ID, b.Amount, b.Category = "photo-b", 80000, "Xăng"
	c := a
	c.ID, c.Category = "photo-c", "Cafe"
	other := a
	other.Amount = 100000
	msg := photoOverlap([]finance.Transaction{b, c, a}, []finance.Transaction{a, c, other, b}, "ghi cả bốn")
	for _, part := range []string{"Chưa ghi khoản nào trong 4", "Đã ghi từ ảnh: Cafe, Ăn sáng", "Bạn vừa gửi: Ăn sáng, Cafe", "80.000 ₫", "Các khoản mới"} {
		if !strings.Contains(msg, part) {
			t.Fatal(msg)
		}
	}
	if strings.Count(msg, "63.000 ₫") != 1 || strings.Contains(msg, "100.000") {
		t.Fatal(msg)
	}
}

func TestPendingPhotoAgainstManualLedger(t *testing.T) {
	d := finance.Empty()
	const day = "2026-12-21"
	d.Transactions = []finance.Transaction{{ID: "manual", Date: day, Type: "expense", Amount: 50000}, {ID: "card", Date: day, Type: "expense", CardID: "visa", Amount: 30000}}
	d.Transfers = []finance.Transfer{{Date: day, Amount: 60000, Fee: 5000}}
	for _, n := range []int64{50000, 30000, 60000, 65000} {
		if pendingPhotoWarning(d, pendingPhoto{Amount: n, Date: day}) == "" || pendingPhotoWarning(d, pendingPhoto{Amount: n, Date: "2026-12-20"}) != "" {
			t.Fatal(n)
		}
	}
	for _, text := range []string{"Khoản mới, cà phê không đường", "Khoản mới, mua quà cho Mai"} {
		if !explicitNewPhoto(text, "Khoản mới") {
			t.Fatal(text)
		}
	}
	for _, text := range []string{"không phải khoản mới, ăn sáng", "Khoản mới, đừng ghi", "Khoản mới, ăn sáng?", "Khoản mới, ăn sáng à", "Khoản mới, ăn sáng, đừng ghi", "Khoản mới, không phải đâu", "Khoản mới, 50k", "Khoản mới, hình như trùng"} {
		if explicitNewPhoto(text, "Khoản mới") {
			t.Fatal(text)
		}
	}
}

func TestPhotoAmountVsQuantity(t *testing.T) {
	p := pendingPhoto{Amount: 87500, Date: "2026-12-21", Outgoing: true}
	for _, text := range []string{"2 trái cam", "ăn trưa 2 đứa", "ăn trưa 87.500đ"} {
		call := aiCall{Name: "photo_record_transaction", Arguments: `{"type":"expense","category":"Ăn uống"}`}
		if !resolvePending(&call, &p, nil, text) {
			t.Fatal(text)
		}
	}
}

func TestPhotoComparison(t *testing.T) {
	const day = "2026-12-21"
	d := finance.Empty()
	d.Transactions = []finance.Transaction{
		{ID: "meal", Date: day, Amount: 3e4, Type: "expense", Category: "Ăn uống", Note: "private"},
		{ID: "income", Date: day, Amount: 5e4, Type: "income", Category: "Thưởng"},
		{ID: "card", Date: day, Amount: 5e4, Type: "expense", CardID: "visa", Category: "OTP 123456"},
		{ID: "other", Date: day, Amount: 5e4, Type: "expense", Category: "Mua sắm"},
	}
	d.Receivables = []finance.Receivable{{BillID: "meal", Date: day, Amount: 2e4}}
	msg := pendingPhotoWarning(d, pendingPhoto{Date: day, Amount: 50000})
	for _, want := range []string{"4 khoản", "Chi chung · Ăn uống", "Thu · Thưởng", "Chi bằng thẻ", "1 khoản khác"} {
		if !strings.Contains(msg, want) {
			t.Fatal(msg)
		}
	}
	for _, bad := range []string{"private", "123456", "Mua sắm"} {
		if strings.Contains(msg, bad) {
			t.Fatal(msg)
		}
	}
	if pendingPhotoWarning(d, pendingPhoto{Date: day, Amount: 30000}) != "" {
		t.Fatal("personal share is not the transfer total")
	}
}

func TestPhotoGrossAndParts(t *testing.T) {
	p := pendingPhoto{Amount: 100000, Date: "2026-12-21", Outgoing: true}
	for _, tc := range []struct {
		name, args, text string
		ok               bool
	}{
		{"transfer", `{"fee":2000}`, "Chuyển 100k, phí 2k", true},
		{"transfer", `{"fee":2000}`, "Chuyển 90k, phí 2k", false},
		{"transfer", `{"fee":2000}`, "Chuyển 100k đã gồm phí 2k", false},
		{"transfer", `{"fee":2000}`, "Chuyển 100k", false},
		{"transfer", `{}`, "Chuyển 100k, phí 2k", false},
		{"transaction", `{"type":"expense"}`, "Ăn trưa 10 USD", false},
		{"shared_expense", `{"equal":true,"shares":[{"name":"Lan"}]}`, "Chia đôi với Lan, mỗi người 50k", true},
		{"shared_expense", `{"equal":true,"shares":[{"name":"Lan"}]}`, "Tổng 50k chia đôi với Lan", false},
		{"shared_expense", `{"personalAmount":40000,"shares":[{"name":"Lan","amount":60000}]}`, "Tôi 40k, Lan 60k", true},
		{"shared_expense", `{"personalAmount":40000,"shares":[{"name":"Lan","amount":60000}]}`, "Tôi 40k, Lan 70k", false},
	} {
		call := aiCall{Name: "photo_record_" + tc.name, Arguments: tc.args}
		if resolvePending(&call, &p, nil, tc.text) != tc.ok {
			t.Fatal(tc.text, call)
		}
	}
}

func TestDatedExpenseRecovery(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, spendZone)
	d := finance.Empty()
	parse := func(text string) (*aiCall, string) {
		return datedExpenseCall(d, datedExpenses.FindStringSubmatch(normalizedQuestion(text)), now)
	}
	call, issue := parse("Ghi chi 20/12: Ăn tối 164k; Đồ uống 15k")
	if issue != "" || call == nil || !strings.Contains(call.Arguments, "164000") || !strings.Contains(call.Arguments, "15000") || !strings.Contains(call.Arguments, "2026-12-20") {
		t.Fatal(call, issue)
	}
	if c, msg := parse("Ghi chi 20/12: Ăn tối 164k; Đồ uống 15k; Ăn sáng 179k"); c != nil || !strings.Contains(msg, "tổng") {
		t.Fatal(c, msg)
	}
	d.Transactions = []finance.Transaction{{Date: "2026-12-20", Type: "expense", Amount: 179000}}
	if c, msg := parse("Ghi chi 20/12: Ăn tối 164k; Đồ uống 15k"); c != nil || !strings.Contains(msg, "hóa đơn") {
		t.Fatal(c, msg)
	}
	if msg := photoImportProblem("[Ảnh] lưu đi", call, d); !strings.Contains(msg, "hóa đơn") {
		t.Fatal(msg)
	}
	d.Transactions[0].Date = "2026-12-19"
	if c, msg := parse("Ghi chi 20/12: Ăn tối 164k; Đồ uống 15k"); c == nil || msg != "" {
		t.Fatal(c, msg)
	}
	for _, q := range []string{"Ghi chi 31/11: Ăn tối 164k", "Ghi chi 22/12: Ăn tối 164k", "Ghi chi 20/12: Ăn tối 164k; Tổng 164k", "Ghi chi 20/12: Ăn tối 164 USD"} {
		if call, _ := parse(q); call != nil {
			t.Fatal(q)
		}
	}
}

func TestPhotoGroupingGuards(t *testing.T) {
	h := []aiMessage{{"user", "[Ảnh] đúng rồi ghi vào"}, {"assistant", "19/12/2026: 175.000 VND"}, {"user", "À ăn uống ấy ghi vào"}, {"assistant", unconfirmedChat}, {"user", "tổng tất cả là ăn uống"}}
	if photoGroupCategory(h) != "ăn uống" {
		t.Fatal(h)
	}
	for _, q := range []string{"tổng tất cả là ăn uống?", "đừng ghi tổng tất cả là ăn uống", "ăn uống"} {
		h[4].Content = q
		if photoGroupCategory(h) != "" {
			t.Fatal(q)
		}
	}
	h[4].Content = "tổng tất cả là ăn uống"
	h[3].Content = "Đã ghi sổ"
	if photoGroupCategory(h) != "" {
		t.Fatal("crossed a receipt")
	}
	const rows = `{"items":[{"type":"expense","date":"2026-12-19","wallet":"Ví","amount":85000},{"type":"expense","date":"2026-12-19","wallet":"Ví","amount":90000}]}`
	for _, bad := range []string{strings.Replace(rows, "12-19", "12-18", 1), strings.Replace(rows, "Ví", "Tiền mặt", 1), strings.Replace(rows, "expense", "income", 1), rows} {
		d := finance.Empty()
		if bad == rows {
			d.Transactions = []finance.Transaction{{Type: "expense", Date: "2026-12-19", Amount: 85000}}
		}
		call := aiCall{Name: "record_transactions", Arguments: bad}
		if groupPhotoExpenses(d, &call, "ăn uống") == "" || call.Name != "record_transactions" {
			t.Fatal(bad)
		}
	}
}

func TestPhotoContextIsolation(t *testing.T) {
	a := pendingPhoto{DraftID: "photo-1-0", Position: 1, Amount: 20000, Date: "2026-12-20", Outgoing: true, SuggestedCategory: "Tiền nhà", Confidence: 0.9, Examples: 2}
	b := a
	b.DraftID, b.Position = "photo-1-1", 2
	if !validPhotoContext(&a, []pendingPhoto{b}) || validPhotoContext(nil, []pendingPhoto{b}) || validPhotoContext(&a, []pendingPhoto{a}) {
		t.Fatal("draft isolation")
	}
	b.SuggestedCategory = "OTP 123456"
	if validPhotoContext(&a, []pendingPhoto{b}) {
		t.Fatal("sensitive hint")
	}
}
