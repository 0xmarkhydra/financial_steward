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

func TestScanLoanAcrossStoredTurns(t *testing.T) {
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
	defer db.Close()
	a := server{db: db, aiKey: "test", aiModel: "test", aiEndpoint: "https://example.invalid/responses"}
	var thread string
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
	calls := []aiCall{
		{Name: "list_financial_records", Arguments: `{"kind":"debt"}`},
		{Name: "record_debt_payment", Arguments: `{"sourceImage":2,"settledLender":"chị An","principal":10000000,"interest":0,"fee":0}`},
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
		"messages": []aiMessage{{"user", "Ghi ảnh 2 trước đi"}}, "scanItems": []scanItem{{Amount: 2350000, Date: "2025-12-29"}, {Amount: 10000000, Date: "2025-12-29"}}})
	out := httptest.NewRecorder()
	a.aiReminderProposal(out, httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(body)), session{user: owner})
	var result struct {
		Proposal     aiProposal
		ImageSources []int
	}
	if json.Unmarshal(out.Body.Bytes(), &result) != nil || !slices.Equal(result.ImageSources, []int{2}) || result.Proposal.Action == nil ||
		result.Proposal.Action.Args["settledLender"] != "chị An" || !strings.Contains(strings.Join(result.Proposal.Action.Preview, " "), "chị An") {
		t.Fatalf("expected a proposal for the confirmed lender and image: %s", out.Body)
	}
}
