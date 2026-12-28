package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestUpdateDebtMetadata(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "legacy", Name: "Historical debt", Kind: "personal", Original: 50000000, Balance: 50000000, APR: 36, Minimum: 1500000, DueDay: 10, CreatedAt: "2026-12-12", Note: "Original note"}}
	args := map[string]any{"debtId": "legacy", "origin": "opening_spent", "repaymentType": "interest_only", "reason": "confirmed old debt", "confirmed": true, "requestKey": "update-key-1"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	got := d.Debts[0]
	if len(d.Debts) != 1 || got.ID != "legacy" || got.Origin != "opening_spent" || got.RepaymentType != "interest_only" || got.Original != 50000000 || got.Balance != 50000000 || got.Minimum != 1500000 || got.Note != "Original note" || got.CashReceived != 0 || len(d.Transactions) != 0 || len(d.Payments) != 0 {
		t.Fatalf("unexpected update: %+v", got)
	}
	args["confirmed"] = false
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted unconfirmed update")
	}
	args["confirmed"] = true
	args["debtId"] = "missing"
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted missing debt")
	}
	args["debtId"] = "legacy"
	d.Debts[0].Origin = "new_cash"
	d.Debts[0].CashReceived = 50000000
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted reclassifying cash disbursement")
	}
	if d.Debts[0].Origin != "new_cash" {
		t.Fatal("rejected update mutated debt")
	}
}
func TestRenameDebtPreservesFinancialData(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "existing", Name: "Old label", Lender: "Old lender", Kind: "personal", Original: 50000000, Balance: 50000000, APR: 36, Minimum: 1500000, DueDay: 10, CreatedAt: "2026-12-12", RepaymentType: "interest_only"}}
	before := d.Debts[0]
	args := map[string]any{"debtId": "existing", "name": "New label", "lender": "New lender", "confirmed": true, "reason": "confirmed correction", "requestKey": "rename-existing"}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err != nil {
		t.Fatal(err)
	}
	got := d.Debts[0]
	if len(d.Debts) != 1 || got.Name != "New label" || got.Lender != "New lender" || got.ID != before.ID || got.Original != before.Original || got.Balance != before.Balance || got.APR != before.APR || got.Minimum != before.Minimum || got.DueDay != before.DueDay || got.CreatedAt != before.CreatedAt || len(d.Payments) != 0 || len(d.Transactions) != 0 {
		t.Fatal("rename changed financial data")
	}
	args["name"] = " "
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2026-12-12"); err == nil {
		t.Fatal("accepted blank name")
	}
}

func TestFixedInterestSchedule(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"name": "Ích Z", "amount": 1e9, "kind": "personal", "dueDay": 15.0, "interestExpected": 5e6, "requestKey": "fixed-test-1"}
	if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2026-12-18"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if len(paymentSchedule(d, now, true)) != 0 || !strings.Contains(debtReceiptTerms(d.Debts[0], ""), "5.000.000 ₫/tháng · ngày 15") {
		t.Fatal(d.Debts)
	}
	d.Payments = []finance.Payment{{ID: "p", DebtID: "loan", Date: "2027-01-02", Principal: 2e6, Interest: 1e6, Fee: 50000}}
	rows := paymentSchedule(d, now.AddDate(0, 1, -15), true)
	if len(rows) != 1 || rows[0].Date != "2027-01-15" || rows[0].Amount != 4e6 {
		t.Fatal(rows)
	}
	change := map[string]any{"debtId": "loan", "confirmed": true, "reason": "correction", "interestExpected": 4e6, "dueDay": 16.0, "requestKey": "fixed-test-2"}
	d.Payments = nil
	if _, err := applyMCPWrite(&d, "update_debt", change, "unused", "2026-12-18"); err != nil || len(d.Debts) != 1 || d.Debts[0].InterestExpected != 4e6 || d.Debts[0].DueDay != 16 {
		t.Fatal(err, d.Debts)
	}
}

func TestAskOnlyMissingDetails(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{Name: "Ích Z", Balance: 1e9, DueDay: 15}}
	cash := 2e6
	answer := monthlyReply(d, time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC), &cash)
	if !strings.Contains(answer, "Ích Z") || !strings.Contains(answer, "bao nhiêu?") || strings.Contains(answer, "dư khoảng") {
		t.Fatal(answer)
	}
	a := server{}
	reply, err := a.runAITool(nil, session{}, d, nil, nil, aiCall{Name: "record_transaction", Arguments: `{"type":"expense","amount":85000}`}, nil, "")
	if err != nil || reply.Action != nil || !strings.Contains(reply.Message, "85.000 ₫") || !strings.Contains(reply.Message, "việc gì?") {
		t.Fatal(err, reply)
	}
}

func TestShinhanDebtClarification(t *testing.T) {
	a := server{aiKey: "test"}
	for _, tc := range []struct{ fields, want string }{
		{"", "trả góp cả gốc và lãi"},
		{`,"repaymentType":"installment"`, "tổng cộng bao nhiêu"},
		{`,"repaymentType":"interest_only"`, "bao nhiêu tiền lãi"},
		{`,"repaymentType":"installment","minimum":3000000`, "còn mấy kỳ"},
		{`,"repaymentType":"installment","minimum":3000000,"skipEstimate":true`, "còn mấy kỳ"},
		{`,"repaymentType":"installment","fixedPayment":3000000,"skipEstimate":true`, "còn bao nhiêu kỳ"},
		{`,"repaymentType":"installment","minimum":3000000,"interestExpected":0`, ""},
		{`,"repaymentType":"installment","minimum":3000000,"apr":13`, ""},
		{`,"repaymentType":"interest_only","interestExpected":500000`, ""},
		{`,"repaymentType":"flexible"`, "tính lãi"},
		{`,"repaymentType":"flexible","apr":12`, ""},
	} {
		call := aiCall{Name: "record_debt", Arguments: `{"name":"Shinhan","kind":"bank","amount":55000000,"dueDay":15` + tc.fields + "}"}
		reply, err := a.runAITool(nil, session{}, finance.Empty(), nil, nil, call, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" {
			if reply.Action == nil || reply.Action.Args["amount"] != 55e6 || reply.Action.Args["dueDay"] != 15.0 {
				t.Fatal(reply)
			}
			continue
		}
		if reply.Action != nil || !strings.Contains(reply.Message, tc.want) || !strings.Contains(reply.Message, "Shinhan 55.000.000 ₫, hạn ngày 15") {
			t.Fatal(reply)
		}
	}
}

func TestFinanceFollowUps(t *testing.T) {
	messages := []aiMessage{{"user", "Nợ Shinhan"}, {"assistant", "Bạn còn nợ bao nhiêu?"}, {"user", "Tôi còn 55 triệu"}}
	if amount, save, ask := contextualCash(messages); amount != 55e6 || save || !ask {
		t.Fatal(amount, save, ask)
	}
	messages = append(messages, aiMessage{"assistant", vnd(55e6) + askDebtOrCash}, aiMessage{"user", "Số dư hiện tại"})
	if amount, save, _ := contextualCash(messages); amount != 55e6 || !save {
		t.Fatal(amount, save)
	}
	d := finance.Empty()
	d.Receivables = []finance.Receivable{{ID: "loan", Borrower: "An", Amount: 5e6, Date: "2026-12-02", Receipts: []finance.LoanReceipt{{ID: "p", Amount: 2e6, Date: "2026-12-03"}}}}
	d.Debts = []finance.Debt{{ID: "d", Name: "Bank", Balance: 3e6, CreatedAt: "2026-12-01"}}
	d.CashPlans = []finance.CashPlan{{ID: "p", Title: "Học phí", Status: "completed"}}
	for _, tc := range []struct{ tool, raw, want string }{
		{"record_debt", `{"name":"Bank","kind":"bank","origin":"new_cash","date":"2026-12-01","amount":100000000,"dueDay":15,"repaymentType":"installment","minimum":5000000}`, "thực nhận"},
		{"record_debt", `{"name":"Bank","kind":"bank","origin":"new_cash","amount":100000000,"cashReceived":99000000}`, "ngày nào"},
		{"record_transactions", `{"items":[{"type":"expense","amount":50000,"category":"Lunch"},{"type":"expense","amount":90000,"category":"Dinner","date":"2099-01-01"}]}`, "chưa ghi khoản nào"},
		{"record_loan_repayment", `{"loanId":"loan","amount":3200000}`, "200.000 ₫"},
		{"record_debt_payment", `{"debtId":"d","principal":5000000,"interest":0,"fee":0}`, "3.000.000 ₫"},
		{"settle_cash_plan", `{"planId":"p","amount":200000,"category":"Học phí"}`, "đã đóng"},
		{"record_transaction", `{"date":"2099-01-01","type":"expense","category":"Ăn","amount":50000}`, "lập kế hoạch"},
	} {
		revision := int64(1)
		reply, err := (&server{}).runAITool(nil, session{}, d, nil, nil, aiCall{Name: tc.tool, Arguments: tc.raw, revision: &revision}, nil, "")
		if err != nil || reply.Action != nil || !strings.Contains(reply.Message, tc.want) {
			t.Fatal(tc.tool, err, reply)
		}
	}
}

func TestInterestFreeCorrection(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "brother", Name: "Anh trai", Kind: "personal", Original: 100e6, Balance: 100e6, Minimum: 3e6, InterestExpected: 3e6, APR: 36, DueDay: 5, InterestDueDay: 5, RepaymentType: "interest_only", CreatedAt: "2026-01-01"}}
	rev := int64(1)
	a := server{aiKey: "test"}
	call := aiCall{Name: "update_debt", revision: &rev, Arguments: `{"debtId":"brother","reason":"Không có lãi gì cả","interestExpected":0,"repaymentType":"flexible"}`}
	reply, err := a.runAITool(nil, session{}, d, nil, nil, call, nil, "")
	if err != nil || reply.Action == nil {
		t.Fatal(err, reply)
	}
	call.Arguments = `{"debtId":"brother","reason":"Trả linh hoạt","repaymentType":"flexible"}`
	reply, err = a.runAITool(nil, session{}, d, []aiMessage{{Role: "user", Content: "Không có lãi gì cả"}}, nil, call, nil, "")
	if err != nil || reply.Action == nil || reply.Action.Args["interestExpected"] != float64(0) {
		t.Fatal(err, reply)
	}
	if _, err = applyMCPWrite(&d, call.Name, reply.Action.Args, "unused", "2026-12-01"); err != nil {
		t.Fatal(err)
	}
	v := d.Debts[0]
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if !v.InterestFree || v.Balance != 100e6 || v.Minimum != 0 || v.DueDay != 0 || v.APR != 0 || v.InterestExpected != 0 || v.InterestDueDay != 0 || len(paymentSchedule(d, now, true)) != 0 || strings.Contains(monthlyReply(d, now, nil), "?") || !strings.Contains(debtReceiptTerms(v, ""), "Không tính lãi") {
		t.Fatal(v, monthlyReply(d, now, nil))
	}
	call.Arguments = `{"debtId":"brother","reason":"Có lãi","interestExpected":3000000}`
	reply, err = a.runAITool(nil, session{}, d, nil, nil, call, nil, "")
	if err != nil || !strings.Contains(reply.Message, "ngày nào") {
		t.Fatal(err, reply)
	}
}

func TestPayWhenAble(t *testing.T) {
	a := server{aiKey: "test"}
	for _, extra := range []string{"", `,"interestExpected":0`} {
		call := aiCall{Name: "record_debt", Arguments: `{"name":"Anh trai","kind":"personal","amount":100000000,"dueDay":5` + extra + "}"}
		d := finance.Empty()
		reply, err := a.runAITool(nil, session{}, d, []aiMessage{{Role: "user", Content: "Nào có thì trả"}}, nil, call, nil, "")
		if extra == "" {
			if err != nil || reply.Action != nil || !strings.Contains(reply.Message, "tính lãi") {
				t.Fatal(err, reply)
			}
			reply, err = a.runAITool(nil, session{}, d, []aiMessage{{Role: "user", Content: "Nào có thì trả, lưu trước"}}, nil, call, nil, "")
		}
		if err != nil || reply.Action == nil {
			t.Fatal(err, reply)
		}
		if _, err := applyMCPWrite(&d, call.Name, reply.Action.Args, "loan", "2026-12-01"); err != nil {
			t.Fatal(err)
		}
		v := d.Debts[0]
		if v.DueDay != 0 || v.RepaymentType != "flexible" || v.InterestFree != (extra != "") {
			t.Fatal(v)
		}
	}
}

func TestDebtShortReplies(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "d", Name: "Anh trai", Kind: "personal", Original: 100e6, Balance: 100e6, Minimum: 3e6, InterestExpected: 3e6, DueDay: 5, InterestDueDay: 5, RepaymentType: "interest_only", CreatedAt: "2026-01-01"}}
	for _, tc := range []struct {
		prev, user string
		free, flex bool
	}{
		{"Khoản này **không tính lãi**, đúng không?", "Đúng rồi", true, false},
		{"Trả ngày 5 đúng không?", "Đúng rồi", false, false},
		{"", "Không lãi, lúc nào có thì trả.", true, true},
		{"", "Trả linh hoạt; ko có lãi", true, true},
		{"", "Không lãi?", false, false},
		{"", "Không phải 3 triệu", false, false},
		{"", "Khoản khác không lãi, có tiền thì trả", false, false},
	} {
		args := map[string]any{"debtId": "d"}
		question := debtTerms(d, []aiMessage{{"assistant", tc.prev}, {"user", tc.user}}, args)
		if question != "" || (args["interestExpected"] == float64(0)) != tc.free || (args["repaymentType"] == "flexible") != tc.flex {
			t.Fatal(tc, args, question)
		}
	}
	for _, args := range []map[string]any{{"dueDay": 12.0}, {"interestExpected": 2e6}} {
		args["debtId"] = "d"
		debtTerms(d, nil, args)
		if !(args["dueDay"] == 12.0 && args["interestExpected"] == 3e6 || args["dueDay"] == 5.0 && args["interestExpected"] == 2e6) {
			t.Fatal(args)
		}
	}
}

func TestZeroInterestInstallment(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"requestKey": "installment-test", "name": "Máy tính", "amount": 12e6, "kind": "installment", "repaymentType": "installment", "interestExpected": 0.0, "minimum": 1e6, "dueDay": 15.0}
	if _, err := applyMCPWrite(&d, "record_debt", args, "laptop", "2026-01-01"); err != nil {
		t.Fatal(err)
	}
	rows := paymentSchedule(d, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), true)
	if len(rows) != 1 || rows[0].Amount != 1e6 || rows[0].Date != "2026-01-15" {
		t.Fatal(rows)
	}
	payment := map[string]any{"requestKey": "pay-laptop", "debtId": "laptop", "principal": 1e6, "interest": 10000.0, "fee": 0.0}
	if _, err := applyMCPWrite(&d, "record_debt_payment", payment, "payment", "2026-01-15"); err == nil || d.Debts[0].Balance != 12e6 || len(d.Payments) > 0 {
		t.Fatal("unexpected interest payment")
	}
}

func TestInstallmentQuote(t *testing.T) {
	a := server{aiKey: "test"}
	for _, tc := range []struct {
		extra, want string
		preview     bool
	}{
		{`"minimum":2000000`, "lãi suất (%/năm). Bạn còn mấy kỳ và phải trả cố định bao nhiêu", false},
		{`"minimum":2000000,"remainingPayments":30`, "cố định bao nhiêu", false},
		{`"fixedPayment":2000000,"remainingPayments":30`, "10.000.000 ₫ (lãi và phí)\nChi phí gồm lãi và phí ≈ 14,63%/năm", false},
		{`"fixedPayment":2000000,"remainingPayments":30,"includedFees":0`, "Lãi còn lại: 10.000.000 ₫", true},
		{`"fixedPayment":2000000,"remainingPayments":30,"lastPayment":1500000,"includedFees":500000`, "Lãi còn lại: 9.000.000 ₫", true},
		{`"fixedPayment":2000000,"remainingPayments":20,"includedFees":0`, "chưa khớp", false},
		{`"fixedPayment":2000000,"remainingPayments":30,"includedFees":0,"interestExpected":0`, "không lãi nhưng", false},
		{`"fixedPayment":2000000,"remainingPayments":30.5,"includedFees":0`, "bao nhiêu kỳ", false},
	} {
		call := aiCall{Name: "record_debt", Arguments: `{"name":"Shinhan","kind":"bank","amount":50000000,"repaymentType":"installment","dueDay":25,` + tc.extra + "}"}
		r, err := a.runAITool(nil, session{}, finance.Empty(), nil, nil, call, nil, "")
		if err != nil || (r.Action != nil) != tc.preview {
			t.Fatalf("%s: %v %+v", tc.extra, err, r)
		}
		text := r.Message
		if tc.preview {
			text = strings.Join(r.Action.Preview, " ")
			if r.Action.Args["minimum"] != 2e6 || r.Action.Args["interestExpected"] != nil {
				t.Fatal(r.Action)
			}
		}
		if !strings.Contains(text, tc.want) {
			t.Fatal(tc.extra, text)
		}
	}
}

func TestSkipInstallmentEstimateNeedsUserIntent(t *testing.T) {
	for _, tc := range []struct {
		reply string
		skip  bool
	}{
		{"Ghi khoản vay cũ này vào sổ.", false},
		{"Ờ đúng rồi 25 hàng tháng", false},
		{"Lưu trước được không?", false},
		{"Lưu trước nhé", true},
		{"Chưa rõ, bổ sung sau", true},
	} {
		args := map[string]any{"name": "Shinhan", "kind": "bank", "amount": 50e6, "minimum": 2e6, "repaymentType": "installment", "dueDay": 25.0, "skipEstimate": true}
		question := clarifyDebt(args, []aiMessage{{"assistant", "Bạn có muốn lưu trước?"}, {"user", tc.reply}})
		if (question == "") != tc.skip || args["skipEstimate"] != nil {
			t.Fatal(tc, question)
		}
	}
}

func TestAnnualRateAndRemainingInterest(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"requestKey": "loan-fixed", "name": "Shinhan", "kind": "bank", "amount": 50e6, "minimum": 2e6, "fixedPayment": 2e6, "remainingPayments": 30.0, "includedFees": 0.0, "repaymentType": "installment", "dueDay": 25.0}
	if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2026-01-01"); err != nil {
		t.Fatal(err)
	}
	if got := installmentAnswer(args); !strings.Contains(got, "14,63%/năm") {
		t.Fatal(got)
	}
	if d.Debts[0].APR != 0 {
		t.Fatal("estimate overwrote contract rate")
	}
	d.Debts[0].FixedPlan.EstimatedAnnualRate = 99
	raw, _ := json.Marshal(d)
	saved, err := finance.Decode(raw)
	if err != nil || saved.Debts[0].FixedPlan.EstimatedAnnualRate != 14.63 {
		t.Fatal(err, saved)
	}
	payment := map[string]any{"requestKey": "paid-fixed", "debtId": "loan", "principal": 1.4e6, "interest": 600000.0, "fee": 0.0}
	if _, err := applyMCPWrite(&saved, "record_debt_payment", payment, "pay", "2026-01-25"); err != nil {
		t.Fatal(err)
	}
	if left := remainingPlan(saved.Debts[0], paymentsByDebt(saved.Payments)["loan"]); left == nil || left.Interest != 9.4e6 || left.Total != 58e6 || saved.Debts[0].Balance != 48.6e6 {
		t.Fatal(left, saved)
	}
	update := map[string]any{"requestKey": "annual-rate", "debtId": "loan", "reason": "theo hợp đồng", "confirmed": true, "apr": 12.5}
	if _, err := applyMCPWrite(&saved, "update_debt", update, "unused", "2026-01-26"); err != nil {
		t.Fatal(err)
	}
	v := saved.Debts[0]
	if len(saved.Debts) != 1 || v.Balance != 48.6e6 || v.APR != 12.5 || v.FixedPlan == nil || !strings.Contains(debtReceiptTerms(v, ""), "12,5%/năm") {
		t.Fatal(v)
	}
	args["apr"] = 12.0
	if strings.Contains(installmentAnswer(args), "14,63%") {
		t.Fatal("must prefer contractual rate")
	}
	for _, tc := range []struct {
		months                             int
		fixed, last, principal, fees, want float64
	}{
		{1, 100, 102, 100, 0, 24},
		{2, 51, 51, 102, 0, 0},
		{2, 51, 51, 100, 2, 0},
		{2, 5100, 5050, 10000, 0, 12},
	} {
		p := finance.FixedPlan{Months: tc.months, LastPayment: tc.last, Fees: tc.fees}
		if got := p.AnnualRate(tc.principal, tc.fixed); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestPeriodicFeeSurvivesSave(t *testing.T) {
	for _, tc := range []struct{ payment, last, rate float64 }{{2e6, 1e6, 11.30}, {2050000, 1050000, 13.45}} {
		d := finance.Empty()
		args := map[string]any{"requestKey": "periodic-fee", "name": "Shinhan", "kind": "bank", "amount": 50e6, "minimum": tc.payment, "fixedPayment": tc.payment, "lastPayment": tc.last, "remainingPayments": 30.0, "includedPeriodicFee": 50000.0, "repaymentType": "installment", "dueDay": 25.0}
		if err := validateExtra("record_debt", args); err != nil {
			t.Fatal(err)
		}
		if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2026-01-01"); err != nil {
			t.Fatal(err)
		}
		d.Debts[0].FixedPlan.EstimatedAnnualRate = 0
		raw, _ := json.Marshal(d)
		saved, err := finance.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		v := saved.Debts[0]
		p := v.FixedPlan
		if p.PeriodicFee != 50000 || p.Fees != 1500000 || p.EstimatedAnnualRate != tc.rate || !strings.Contains(installmentAnswer(args), debtRate(v)) {
			t.Fatal(p, installmentAnswer(args))
		}
		args["interestExpected"] = 0.0
		if !strings.Contains(installmentAnswer(args), "không lãi nhưng") {
			t.Fatal(args)
		}
		args["includedFees"] = 1500000.0
		if validateExtra("record_debt", args) == nil {
			t.Fatal("double fee")
		}
		p.PeriodicFee++
		if finance.ValidateInstallmentTerms(v) == nil {
			t.Fatal("inconsistent total")
		}
	}
}

func TestCompleteSavedInstallment(t *testing.T) {
	d := finance.Empty()
	args := map[string]any{"requestKey": "old-loan", "name": "Shinhan", "kind": "bank", "amount": 50e6, "minimum": 2e6, "repaymentType": "installment", "dueDay": 25.0}
	if _, err := applyMCPWrite(&d, "record_debt", args, "loan", "2026-01-01"); err != nil {
		t.Fatal(err)
	}
	update := map[string]any{"requestKey": "edit-loan", "debtId": "loan", "reason": "bổ sung kỳ", "confirmed": true, "fixedPayment": 2e6, "remainingPayments": 30.0}
	if _, err := applyMCPWrite(&d, "update_debt", update, "unused", "2026-01-03"); err == nil || !strings.Contains(missingQuestion("update_debt", update, err), "14,63%/năm") || d.Debts[0].FixedPlan != nil {
		t.Fatal(err, d)
	}
	update["includedFees"] = 0.0
	d.Payments = []finance.Payment{{DebtID: "loan", Interest: 1e5}}
	if _, err := applyMCPWrite(&d, "update_debt", update, "unused", "2026-01-03"); err == nil || d.Debts[0].FixedPlan != nil {
		t.Fatal(err, d)
	}
	d.Payments = nil
	if _, err := applyMCPWrite(&d, "update_debt", update, "unused", "2026-01-03"); err != nil {
		t.Fatal(err)
	}
	v := d.Debts[0]
	text := debtReceiptTerms(v, installmentAnswer(planArgs(v, update)))
	if len(d.Debts) != 1 || v.Balance != 50e6 || v.APR != 0 || v.FixedPlan.FirstDueDate != "2026-01-25" || strings.Count(text, "14,63%/năm") != 1 || !strings.Contains(text, "10.000.000 ₫") {
		t.Fatal(text, v)
	}
}

func TestReplaceExpiredPlan(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", RepaymentType: "installment", Original: 2e6, Balance: 2e6, Minimum: 2e6, CreatedAt: "2020-10-01", DueDay: 25, Installments: []finance.Installment{{Date: "2020-11-25", Principal: 2e6}}}}
	args := map[string]any{"requestKey": "renew-123", "confirmed": true, "debtId": "loan", "reason": "lịch mới", "fixedPayment": 1.1e6, "remainingPayments": 2.0, "firstDueDate": "2020-12-28", "includedFees": 0.0}
	apply := func(day string) error { _, err := applyMCPWrite(&d, "update_debt", args, "unused", day); return err }
	if apply("2020-12-15") == nil {
		t.Fatal("implicit replacement")
	}
	args["replaceExpiredPlan"] = true
	if apply("2020-11-15") == nil || apply("2021-01-01") == nil {
		t.Fatal("active or backdated replacement")
	}
	d.Payments = []finance.Payment{{ID: "early", DebtID: "loan", Date: "2020-11-25", Period: "2020-12", Interest: 5e4}}
	if apply("2020-12-15") == nil || len(d.Debts[0].Installments) != 1 || len(d.Payments) != 1 {
		t.Fatal("payment history lost")
	}
	d.Payments = nil
	if err := apply("2020-12-15"); err != nil {
		t.Fatal(err)
	}
	v := d.Debts[0]
	if len(d.Debts) != 1 || v.Balance != 2e6 || v.Original != 2e6 || v.ID != "loan" || v.DueDay != 28 || len(v.Installments) > 0 || v.FixedPlan == nil || v.FixedPlan.Total(v.Minimum) != 2.2e6 || v.FixedPlan.EstimatedAnnualRate <= 0 {
		t.Fatal(v)
	}
	if apply("2020-12-15") == nil {
		t.Fatal("replaced active fixed plan")
	}
}

func TestRenewAfterPartialPayment(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", RepaymentType: "installment", Original: 3e6, Balance: 2e6, Minimum: 3.2e6, CreatedAt: "2020-10-01", DueDay: 25, FixedPlan: fixedPlan(3e6, 3.2e6, 1, 3.2e6, 5e4)}}
	old := finance.Payment{ID: "past", DebtID: "loan", Date: "2020-12-01", Period: "2020-11", Principal: 1e6, Interest: 15e4, Fee: 5e4}
	d.Payments = []finance.Payment{old}
	args := map[string]any{"requestKey": "renew-123", "confirmed": true, "debtId": "loan", "reason": "lịch mới", "replaceExpiredPlan": true, "fixedPayment": 1.1e6, "remainingPayments": 2.0, "firstDueDate": "2020-12-25", "includedFees": 0.0}
	if _, err := applyMCPWrite(&d, "update_debt", args, "unused", "2020-12-15"); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(d)
	saved, err := finance.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	v := saved.Debts[0]
	if saved.Payments[0] != old || v.Original != 3e6 || v.Balance != 2e6 || v.FixedPlan.EstimatedAnnualRate != 79.16 {
		t.Fatal(v, saved.Payments)
	}
	if got := resolvePayment(v, nil, &finance.Payment{Date: "2020-11-30"}); !strings.Contains(got, "kỳ tháng nào") {
		t.Fatal(got)
	}
	if _, err := applyMCPWrite(&saved, "record_debt_payment", map[string]any{"requestKey": "pay-next", "debtId": "loan", "principal": 1e6, "interest": 1e5, "fee": 0.0}, "next", "2020-12-25"); err != nil {
		t.Fatal(err)
	}
	if left := remainingPlan(saved.Debts[0], paymentsByDebt(saved.Payments)["loan"]); left == nil || left.Interest != 1e5 || left.Fees != 0 || left.Total != 1.1e6 {
		t.Fatal(left)
	}
	saved.Payments[0].Fee++
	if saved.Validate() == nil {
		t.Fatal("unreconciled baseline accepted")
	}
}

func TestActualPaymentSplit(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", CreatedAt: "2025-01-01", DueDay: 25, Original: 50e6, Balance: 50e6, APR: 12.5, Minimum: 2e6, RepaymentType: "installment"}}
	revision := int64(4)
	ambiguous, err := (&server{}).runAITool(nil, session{}, d, []aiMessage{{Role: "user", Content: "Đã trả nợ 2 triệu, chưa biết bao nhiêu gốc, bao nhiêu lãi"}}, nil, aiCall{Name: "record_debt_payment", Arguments: `{"debtId":"loan","principal":2000000,"fee":0,"interest":0}`, revision: &revision}, nil, "")
	if err != nil || ambiguous.Action != nil || !strings.Contains(ambiguous.Message, "tách gốc") {
		t.Fatal(err, ambiguous)
	}
	call := func(fields string) aiProposal {
		t.Helper()
		reply, err := (&server{aiKey: "test"}).runAITool(nil, session{}, d, nil, nil, aiCall{Name: "record_debt_payment", Arguments: `{"debtId":"loan","totalPaid":2000000` + fields + `}`, revision: &revision}, nil, "")
		if err != nil || d.Debts[0].Balance != 50e6 || len(d.Payments) != 0 {
			t.Fatal(err, d)
		}
		return reply
	}
	for _, tc := range []struct{ fields, want string }{
		{"", "bao nhiêu là tiền lãi và có phí không"},
		{`,"fee":0`, "bao nhiêu là tiền lãi?"},
		{`,"interest":550000`, "bao nhiêu tiền phí"},
		{`,"interest":2100000,"fee":0`, "không khớp"},
		{`,"principal":1000000,"interest":500000,"fee":0`, "chưa khớp"},
	} {
		r := call(tc.fields)
		if r.Action != nil || !strings.Contains(r.Message, tc.want) {
			t.Fatal(tc, r)
		}
	}
	for _, fields := range []string{`,"interest":550000,"fee":50000`, `,"principal":1400000,"fee":50000`} {
		r := call(fields)
		if r.Action == nil || r.Action.Args["principal"] != 1.4e6 || r.Action.Args["interest"] != 550000.0 || !strings.Contains(strings.Join(r.Action.Preview, " "), "48.600.000 ₫ Lãi suất: 12,5%/năm") {
			t.Fatal(r.Message, r.Action)
		}
	}
	args := map[string]any{"requestKey": "pay-total", "debtId": "loan", "totalPaid": 2e6, "interest": 550000.0, "fee": 50000.0, "period": "2026-02"}
	if _, err := applyMCPWrite(&d, "record_debt_payment", args, "id", "2026-03-01"); err != nil || len(d.Payments) != 1 || d.Payments[0].Period != "2026-02" || d.Payments[0].Date != "2026-03-01" || d.Debts[0].Balance != 48.6e6 {
		t.Fatal(err, d)
	}
}

func TestActualPaymentBoundary(t *testing.T) {
	const today = "2026-01-15"
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "d", Name: "An", Kind: "personal", CreatedAt: "2026-01-10", Original: 100000, Balance: 100000, InterestFree: true, RepaymentType: "flexible"}}
	args := map[string]any{"requestKey": "payment-date", "debtId": "d", "date": "2026-01-09", "principal": 10000.0, "interest": 0.0, "fee": 0.0}
	if _, err := applyMCPWrite(&d, "record_debt_payment", args, "p", today); err == nil || d.Debts[0].Balance != 100000 {
		t.Fatal("pre-loan payment accepted")
	}
	for _, tc := range []struct {
		date     string
		interest float64
		valid    bool
	}{{"2026-01-09", 0, false}, {"2026-01-10", 0, true}, {today, 0, true}, {"2026-01-16", 0, false}, {today, 100, false}} {
		d.Payments = []finance.Payment{{ID: "p", DebtID: "d", Date: tc.date, Interest: tc.interest, Fee: 100}}
		if (d.CheckPaymentChanges(finance.Empty(), today) == nil) != tc.valid {
			t.Fatal(tc)
		}
		if err := d.CheckPaymentChanges(d, today); err != nil {
			t.Fatal("blocked existing data", err)
		}
	}
	old := d
	d.Payments = []finance.Payment{{ID: "p", DebtID: "d", Date: today, Interest: 200, Fee: 100}}
	if d.CheckPaymentChanges(old, today) == nil {
		t.Fatal("modified historical interest")
	}
}

func TestHistoricalRollover(t *testing.T) {
	const today = "2026-12-28"
	d := finance.Empty()
	d.CashOpening = &finance.CashOpening{Date: "2026-12-12", Amount: 700000}
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Name: "VIB", CreatedAt: "2026-12-12", Original: 30e6, Balance: 30e6, DueDay: 5}}
	before := d
	args := map[string]any{"requestKey": "historical-fee", "debtId": "card", "date": "2026-12-05", "cardMethod": "rollover", "fee": 540000.0}
	if q := paymentQuestion(d, "record_debt_payment", args, today); q != "" {
		t.Fatal(q)
	}
	if _, err := applyMCPWrite(&d, "record_debt_payment", args, "fee", today); err != nil {
		t.Fatal(err)
	}
	if err := d.CheckPaymentChanges(before, today); err != nil {
		t.Fatal(err)
	}
	if d.Payments[0].Period != "2026-12" || d.Debts[0].Balance != 30e6 || *finance.CurrentCash(d, today) != 700000 {
		t.Fatal("historical fee changed opening balances or period")
	}
	for _, key := range []string{"principal", "interest"} {
		args[key] = 1.0
		if _, err := applyMCPWrite(&d, "record_debt_payment", args, key, today); err == nil {
			t.Fatal(key)
		}
		delete(args, key)
	}
	args["date"] = "2026-12-29"
	if _, err := applyMCPWrite(&d, "record_debt_payment", args, "future", today); err == nil {
		t.Fatal("future fee")
	}
}

func TestCardCostNotPrincipal(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "card", Kind: "card", Name: "Shinhan", CreatedAt: "2026-01-01", Original: 10000000, Balance: 10000000, DueDay: 15}}
	rev := int64(1)
	proposal, err := (&server{aiKey: "test"}).runAITool(nil, session{}, d, nil, nil, aiCall{Name: "record_debt_payment", Arguments: `{"debtId":"card","date":"2026-02-10","cardMethod":"rollover","fee":670000}`, revision: &rev}, nil, "")
	if err != nil || proposal.Action == nil {
		t.Fatal(err, proposal)
	}
	_, err = applyMCPWrite(&d, "record_debt_payment", proposal.Action.Args, "payment", "2026-02-10")
	if err != nil || len(d.Payments) != 1 || len(d.Transactions) != 0 || d.Debts[0].Balance != 10000000 || d.Payments[0].Period != "2026-02" {
		t.Fatal(err, d)
	}
	s := finance.CardStatement{Period: "2026-02", MinimumDue: 500000, RolloverFee: 670000}
	if finance.CardMinimumRemaining(d.Debts[0], s, d.Payments, "") != 500000 || finance.CardRolloverFeeRemaining(d.Debts[0], s, d.Payments, "") != 0 {
		t.Fatal("wrong statement credit")
	}
	d.Payments = append(d.Payments, finance.Payment{DebtID: "card", Principal: 1e6, Interest: 200000, Fee: 10000}, finance.Payment{DebtID: "loan", Interest: 50000})
	cost := paymentsByDebt(d.Payments)
	if cost["card"].Total != 880000 || cost["card"].Rollover != 670000 || cost["loan"].Total != 50000 {
		t.Fatal(cost)
	}
}
