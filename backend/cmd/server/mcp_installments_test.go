package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestQuoteFollowUp(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", RepaymentType: "installment", Original: 50e6, Balance: 50e6, Minimum: 2e6, DueDay: 25, CreatedAt: "2026-01-01"}}
	begin := []aiMessage{{"user", "Lãi suất Shinhan bao nhiêu?"}, {"assistant", interestReply(d, "Shinhan", true)}}
	turns := begin
	for _, step := range []struct{ answer, want string }{
		{"30 kỳ", "trả cố định bao nhiêu"},
		{"2 triệu/tháng", "Chi phí gồm lãi và phí ≈ 14,63%/năm"},
		{"không phí, không bảo hiểm", "Lãi suất ≈ 14,63%/năm"},
	} {
		turns = append(turns, aiMessage{"user", step.answer})
		got := quoteFollowUp(d, turns)
		if !strings.Contains(got, step.want) {
			t.Fatal(step.answer, got)
		}
		turns = append(turns, aiMessage{"assistant", got})
	}
	turns[6].Content = "Không có"
	if got := quoteFollowUp(d, turns[:7]); !strings.Contains(got, "14,63%/năm") || !strings.Contains(got, "Phí: 0 ₫") {
		t.Fatal(got)
	}
	turns = append(turns[:6], aiMessage{"user", "Kỳ cuối trả 1 triệu"})
	preview := quoteFollowUp(d, turns)
	if !strings.Contains(preview, "Tổng trả 59.000.000 ₫") || !strings.HasSuffix(preview, feePrompt) {
		t.Fatal(preview)
	}
	turns = append(turns, aiMessage{"assistant", preview}, aiMessage{"user", "1 triệu"})
	got := quoteFollowUp(d, turns)
	if !strings.Contains(got, "Lãi còn lại: 8.000.000 ₫") || !strings.Contains(got, "12,02%/năm") {
		t.Fatal(got)
	}
	turns[len(turns)-1].Content = "50k/tháng"
	question := quoteFollowUp(d, turns)
	if !strings.Contains(question, "50.000 ₫ mỗi kỳ") || strings.Contains(question, "%/năm") {
		t.Fatal(question)
	}
	turns = append(turns, aiMessage{"assistant", question}, aiMessage{"user", "đã gồm"})
	got = quoteFollowUp(d, turns)
	if !strings.Contains(got, "Tổng trả 59.000.000 ₫") || !strings.Contains(got, "Lãi còn lại: 7.500.000 ₫ · Phí: 1.500.000 ₫") || !strings.Contains(got, "11,30%/năm") {
		t.Fatal(got)
	}
	turns[len(turns)-1].Content = "trả thêm"
	got = quoteFollowUp(d, turns)
	if !strings.Contains(got, "Tổng trả 60.500.000 ₫") || !strings.Contains(got, "Lãi còn lại: 9.000.000 ₫") || !strings.Contains(got, "13,45%/năm") {
		t.Fatal(got)
	}
	turns[len(turns)-1].Content = "không biết"
	if got := quoteFollowUp(d, turns); got != "" {
		t.Fatal(got)
	}
	ask := func(text string) string { return quoteFollowUp(d, append(begin, aiMessage{"user", text})) }
	countQuestion := ask("2tr/tháng")
	for _, answer := range []string{"30", "30 kỳ", "30 thang"} {
		next := []aiMessage{begin[0], begin[1], {"user", "2tr/tháng"}, {"assistant", countQuestion}, {"user", answer}}
		got := quoteFollowUp(d, next)
		if !strings.HasSuffix(got, feePrompt) || !strings.Contains(got, "14,63%/năm") {
			t.Fatal(answer, got)
		}
	}
	for _, answer := range []string{"30 ky, 2 trieu/thang, khong phi", "30 tháng; mỗi tháng 2 triệu; không phí", "30 ky moi ky tra 2tr ko phi"} {
		if got := ask(answer); !strings.Contains(got, "Lãi suất ≈ 14,63%/năm") {
			t.Fatal(answer, got)
		}
	}
	if got := ask("30 kỳ, 2,5tr/tháng, không phí"); !strings.Contains(got, "Lãi còn lại: 25.000.000 ₫") {
		t.Fatal(got)
	}
	if got := ask("Cố định 2 triệu cả gốc và lãi, còn 30 kỳ bằng nhau, tổng phí 1 triệu"); !strings.Contains(got, "Lãi còn lại: 9.000.000 ₫") {
		t.Fatal(got)
	}
	if got := ask("30 kỳ, 2 triệu, phí 50k/tháng"); !strings.Contains(got, "hay phải trả thêm") {
		t.Fatal(got)
	}
	for _, text := range []string{"30 kỳ, 2 triệu, phí 50k/tháng, tổng phí 50k", "tối thiểu 2 triệu, 30 kỳ", "30 kỳ, 2 triệu, 3 triệu", "30 kỳ, 2 triệu, không phí?", "đã trả 2 triệu", "30 kỳ, 2 triệu, kỳ cuối 1 triệu, kỳ cuối 3 triệu", "30 kỳ, 2 triệu, tổng phí 50k/tháng"} {
		if got := ask(text); got != "" {
			t.Fatal(text, got)
		}
	}
	d.Debts[0].Balance = 48e6
	if got := ask("30 kỳ, 2 triệu, không phí"); got != "" {
		t.Fatal(got)
	}
	d.Debts[0].Balance = 50e6
	d.Debts = append(d.Debts, d.Debts[0])
	if got := ask("30 kỳ, 2 triệu, không phí"); got != "" {
		t.Fatal(got)
	}
}

func TestMonthlyInterestQuote(t *testing.T) {
	d := finance.Empty()
	v := finance.Debt{ID: "loan", Name: "Shinhan", Kind: "bank", Original: 50e6, Balance: 40e6, Minimum: 2e6, InterestExpected: 500000, InterestDueDay: 12, DueDay: 25, CreatedAt: "2026-01-01"}
	d.Debts = []finance.Debt{v}
	for _, got := range []string{interestReply(d, v.Name, true), debtReceiptTerms(v, "")} {
		if !strings.Contains(got, "12,00%/năm trên gốc ban đầu") || !strings.Contains(got, "500.000 ₫/tháng") {
			t.Fatal(got)
		}
	}
	v.APR = 11.5
	if got := debtReceiptTerms(v, ""); !strings.Contains(got, "11,5%/năm") || strings.Count(got, "%/năm") != 1 {
		t.Fatal(got)
	}
	v.APR, v.Kind = 0, "card"
	if debtRate(v) != "" {
		t.Fatal("card opening balance is not the interest basis")
	}
	v.Kind, v.InterestExpected = "bank", 0
	if debtRate(v) != "" {
		t.Fatal("minimum is not interest")
	}
}

func TestInstallmentMCP(t *testing.T) {
	d := finance.Empty()
	d.Debts = append(d.Debts, finance.Debt{ID: "loan", Name: "Example", Kind: "installment", Original: 3000, Balance: 3000, APR: 63, Minimum: 1800, DueDay: 10, CreatedAt: "2026-12-10"})
	rows := []any{map[string]any{"date": "2027-01-10", "principal": float64(1500), "interest": float64(300), "fee": float64(0)}, map[string]any{"date": "2027-02-10", "principal": float64(1500), "interest": float64(100), "fee": float64(0)}}
	_, err := applyMCPWrite(&d, "set_debt_installments", map[string]any{"debtId": "loan", "installments": rows, "requestKey": "schedule-one"}, "id", "2026-12-12")
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyMCPWrite(&d, "set_debt_payoff_terms", map[string]any{"debtId": "loan", "percent": float64(5), "verified": false, "source": "Example assumption", "requestKey": "terms-one"}, "id", "2026-12-12")
	if err != nil {
		t.Fatal(err)
	}
	q := finance.EstimatePayoff(d.Debts[0], map[string]any{})
	if q["estimatedFee"] != float64(150) || q["feeVerified"] != false || q["estimatedTotal"] != nil {
		t.Fatal(q)
	}
	q = finance.EstimatePayoff(d.Debts[0], map[string]any{"accruedInterest": float64(20), "otherFees": float64(0)})
	if q["estimatedTotal"] != float64(3170) {
		t.Fatal(q)
	}
	_, err = applyMCPWrite(&d, "record_debt_payment", map[string]any{"debtId": "loan", "principal": float64(1500), "interest": float64(300), "fee": float64(0), "period": "2027-01", "date": "2027-01-10", "requestKey": "payment-one"}, "p", "2027-01-12")
	if err != nil {
		t.Fatal(err)
	}
	if finance.InstallmentRemaining(d.Debts[0], d.Debts[0].Installments[0], d.Payments) != 0 {
		t.Fatal("paid installment remains")
	}
	now := time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC)
	got := mcpFinanceOutputAt(d, "list_upcoming_payments", now)
	encoded, err := json.Marshal(got)
	if err != nil || !strings.Contains(string(encoded), `"amount":1600`) || strings.Contains(string(encoded), `"date":"2027-01-10"`) || strings.Contains(string(encoded), `"kind":"recurring_estimate"`) {
		t.Fatal(string(encoded), err)
	}
	if finance.InstallmentRemaining(d.Debts[0], d.Debts[0].Installments[1], d.Payments) != 1600 {
		t.Fatal("last payment not exact")
	}
	bad := d.Debts[0]
	bad.Installments = append([]finance.Installment(nil), bad.Installments...)
	bad.Installments[1].Principal = 1
	if finance.ValidateInstallmentTerms(bad) == nil {
		t.Fatal("invalid principal accepted")
	}
}
func TestTwoInstallmentsInMonth(t *testing.T) {
	d := finance.Debt{ID: "same", Original: 3000, Balance: 1500, CreatedAt: "2026-10-03", Installments: []finance.Installment{{Date: "2027-11-03", Principal: 1500, Interest: 100}, {Date: "2027-11-27", Principal: 1500, Interest: 50}}}
	if err := finance.ValidateInstallmentTerms(d); err != nil {
		t.Fatal(err)
	}
	paid := []finance.Payment{{DebtID: "same", Period: "2027-11", Principal: 1500, Interest: 100}}
	if finance.InstallmentRemaining(d, d.Installments[0], paid) != 0 || finance.InstallmentRemaining(d, d.Installments[1], paid) != 1550 {
		t.Fatal("double allocation")
	}
	d.Installments[1].Date = d.Installments[0].Date
	if finance.ValidateInstallmentTerms(d) == nil {
		t.Fatal("duplicate date accepted")
	}
}

func TestFixedPlanLastMonthAndPartialPayments(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"requestKey": "plan-001", "name": "Shinhan", "kind": "bank", "amount": 3e6, "minimum": 2e6, "fixedPayment": 2e6, "lastPayment": 1.5e6, "remainingPayments": 2.0, "includedFees": 0.0, "repaymentType": "installment", "dueDay": 31.0, "date": "2026-10-10"}
	if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2027-01-31"); err != nil {
		t.Fatal(err)
	}
	if d.Debts[0].FixedPlan.FirstDueDate != "2027-01-31" {
		t.Fatal(d.Debts[0])
	}
	for _, p := range []struct {
		period              string
		principal, interest float64
	}{{"2027-01", 1.8e6, 2e5}, {"2027-02", 4e5, 1e5}} {
		_, err := applyMCPWrite(&d, "record_debt_payment", map[string]any{"debtId": "loan", "principal": p.principal, "interest": p.interest, "fee": 0.0, "period": p.period, "requestKey": "pay-" + p.period}, p.period, "2027-02-20")
		if err != nil {
			t.Fatal(err)
		}
	}
	feb := time.Date(2027, 2, 20, 0, 0, 0, 0, time.UTC)
	for _, calendar := range []bool{true, false} {
		rows := paymentSchedule(d, feb, calendar)
		if len(rows) != 1 || rows[0].Date != "2027-02-28" || rows[0].Amount != 1e6 {
			t.Fatal(rows)
		}
	}
	if rows := paymentSchedule(d, feb.AddDate(0, 1, 0), true); len(rows) != 0 {
		t.Fatal(rows)
	}
	if got := monthlyReply(d, feb.AddDate(0, 1, 0), nil); !strings.Contains(got, "800.000 ₫ tiền gốc") || !strings.Contains(got, "lịch trả mới") {
		t.Fatal(got)
	}
	if got := mcpFinanceOutputAt(d, "get_financial_summary", feb).(map[string]any)["monthlyDebtMinimum"]; got != 1.5e6 {
		t.Fatal(got)
	}
	d.Debts[0].FixedPlan = nil
	d.Debts[0].Balance = 4e5
	d.Payments = []finance.Payment{{DebtID: "loan", Principal: 6e5, Date: "2027-02-10"}}
	rows := paymentSchedule(d, feb, true)
	if len(rows) != 1 || rows[0].Amount != 4e5 {
		t.Fatal(rows)
	}
}

func TestRateRequest(t *testing.T) {
	for _, q := range []string{"Lãi suất Shinhan là bao nhiêu?", "Lãi suất năm của khoản vay Shinhan bao nhiêu?", "Shinhan lãi mấy phần trăm một năm?", "Khoản Shinhan lãi suất là bao nhiêu %/năm?"} {
		if name := rateRequest(normalizedQuestion(q), nil); name != "shinhan" {
			t.Fatal(q, name)
		}
	}
	turns := []aiMessage{{"user", "Vay Shinhan"}, {"assistant", "Đã ghi sổ · Shinhan\nDư gốc: 50.000.000 ₫\nLãi suất 18%/năm"}, {"user", ""}}
	book := finance.Empty()
	book.Debts = []finance.Debt{{Name: "Shinhan", Balance: 50e6, APR: 12.5}}
	for _, q := range []string{"Còn khoản này bao nhiêu % một năm?", "Lãi suất là bao nhiêu?", "Lãi suất khoản đó là bao nhiêu?", "Mấy %/năm?"} {
		name := rateRequest(normalizedQuestion(q), turns)
		if got := interestReply(book, name, true); got != "Shinhan · Lãi suất: 12,5%/năm" {
			t.Fatal(q, got)
		}
	}
	for _, q := range []string{"Lãi suất Shinhan là 18%/năm", "Còn bao nhiêu tiền lãi?", "Lãi suất bao nhiêu mỗi tháng?", "Tôi trả 2 triệu"} {
		if name := rateRequest(normalizedQuestion(q), turns); name != "" {
			t.Fatal(q, name)
		}
	}
	turns[1].Content = "Đã ghi chi 60.000 ₫"
	if name := rateRequest("mấy %/năm", turns); name != "" {
		t.Fatal(name)
	}
}

func TestInterestFollowUp(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "a", Name: "Shinhan", Original: 50e6, Balance: 50e6, Minimum: 500000, RepaymentType: "interest_only"}}
	turns := []aiMessage{{"user", "Lãi suất Shinhan bao nhiêu?"}, {"assistant", "Shinhan · Lãi suất: 18%/năm"}, {"user", ""}}
	for _, q := range []string{"Còn bao nhiêu tiền lãi?", "Khoản này đã trả bao nhiêu lãi?", "Tiền lãi còn lại là bao nhiêu?", "Khoản vay đó còn phải trả lãi bao nhiêu?"} {
		m := interestQuestion.FindStringSubmatch(normalizedQuestion(q))
		if m == nil || debtReference(m[1], turns) != "Shinhan" {
			t.Fatal(q, m)
		}
	}
	reply := interestReply(d, "Shinhan", false)
	for _, part := range []string{"500.000 ₫/tháng", "12,00%/năm", "mấy tháng"} {
		if !strings.Contains(reply, part) {
			t.Fatal(reply)
		}
	}
	turns[1].Content = reply
	if name := rateRequest(normalizedQuestion("Hiện thêm % lãi /năm chứ"), turns); name != "Shinhan" {
		t.Fatal(name)
	}
	turns[1].Content = "Đã ghi chi 50.000 ₫"
	if debtReference("", turns) != "" || debtReference("vietcombank", turns) != "vietcombank" {
		t.Fatal("wrong context")
	}
}

func TestExpiredPlanConversation(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "old", Name: "Shinhan", CreatedAt: "2020-01-01", DueDay: 25, Original: 2e6, Balance: 2e6, Minimum: 2.1e6, FixedPlan: fixedPlan(2e6, 2.1e6, 1, 2.1e6, 0)}}
	now := time.Date(2020, 2, 1, 0, 0, 0, 0, spendZone)
	d.CashPlans = []finance.CashPlan{{Status: "planned", Direction: "out", DueDate: "2020-02-11", Amount: 5e5}}
	prompt := monthlyReply(d, now, nil)
	if !strings.HasSuffix(prompt, reconcilePrompt) || !strings.Contains(prompt, "500.000 ₫") {
		t.Fatal(prompt)
	}
	for answer, want := range map[string]string{"đã trả hết": "phí tất toán", "có lịch mới": "ngày kỳ đầu"} {
		got := reconcileReply(d, now, prompt, answer)
		if !strings.Contains(got, want) || !strings.Contains(got, "Shinhan") || strings.Contains(got, "2.000.000") {
			t.Fatal(got)
		}
	}
	if got := interestReply(d, "shinhan", false); !strings.HasSuffix(got, reconcilePrompt) || strings.Contains(got, "Tổng còn phải trả") {
		t.Fatal(got)
	}
	out, err := readMCPRecords(d, "list_financial_records", map[string]any{"kind": "debt"})
	body := agentRecords(out, map[string]string{})
	if err != nil || !strings.Contains(body, `"requiresReconciliation":true`) || strings.Contains(body, "plannedTotalRemaining") {
		t.Fatal(body, err)
	}
	d.Debts[0].Balance = 1e6
	if got := reconcileReply(d, now, prompt, "đã trả hết"); !strings.Contains(got, "thay đổi") {
		t.Fatal(got)
	}
}

func TestDebtProgress(t *testing.T) {
	book := finance.Empty()
	d := finance.Debt{ID: "loan", Name: "Shinhan", Original: 50e6, Balance: 48.6e6, Minimum: 2e6, FixedPlan: fixedPlan(50e6, 2e6, 30, 2e6, 300000)}
	book.Debts = []finance.Debt{d}
	book.Payments = []finance.Payment{{DebtID: "another", Interest: 1e6}, {DebtID: "loan", Interest: 590000, Fee: 10000, Principal: 1.4e6}}
	match := interestQuestion.FindStringSubmatch("khoản vay shinhan còn bao nhiêu tiền lãi")
	if match == nil {
		t.Fatal("missing interest intent")
	}
	reply := interestReply(book, match[1], false)
	for _, part := range []string{"9.110.000 ₫", "290.000 ₫", "58.000.000 ₫", "590.000 ₫", "%/năm"} {
		if !strings.Contains(reply, part) {
			t.Fatal(reply)
		}
	}
	read := func() map[string]any {
		out, err := readMCPRecords(book, "list_financial_records", map[string]any{"kind": "debt"})
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Records []map[string]any }
		if err := json.Unmarshal([]byte(agentRecords(out, map[string]string{})), &result); err != nil || len(result.Records) != 1 {
			t.Fatal(err, result)
		}
		return result.Records[0]
	}
	r := read()
	if r["plannedInterestRemaining"] != 9110000.0 || r["plannedFeesRemaining"] != 290000.0 || r["plannedTotalRemaining"] != 58e6 || r["interestPaid"] != 590000.0 || r["feesPaid"] != 10000.0 || r["annualRateLabel"] == nil {
		t.Fatal(r)
	}
	rate := interestQuestion.FindStringSubmatch("shinhan lãi suất bao nhiêu%/năm")
	if rate == nil || rate[2] != "lãi suất" {
		t.Fatal(rate)
	}
	got := interestReply(book, rate[1], true)
	if !strings.HasPrefix(got, "Shinhan · "+debtRate(d)) || !strings.Contains(got, "9.110.000 ₫") {
		t.Fatal(got)
	}
	book.Debts[0].APR = 12.5
	note := planRateNote(book.Debts[0])
	if note == "" || read()["planRateNote"] != note {
		t.Fatal(note)
	}
	turns := []aiMessage{{"user", "Trả Shinhan 2 triệu"}, {"assistant", "Đã ghi trả Shinhan · 2026-12-15\nGốc 1.400.000 ₫ · Lãi 590.000 ₫ · Phí 10.000 ₫\nDư gốc còn 48.600.000 ₫"}, {"user", "Mấy %/năm?"}}
	got = interestReply(book, rateRequest("mấy %/năm", turns), true)
	for _, part := range []string{"12,5%/năm", note, "9.110.000 ₫", "58.000.000 ₫"} {
		if !strings.Contains(got, part) {
			t.Fatal(got)
		}
	}
	book.Debts[0].APR = d.FixedPlan.EstimatedAnnualRate
	if read()["planRateNote"] != nil {
		t.Fatal("matching rates")
	}
	book.Payments[1].Fee = 400000
	if read()["plannedTotalRemaining"] != nil || !strings.Contains(interestReply(book, "shinhan", true), "đối chiếu") || !strings.Contains(interestReply(book, "shinhan", false), "đối chiếu") {
		t.Fatal("extra fees")
	}
	book.Debts = append(book.Debts, d)
	if !strings.Contains(interestReply(book, "shinhan", false), "cùng tên") {
		t.Fatal("ambiguous")
	}
}

func TestSameNameInterestAndPayment(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "first", Name: "Shinhan", Kind: "bank", Original: 10e6, Balance: 10e6, APR: 21, DueDay: 15, CreatedAt: "2025-01-14"},
		{ID: "second", Name: "SHINHAN", Kind: "bank", Original: 20e6, Balance: 20e6, APR: 12.5, DueDay: 20, CreatedAt: "2025-02-10"},
	}
	choices := interestReply(d, "shinhan", true)
	for _, part := range []string{"14/01/2025", "10.000.000 ₫", "21%/năm", "10/02/2025", "20.000.000 ₫", "12,5%/năm"} {
		if !strings.Contains(choices, part) {
			t.Fatal(choices)
		}
	}
	turns := []aiMessage{{"assistant", choices}, {"user", "Khoản 2"}}
	if got := interestReply(d, "shinhan", true, turns...); got != "SHINHAN · Lãi suất: 12,5%/năm" {
		t.Fatal(got)
	}
	if selectedDebt(d.Debts, turns, payDebt) != nil {
		t.Fatal("read choice used to pay")
	}
	rev := int64(1)
	call := aiCall{Name: "record_debt_payment", revision: &rev, Arguments: `{"debtId":"first","totalPaid":2000000,"interest":300000,"fee":0}`}
	r, err := (&server{}).runAITool(nil, session{}, d, turns, nil, call, nil, "")
	if err != nil || r.Action != nil || !strings.Contains(r.Message, "Bạn đã trả khoản nào?") {
		t.Fatal(err, r)
	}
	turns[0].Content = r.Message
	if v := selectedDebt(d.Debts, turns, payDebt); v == nil || v.ID != "second" {
		t.Fatal(v)
	}
	d.Debts[0], d.Debts[1] = d.Debts[1], d.Debts[0]
	if selectedDebt(d.Debts, turns, payDebt) != nil {
		t.Fatal("stale selection")
	}
}

func TestContractRateChoice(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "first", Name: "Shinhan", Kind: "bank", Original: 10e6, Balance: 10e6, APR: 21, DueDay: 15, CreatedAt: "2025-01-14"},
		{ID: "second", Name: "Shinhan", Kind: "bank", Original: 50e6, Balance: 48.6e6, APR: 12.5, DueDay: 20, CreatedAt: "2025-02-10"},
	}
	seen := map[string]string{}
	d.Payments = []finance.Payment{{ID: "paid", DebtID: "second", Date: "2025-03-20", Principal: 1.4e6, Interest: 550000, Fee: 50000}}
	request := "Lãi suất khoản Shinhan theo hợp đồng là 11,25%/năm"
	match := contractRate.FindStringSubmatch(normalizedQuestion(request))
	if match == nil || match[1] != "shinhan" {
		t.Fatal(match)
	}
	choices := contractProposal(d, match, nil, seen)
	if choices.call != nil || !strings.Contains(choices.Message, changeRate) {
		t.Fatal(choices)
	}
	turns := []aiMessage{{"user", request}, {"assistant", choices.Message}, {"user", "0"}}
	if selectedDebt(d.Debts, turns, changeRate) != nil || selectedDebt(d.Debts, turns, payDebt) != nil {
		t.Fatal("invalid selection")
	}
	turns = append(turns, aiMessage{"assistant", choices.Message}, aiMessage{"user", "khoản 2"})
	original, selection := debtRequest(turns)
	if original != request || selectedDebt(d.Debts, selection, viewDebt) != nil || selectedDebt(d.Debts, selection, payDebt) != nil {
		t.Fatal(original, selection)
	}
	p := contractProposal(d, match, selection, seen)
	if p.call == nil || seen["second"] == "" || seen["first"] != "" {
		t.Fatal(p, seen)
	}
	rev := int64(2)
	p.call.revision = &rev
	a := server{aiKey: "test"}
	reply, err := a.runAITool(nil, session{}, d, turns, nil, *p.call, nil, "")
	if err != nil || reply.Action == nil || reply.Action.Args["debtId"] != "second" || reply.Action.Args["apr"] != 11.25 || d.Debts[1].APR != 12.5 {
		t.Fatal(err, reply, d.Debts)
	}
	preview := strings.Join(reply.Action.Preview, " ")
	if !strings.Contains(preview, "12,5%/năm") || !strings.Contains(preview, "11,25%/năm") {
		t.Fatal(preview)
	}
	p.call.selectedRateID = ""
	if reply, err = a.runAITool(nil, session{}, d, turns, nil, *p.call, nil, ""); err != nil || reply.Action != nil || !strings.Contains(reply.Message, "nhiều khoản") {
		t.Fatal(err, reply)
	}
	d.Debts = d.Debts[1:]
	d.Debts[0].FixedPlan = fixedPlan(50e6, 2e6, 30, 2e6, 0)
	d.Debts[0].Minimum = 2e6
	args := map[string]any{"requestKey": "rate-change", "debtId": "second", "interestExpected": float64(0), "confirmed": true, "reason": "Không lãi"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-19"); err == nil || !strings.Contains(missingQuestion("update_debt", args, err), "0%/năm") || d.Debts[0].FixedPlan == nil {
		t.Fatal(err, d.Debts)
	}
}

func TestDebtCutoffAcrossChatMCPAndPayoff(t *testing.T) {
	now := time.Now().In(spendZone)
	today, later := now.Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)
	d := finance.Empty()
	d.Debts = []finance.Debt{
		{ID: "visa", Name: "Visa", Kind: "card", Balance: 140000},
		{ID: "loan", Name: "Vay", Kind: "bank", Balance: 800000, PayoffTerms: &finance.PayoffTerms{Percent: 2}},
		{ID: "future", CreatedAt: later, Balance: 500000},
	}
	d.Transactions = []finance.Transaction{
		{CardID: "visa", Date: later, Type: "expense", Amount: 40000},
		{CardID: "visa", Date: later, RefundOf: "t", Type: "income", Amount: 10000},
	}
	d.Receivables = []finance.Receivable{{CardID: "visa", Date: later, Amount: 10000}}
	if got := currentDebts(d, today).Debts[0].Balance; got != 100000 {
		t.Fatal("card-only adjustment", got)
	}
	d.Payments = []finance.Payment{
		{DebtID: "loan", Date: today, Period: now.AddDate(0, 0, 35).Format("2006-01"), Principal: 100000},
		{DebtID: "loan", Date: later, Principal: 200000, Interest: 12000},
	}
	view := currentDebts(currentDebts(d, today), today)
	if len(view.Debts) != 2 || view.Debts[0].Balance != 100000 || view.Debts[1].Balance != 1000000 || len(view.Payments) != 1 {
		t.Fatal(view)
	}
	result, err := readMCPRecords(d, "estimate_debt_payoff", map[string]any{"debtId": "loan", "accruedInterest": float64(3000), "otherFees": float64(0)})
	if err != nil || result.(map[string]any)["estimatedTotal"] != float64(1023000) {
		t.Fatal(result, err)
	}
	if _, err := readMCPRecords(d, "estimate_debt_payoff", map[string]any{"debtId": "future"}); err == nil {
		t.Fatal("unopened loan")
	}
	if got := interestReply(d, "Vay", false); !strings.Contains(got, "1.000.000") || strings.Contains(got, "12.000") {
		t.Fatal(got)
	}
	if got := currentDebts(d, later); len(got.Debts) != 3 || got.Debts[0].Balance != 140000 || got.Debts[1].Balance != 800000 || len(got.Payments) != 2 {
		t.Fatal(got)
	}
}

func TestScheduleAnnualRate(t *testing.T) {
	d := finance.Debt{ID: "test", Kind: "bank", Original: 3000000, Balance: 1500000, DueDay: 31, CreatedAt: "2028-01-31", Installments: []finance.Installment{
		{Date: "2028-02-29", Principal: 1500000, Interest: 30000, Fee: 80000},
		{Date: "2028-03-31", Principal: 1500000, Interest: 15000, Fee: 20000},
	}}
	if got := scheduleTerms(d); !strings.Contains(got, "12,00%/năm") || !strings.Contains(got, "45.000 ₫") {
		t.Fatal(got)
	}
	if left := remainingPlan(d, paymentTotals{Interest: 30000, Fees: 80000}); left == nil || left.Interest != 15000 || left.Fees != 20000 || left.Total != 1535000 {
		t.Fatal(left)
	}
	book := finance.Empty()
	book.Debts = []finance.Debt{d}
	book.Payments = []finance.Payment{{DebtID: "test", Date: "2028-02-29", Principal: 1500000, Interest: 110000}}
	for _, calendar := range []bool{true, false} {
		before := paymentSchedule(book, time.Date(2028, 2, 10, 0, 0, 0, 0, time.UTC), calendar)
		if len(before) == 0 || before[0].Amount != 1610000 {
			t.Fatal("future payment reduced installment", before)
		}
		rows := paymentSchedule(book, time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC), calendar)
		if len(rows) == 0 || rows[0].Amount != 80000 {
			t.Fatal("excess interest cannot pay fee", rows)
		}
	}
	d.APR = 18
	if !strings.Contains(scheduleTerms(d), "18%/năm") {
		t.Fatal(scheduleTerms(d))
	}
	d.APR = 0
	d.Installments[1].Date = "2028-04-30"
	if debtRate(d) != "" {
		t.Fatal("assumed monthly schedule")
	}
}

func TestQuoteCorrection(t *testing.T) {
	turns := []aiMessage{{"user", "Vay 50tr 20 tháng mỗi tháng 2tr không phí lãi bao nhiêu?"}}
	ask := func(answer string) string {
		return fullTermAnswer(append(turns, aiMessage{"assistant", fullTermAnswer(turns)}, aiMessage{"user", answer}))
	}
	if got := ask("30 kỳ"); !strings.Contains(got, "14,63%/năm") {
		t.Fatal(got)
	}
	turns = append(turns, aiMessage{"assistant", fullTermAnswer(turns)}, aiMessage{"user", "nhầm, 30 kỳ"})
	if got := ask("Sửa lại mỗi tháng 2,5tr"); !strings.Contains(got, "Lãi còn lại: 25.000.000 ₫") {
		t.Fatal(got)
	}
	for _, text := range []string{"2tr", "nhầm 30 kỳ, 31 kỳ", "đã trả 2tr", "ghi chi 50k", "nhầm 35 kỳ?"} {
		if got := ask(text); got != "" {
			t.Fatal(text, got)
		}
	}
	if got := ask("nhầm 2,5tr"); got != correctionPrompt {
		t.Fatal(got)
	}
	turns = append(turns, aiMessage{"assistant", fullTermAnswer(turns)}, aiMessage{"user", "nhầm 2,5tr"})
	if got := ask("mỗi tháng 2,5tr"); !strings.Contains(got, "Tổng trả 75.000.000 ₫") {
		t.Fatal(got)
	}
	turns[0].Content = "Vay 50tr 30 tháng mỗi tháng 2tr lãi bao nhiêu?"
	turns = turns[:1]
	if got := ask("nhầm, mỗi tháng 2,5tr"); !strings.Contains(got, "Tổng trả 75.000.000 ₫") || !strings.HasSuffix(got, feePrompt) {
		t.Fatal(got)
	}
}

func TestStandaloneQuoteFees(t *testing.T) {
	turns := []aiMessage{{"user", "Vay 50tr 30 tháng mỗi tháng 2tr lãi bao nhiêu?"}}
	ask := func(answer string) string {
		return fullTermAnswer(append(turns, aiMessage{"assistant", fullTermAnswer(turns)}, aiMessage{"user", answer}))
	}
	if !strings.Contains(ask("khong phi"), "14,63%/năm") || ask("ghi chi 50k") != "" {
		t.Fatal("unexpected response to fee question")
	}
	for _, answer := range []string{"kỳ cuối trả 1 triệu", "phí 50k/tháng"} {
		turns = append(turns, aiMessage{"assistant", fullTermAnswer(turns)}, aiMessage{"user", answer})
	}
	if !strings.Contains(ask("đã gồm"), "11,30%/năm") || !strings.Contains(ask("tra them"), "13,45%/năm") {
		t.Fatal(fullTermAnswer(turns), ask("đã gồm"), ask("tra them"))
	}
	turns[0].Content = "Vay 48tr 30 tháng mỗi tháng 2tr lãi bao nhiêu?"
	if ask("đã gồm") != "" {
		t.Fatal("replayed fees against another principal")
	}
}

func TestDebtCardRate(t *testing.T) {
	d := finance.Empty()
	debt := finance.Debt{ID: "a", Name: "Shinhan", Kind: "bank", RepaymentType: "installment", Original: 70e6, Balance: 50e6, CreatedAt: "2026-01-01"}
	d.Debts = []finance.Debt{debt}
	const start = "Tính lãi và %/năm cho khoản Shinhan đã lưu. Còn "
	ask := func(text string) string { return quoteFollowUp(d, []aiMessage{{"user", start + text}}) }
	if got := ask("30 tháng mỗi tháng 2 triệu không phí"); !strings.Contains(got, "14,63%/năm") || !strings.Contains(got, "10.000.000") {
		t.Fatal(got)
	}
	if got := ask("30 kỳ, tối thiểu 2 triệu"); !strings.HasSuffix(got, quotePrompt) {
		t.Fatal(got)
	}
	const terms = "30 kỳ, 2tr/tháng"
	turns := []aiMessage{{"user", start + terms}, {"assistant", ask(terms)}, {"user", "không phí"}}
	if got := quoteFollowUp(d, turns); !strings.Contains(got, "14,63%/năm") {
		t.Fatal(got)
	}
	corrected := append(turns, aiMessage{"assistant", quoteFollowUp(d, turns)}, aiMessage{"user", "nhầm, phí 50k/tháng"})
	question := quoteFollowUp(d, corrected)
	if !strings.HasSuffix(question, feeInclusionPrompt) {
		t.Fatal(question)
	}
	corrected = append(corrected, aiMessage{"assistant", question}, aiMessage{"user", "đã gồm"})
	if got := quoteFollowUp(d, corrected); !strings.Contains(got, "Lãi còn lại: 8.500.000 ₫") {
		t.Fatal(got)
	}
	d.Debts[0].Balance = 48e6
	if got := quoteFollowUp(d, corrected); got != "" {
		t.Fatal(got)
	}
	if got := quoteFollowUp(d, turns); got != "" {
		t.Fatal(got)
	}
	debt.ID = "b"
	d.Debts = append(d.Debts, debt)
	list := ask(terms + ", không phí")
	if !strings.HasPrefix(list, debtChoiceIntro) {
		t.Fatal(list)
	}
	if got := quoteFollowUp(d, []aiMessage{{"user", start + terms + ", không phí"}, {"assistant", list}, {"user", "khoản 2"}}); !strings.Contains(got, "14,63%/năm") {
		t.Fatal(got)
	}
	d.Debts[1].InterestFree = true
	d.Debts = d.Debts[1:]
	if got := ask(terms); !strings.Contains(got, "0%/năm") {
		t.Fatal(got)
	}
}
