package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"financialsteward/backend/internal/finance"
)

func TestScanLoanEvidence(t *testing.T) {
	const name = "chị An"
	const claim = "Ảnh 2: trước lâu rồi nợ thêm Chị An, 10tr giờ trả"
	for _, turns := range [][]aiMessage{
		{{"user", claim}, {"assistant", "Có lãi không?"}, {"user", "không lãi"}},
		{{"user", claim}, {"assistant", "Khoản này có tính lãi không?"}, {"user", "không"}},
		{{"user", "Trả hết nợ cũ 10tr"}, {"assistant", "Bạn trả nợ cho ai?"}, {"user", "Là chị An."}},
		{{"user", "1. Trả góp ngân hàng\n2. Trả nợ **chị An** 10tr"}},
	} {
		if !namedOldLoan(turns, name) {
			t.Errorf("missed named loan: %v", turns)
		}
	}
	for _, turns := range [][]aiMessage{
		{{"user", "Đọc ảnh"}, {"assistant", claim}, {"user", "đúng"}},
		{{"user", "chị An mua đồ"}, {"assistant", "Còn gì nữa?"}, {"user", "trả nợ ngân hàng"}},
		{{"user", "1. Trả nợ ngân hàng\n2. Ăn tối với chị An"}},
		{{"user", "Trả nợ ngân hàng"}, {"assistant", "Ăn với ai?"}, {"user", "Chị An"}},
		{{"user", claim}, {"assistant", "Được"}, {"user", "[Ảnh] Đối chiếu nhóm ảnh chuyển khoản với sổ."}},
		{{"user", claim}, {"assistant", "Đúng không?"}, {"user", "không phải chị An, là chị Hà"}, {"assistant", "Đã hiểu"}, {"user", "đúng"}},
		{{"user", "chị An nợ mình 10tr"}},
		{{"user", "trả nợ chị Anh 10tr"}},
		{{"user", "chưa trả nợ chị An"}, {"assistant", "Được"}, {"user", "đúng"}},
		{{"user", "trả nợ chị An hay chị Hà?"}, {"assistant", "chị An"}, {"user", "ừ"}},
		{{"user", claim}, {"assistant", "Đúng không?"}, {"user", "đừng ghi"}},
		{{"user", claim}, {"assistant", "Trả hết, không lãi đúng không?"}, {"user", "không"}},
	} {
		if namedOldLoan(turns, name) {
			t.Errorf("accepted unrelated or withdrawn evidence: %v", turns)
		}
	}
}

func scanLoanServer(t *testing.T) (*server, user) {
	t.Helper()
	base, url := reminderTestServer(t)
	_, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"scan-history@example.invalid","password":"test-only-password-123!"}`)
	var owner user
	if json.Unmarshal(reg["user"], &owner) != nil || owner.ID == "" {
		t.Fatal("registration")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/responses"}, owner
}

func TestScanLoanAcrossStoredTurns(t *testing.T) {
	a, owner := scanLoanServer(t)
	var thread string
	var err error
	for _, pair := range [][2]string{
		{"[Ảnh] Đối chiếu nhóm ảnh chuyển khoản với sổ.", "Ảnh 2 là gì?"},
		{"Trước lâu rồi nợ thêm chị An 10tr giờ trả", "Khoản này không tính lãi, đúng không?"},
		{"Đúng", "Có hẹn ngày trả không?"},
		{"Có tiền thì trả", "Đã hiểu."},
		{"Đã trả hết gốc, không phí", "Còn ảnh 1?"},
		{"Ảnh 1 trả góp ngân hàng", "Đã hiểu."},
		{"Khoản ngân hàng đã tính rồi", "Cú xử lý ảnh 2 trước nhé?"},
	} {
		thread, err = a.saveChat(context.Background(), owner.ID, thread, "", pair[0], aiProposal{Message: pair[1]}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
	}
	act := scanLoanProposal(t, a, owner, thread, "Ghi ảnh 2 trước đi", 2, `{"sourceImage":2,"settledLender":"chị An","principal":10000000,"interest":0,"fee":0}`)
	if act.Args["settledLender"] != "chị An" || !strings.Contains(strings.Join(act.Preview, " "), "chị An") {
		t.Fatal(act)
	}
}

func scanLoanProposal(t *testing.T, a *server, owner user, thread, text string, image int, args string) *aiAction {
	t.Helper()
	calls := []aiCall{
		{Name: "list_financial_records", Arguments: `{"kind":"debt"}`},
		{Name: "record_debt_payment", Arguments: args},
	}
	a.aiClient = &http.Client{Transport: testRoundTrip(func(r *http.Request) (*http.Response, error) {
		if len(calls) == 0 {
			t.Fatal("unexpected model call")
		}
		c := calls[0]
		calls = calls[1:]
		raw, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "function_call", "name": c.Name, "arguments": c.Arguments}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}
	body, _ := json.Marshal(map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "revision": 0, "conversationId": thread,
		"messages": []aiMessage{{"user", text}}, "scanItems": []scanItem{
			{Amount: 2350000, Date: "2025-12-29", Direction: "out", Status: "success"},
			{Amount: 10000000, Date: "2025-12-29", Direction: "out", Status: "success"},
		}})
	out := httptest.NewRecorder()
	a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body)), session{user: owner})
	var result struct {
		Proposal     aiProposal
		ImageSources []int
	}
	if json.Unmarshal(out.Body.Bytes(), &result) != nil || !slices.Equal(result.ImageSources, []int{image}) || result.Proposal.Action == nil ||
		result.Proposal.Action.Name != "record_debt_payment" || len(calls) != 0 {
		t.Fatalf("expected a proposal for the confirmed lender and image: %s", out.Body)
	}
	return result.Proposal.Action
}

func TestScanLoanEstimateSplit(t *testing.T) {
	for _, tc := range []struct {
		name, basis              string
		schedule                 []finance.Installment
		principal, interest, fee float64
	}{
		{"schedule", "14.813", []finance.Installment{
			{Date: "2025-12-25", Principal: 2e6, Interest: 300000, Fee: 35187},
			{Date: "2026-01-25", Principal: 3e6, Interest: 150000},
		}, 2014813, 300000, 35187},
		{"APR", "12%/năm", nil, 2300000, 50000, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, owner := scanLoanServer(t)
			book := finance.Empty()
			book.Debts = []finance.Debt{{ID: "loan", Name: "Shinhan", Kind: "bank", CreatedAt: "2025-01-01", DueDay: 25,
				Original: 5e6, Balance: 5e6, APR: 12, Minimum: 2e6, RepaymentType: "installment", Installments: tc.schedule}}
			raw, _ := json.Marshal(book)
			if _, err := a.db.Exec("UPDATE financial_states SET data=$1 WHERE user_id=$2", raw, owner.ID); err != nil {
				t.Fatal(err)
			}
			act := scanLoanProposal(t, a, owner, "", "Ghi trả góp Shinhan ảnh 1, tạm tính giúp tôi", 1,
				`{"sourceImage":1,"debtId":"loan","estimateSplit":true}`)
			note, _ := act.Args["note"].(string)
			if !strings.Contains(note, tc.basis) || !slices.Contains(act.Preview, note) || act.Args["estimateSplit"] != nil ||
				act.Args["principal"] != tc.principal || act.Args["interest"] != tc.interest || act.Args["fee"] != tc.fee {
				t.Fatal("missing estimate rationale in preview", act)
			}
			read := func() finance.Data {
				t.Helper()
				if err := a.db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner.ID).Scan(&raw); err != nil {
					t.Fatal(err)
				}
				d, err := finance.Decode(raw)
				if err != nil {
					t.Fatal(err)
				}
				return d
			}
			if before := read(); len(before.Payments) != 0 || before.Debts[0].Balance != 5e6 {
				t.Fatal("preview wrote a payment")
			}
			body, _ := json.Marshal(map[string]any{"confirmed": true, "action": act})
			out := httptest.NewRecorder()
			a.confirmAIAction(out, httptest.NewRequest("POST", "/api/v1/ai/confirm", bytes.NewReader(body)), session{user: owner})
			after := read()
			if out.Code != 200 || len(after.Payments) != 1 || after.Debts[0].Balance != 5e6-tc.principal {
				t.Fatal(out.Code, out.Body, after.Debts)
			}
			var saved struct{ DebtReceipt string }
			if json.Unmarshal(out.Body.Bytes(), &saved) != nil || !strings.Contains(saved.DebtReceipt, "(tạm tính)") ||
				!strings.Contains(saved.DebtReceipt, "2.350.000") || strings.Contains(saved.DebtReceipt, "Chi phí đã trả") {
				t.Fatal("incorrect payment receipt", out.Body)
			}
			p := after.Payments[0]
			if p.Date != "2025-12-29" || p.Note != note || p.Principal != tc.principal || p.Interest != tc.interest || p.Fee != tc.fee ||
				finance.CashMovement(after, p.Date, p.Date).Net != -2350000 {
				t.Fatal("payment differs from receipt or preview", p)
			}
			if _, _, basis := paymentEstimate(after, act.Args, p.Date); basis != "" {
				t.Fatal("offered to book the same payment twice")
			}
		})
	}
}

func TestEstimateOnlyRemainingInstallment(t *testing.T) {
	const day = "2025-12-29"
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Kind: "bank", RepaymentType: "installment", Balance: 3e6}}
	args := map[string]any{"debtId": "loan", "totalPaid": 1150000.0}
	if _, _, basis := paymentEstimate(d, args, day); basis != "" {
		t.Fatal("missing rate treated as zero interest")
	}
	d.Debts[0].Installments = []finance.Installment{{Date: day, Principal: 2e6, Interest: 300000, Fee: 15000}}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2025-12-20", Principal: 1e6, Interest: 150000, Fee: 15000}}
	if i, fee, basis := paymentEstimate(d, args, day); i != 150000 || fee != 0 || basis == "" {
		t.Fatal("charged interest or fees twice", i, fee, basis)
	}
}
