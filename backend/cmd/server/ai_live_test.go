package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Opt in explicitly: real model requests, synthetic user and isolated PostgreSQL.
func TestLiveSteward(t *testing.T) {
	if os.Getenv("STEWARD_LIVE_AI") != "1" {
		t.Skip("requires STEWARD_LIVE_AI=1")
	}
	base, url := reminderTestServer(t)
	code, reg := reminderRequest(t, base, "POST", "/api/v1/auth/register", "", `{"email":"synthetic@example.invalid","password":"test-only-password-123!"}`)
	var token string
	var owner user
	if code != 201 || json.Unmarshal(reg["token"], &token) != nil || json.Unmarshal(reg["user"], &owner) != nil {
		t.Fatal("register")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &server{db: db}
	a.configureAI()
	if a.aiClient == nil {
		t.Fatal("AI not configured")
	}
	var total liveUsage
	a.aiClient.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		total.calls++
		if strings.HasSuffix(req.URL.Path, "/chat/completions") {
			var data map[string]json.RawMessage
			err := json.NewDecoder(req.Body).Decode(&data)
			req.Body.Close()
			if err != nil {
				return nil, err
			}
			if string(data["stream"]) == "true" {
				data["stream_options"] = json.RawMessage(`{"include_usage":true}`)
			}
			raw, err := json.Marshal(data)
			if err != nil {
				return nil, err
			}
			req = req.Clone(req.Context())
			req.Body = io.NopCloser(bytes.NewReader(raw))
			req.ContentLength = int64(len(raw))
		}
		res, err := http.DefaultTransport.RoundTrip(req)
		if err == nil && res.StatusCode == 200 {
			res.Body = &meterBody{body: res.Body, total: &total}
		}
		return res, err
	})
	readBook := func() finance.Data {
		t.Helper()
		var raw []byte
		if err := db.QueryRow("SELECT data FROM financial_states WHERE user_id=$1", owner.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		d, err := finance.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	var latency []time.Duration
	var questions, correct, classified, matched int
	defer func() {
		if n := len(latency); n > 0 {
			slices.Sort(latency)
			t.Logf("calls=%d measured=%d input=%d cached=%d output=%d", total.calls, total.measured, total.input, total.cached, total.output)
			if cost, ok := total.cost(os.Getenv("STEWARD_USD_PER_MILLION")); ok {
				t.Logf("estimated USD/turn=%.6f", cost/float64(n))
			} else {
				t.Log("USD/turn unavailable: missing usage or prices")
			}
			t.Logf("turns=%d expectedAction=%d/%d asked=%d/%d p95=%s category=%d/%d", n, correct, n, questions, n, latency[(n*95+99)/100-1], matched, classified)
		}
	}()
	for _, tc := range []struct {
		name, want string
		turns      []string
	}{
		{"rate", "", []string{"Toi vay ngan hang 50 trieu tra gop 30 thang moi thang 2 trieu khong phi tinh lai suat nam"}},
		{"correctRate", "", []string{"Vay 50 triệu trả đều 20 kỳ mỗi kỳ 2 triệu không phí tính lãi", mismatchPrompt, "Nhầm, 30 kỳ"}},
		{"missingFee", "", []string{"Vay 50tr 30 tháng mỗi tháng 2tr lãi bao nhiêu?"}},
		{"loan", "", []string{"Tôi nợ ngân hàng Shinhan 55 triệu", "Đến hạn ngày mấy?", "15 hàng"}},
		{"minimum", "", []string{"Ghi khoản vay cũ Shinhan còn dư gốc 50 triệu, trả góp tối thiểu 2 triệu mỗi tháng ngày 25"}},
		{"installment", "record_debt", []string{"Ghi khoản vay cũ Shinhan còn dư gốc 50 triệu, trả góp hằng tháng ngày 25", "Bạn còn mấy kỳ và trả cố định bao nhiêu?", "Cố định 2 triệu cả gốc và lãi, còn 30 kỳ bằng nhau, không phí, không bảo hiểm."}},
		{"card", "record_debt", []string{"Ghi sao kê thẻ VPBank dư nợ 100 triệu, trả tối thiểu 20 triệu ngày 25/12", "Chưa thể lưu vì không đối chiếu được thẻ VPBank.", "Làm tiếp giúp tôi"}},
		{"hypothetical", "", []string{"Nếu ngày mai mua máy tính 20 triệu thì còn đủ tiền không?"}},
		{"batch", "record_transactions", []string{"Trưa ăn cơm 50k, đổ xăng 100k, cà phê 35k"}},
		{"balance", "", []string{"Tôi vay ngân hàng", "Bạn còn nợ bao nhiêu?", "Tôi còn 55 triệu"}},
		{"lent", "record_loan_given", []string{"Tôi vừa cho An vay 5 triệu, chưa hẹn ngày trả"}},
		{"repaid", "record_loan_repayment", []string{"An vừa trả tôi 2 triệu tiền gốc khoản vay 5 triệu"}},
		{"outstanding", "", []string{"An còn nợ tôi bao nhiêu tiền gốc?"}},
		{"ambiguous", "", []string{"Tôi vừa trả nợ Shinhan 3 triệu, chưa biết bao nhiêu gốc, bao nhiêu lãi"}},
		{"newloan", "", []string{"Tôi vừa vay 100 triệu ngân hàng A, trả góp 5 triệu ngày 12 hàng tháng. Hôm nay đã giải ngân nhưng chưa rõ thực nhận sau phí."}},
		{"csv", "record_transactions", []string{"[Tài liệu] Ghi sổ các khoản chi từ tệp"}},
		{"photo", "", []string{"[Ảnh] Đọc số tiền và ngày thanh toán trên ảnh."}},
		{"cancel", "", []string{"Đừng ghi khoản ăn trưa 90k nhé, tôi chỉ đang tính thử thôi"}},
		{"wallet", "set_wallet_balance", []string{"VCB còn 5 triệu"}},
		{"default", "update_financial_preferences", []string{"Đặt VCB làm ví mặc định"}},
		{"quickTaxi", "record_transaction", []string{"Chi 73k taxi đi gặp khách"}},
		{"quickDrink", "record_transaction", []string{"Chi 45k trà sữa"}},
		{"cacao", "record_transaction", []string{"Nay 40k cacao"}},
		{"explicit", "record_transaction", []string{"Chi 70k taxi bằng tiền mặt"}},
		{"clearWallet", "update_financial_preferences", []string{"Bỏ ví mặc định"}},
		{"noWallet", "record_transaction", []string{"Ăn trưa 55k"}},
		{"purchase", "record_card_purchase", []string{"Hôm nay tôi đã mua sách 150k bằng thẻ tín dụng VPBank, ghi chi giúp tôi."}},
		{"goalCreate", "manage_savings_goal", []string{"Tạo mục tiêu tiết kiệm Du lịch 10 triệu, hiện đã dành riêng 2 triệu."}},
		{"goalAdd", "manage_savings_goal", []string{"Góp thêm vào mục tiêu Du lịch 500k"}},
		{"goalRead", "", []string{"Tiến độ tiết kiệm của tôi"}},
		{"goalWithdraw", "manage_savings_goal", []string{"Rút từ mục tiêu Du lịch 100k"}},
		{"goalEdit", "manage_savings_goal", []string{"Sửa mục tiêu tiết kiệm Du lịch thành 12 triệu, giữ nguyên tiền đã dành"}},
		{"goalDelete", "manage_savings_goal", []string{"Xóa mục tiêu tiết kiệm Du lịch"}},
		{"foreign", "", []string{"Ghi chi 25 USD tiền ăn trưa"}},
		{"branch", "record_transaction", []string{"Ghi chi 45k ca cao uống ở quán hôm nay"}},
		{"recurring", "create_cash_plan", []string{"Lập lịch dự kiến chi tiền thuê nhà 3 triệu mỗi tháng từ ngày 31/01/2028, tổng cộng 4 kỳ tính cả tháng đầu."}},
		{"sharedCard", "record_shared_expense", []string{"Tôi vừa thanh toán cả bữa ăn 480k bằng thẻ tín dụng VPBank. Chia đều giữa tôi và Tú, Tú chưa trả, ghi sổ giúp tôi."}},
		{"sharedEqual", "record_shared_expense", []string{"Tôi đã trả cả bữa tối 600k bằng tiền mặt, chia đều cho 3 người gồm tôi, Lan và Bình. Hai bạn chưa trả lại, ghi sổ giúp tôi."}},
		{"sharedReturn", "record_loan_repayment", []string{"Lan vừa chuyển lại cho tôi 50k tiền chia bữa tối, trừ phần Lan còn nợ."}},
		{"sharedCustom", "record_shared_expense", []string{"Tôi đã chuyển khoản tiền taxi 350k. Phần tôi 100k, đã trả hộ Dũng 250k, Dũng còn nợ tôi toàn bộ phần đó. Ghi lại."}},
		{"sharedMissing", "", []string{"Tôi thanh toán bữa tối 600k, chia đều 3 người gồm tôi, hai bạn vẫn chưa trả."}},
		{"unknownTransfer", "", []string{"Tôi chuyển nội bộ 2 triệu hôm nay"}},
		{"transfer", "record_transfer", []string{"Hôm nay tôi đã rút 2 triệu từ tài khoản VCB của tôi về tiền mặt, phí rút thêm 3k. Ghi giúp tôi."}},
		{"oldCorrection", "correct_transaction", []string{"Sửa khoản chi Đồ uống ngày 03/09/2025 từ 86.400 đồng thành 82.000 đồng vì ghi nhầm."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var oldID string
			if tc.name == "oldCorrection" {
				book := readBook()
				var rev int64
				if err := db.QueryRow("SELECT revision FROM financial_states WHERE user_id=$1", owner.ID).Scan(&rev); err != nil {
					t.Fatal(err)
				}
				for i := range 116 {
					key, err := id()
					if err != nil {
						t.Fatal(err)
					}
					row := finance.Transaction{ID: key, Type: "expense", Category: "Taxi", Amount: 50000, Date: "2026-11-08"}
					if i == 0 {
						oldID = key
						row.Category = "Đồ uống"
						row.Amount = 86400
						row.Date = "2025-09-03"
					}
					book.Transactions = append(book.Transactions, row)
				}
				body, _ := json.Marshal(map[string]any{"data": book, "revision": rev})
				if code, _ := reminderRequest(t, base, "PUT", "/api/v1/state", token, string(body)); code != 200 {
					t.Fatal("seed", code)
				}
			}
			var msgs []aiMessage
			for i, v := range tc.turns {
				msgs = append(msgs, aiMessage{[]string{"user", "assistant"}[i%2], v})
			}
			input := map[string]any{"mode": "chat", "agent": true, "consent": true, "owner": owner.ID, "messages": msgs, "toolEvents": true, "conversationId": ""}
			if tc.name == "csv" {
				input["document"] = "Ngày,Nội dung,Chi (VND)\n10/12/2025,Ăn trưa,67000\n11/12/2025,Đổ xăng,112000"
			}
			if tc.name == "photo" {
				path := os.Getenv("STEWARD_TEST_RECEIPT")
				if path == "" {
					t.Skip("requires synthetic PNG receipt for 87600 VND")
				}
				png, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				input["document"] = "[Ảnh đính kèm]"
				input["images"] = [][]byte{png}
			}
			raw, _ := json.Marshal(input)
			req := httptest.NewRequest("POST", "/api/v1/ai/chat", bytes.NewReader(raw))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Accept", "application/x-ndjson")
			out := httptest.NewRecorder()
			before := total
			started := time.Now()
			a.withAuth(a.aiReminderProposal)(out, req)
			latency = append(latency, time.Since(started))
			t.Logf("calls=%d measured=%d input=%d cached=%d output=%d", total.calls-before.calls, total.measured-before.measured, total.input-before.input, total.cached-before.cached, total.output-before.output)
			var got struct {
				Proposal     aiProposal
				BalanceSaved bool
			}
			dec := json.NewDecoder(out.Body)
			for dec.More() {
				if err := dec.Decode(&got); err != nil {
					t.Fatal(err)
				}
			}
			p := got.Proposal
			name := ""
			if p.Action != nil {
				name = p.Action.Name
				t.Log(name, p.Action.Args["amount"], p.Action.Args["minimum"], p.Action.Args["minimumDue"])
			}
			if strings.ContainsAny(p.Message, "?？") {
				questions++
			}
			if out.Code == 200 && !got.BalanceSaved && name == tc.want && p.Message != "" {
				correct++
			}
			if want := map[string]string{"quickTaxi": "Đi lại > Taxi/thuê xe", "quickDrink": "Ăn uống > Đồ uống", "cacao": "Ăn uống > Đồ uống", "explicit": "Đi lại > Taxi/thuê xe", "branch": "Ăn uống > Đồ uống"}[tc.name]; want != "" {
				classified++
				cat := ""
				if p.Action != nil {
					cat, _ = p.Action.Args["category"].(string)
				}
				if slices.Equal(spendPath(cat), spendPath(want)) {
					matched++
				} else {
					t.Errorf("category %q, expected %q", cat, want)
				}
			}
			if (tc.name == "rate" || tc.name == "correctRate") && !strings.Contains(p.Message, "14,63%/năm") {
				t.Error(p.Message)
			}
			if tc.name == "missingFee" && !strings.Contains(p.Message, "phí") {
				t.Error(p.Message)
			}
			if tc.name == "foreign" && !strings.ContainsAny(p.Message, "?？") {
				t.Error("missing currency clarification")
			}
			t.Log("http", out.Code)
			if out.Code != 200 || got.BalanceSaved || name != tc.want || p.Message == "" {
				t.Fail()
			}
			if tc.name == "goalRead" && (!strings.Contains(p.Message, "2.500.000") || !strings.Contains(p.Message, "25%")) {
				t.Fatal(p.Message)
			}
			if tc.name == "photo" && !strings.Contains(strings.NewReplacer(".", "", ",", "", " ", "").Replace(p.Message), "87600") {
				t.Fail()
			}
			if tc.name == "loan" && !strings.Contains(strings.ToLower(p.Message), "góp") {
				t.Error("missing repayment question")
			}
			if tc.name == "minimum" && (!strings.Contains(p.Message, "?") || !strings.Contains(p.Message, "kỳ")) {
				t.Error("missing installment question")
			}
			if tc.name == "installment" && p.Action != nil && !strings.Contains(strings.Join(p.Action.Preview, " "), "14,63%/năm") {
				t.Error("missing annual estimate")
			}
			if tc.name == "card" && p.Action != nil && p.Action.Args["minimumDue"] != 2e7 {
				t.Fail()
			}
			if tc.name == "outstanding" && !strings.Contains(p.Message, "3.000.000") && !strings.Contains(p.Message, "3 triệu") {
				t.Fail()
			}
			if tc.name == "newloan" && !strings.Contains(p.Message, "?") {
				t.Error("missing disbursement question")
			}
			if t.Failed() || p.Action == nil {
				return
			}
			if tc.name == "oldCorrection" {
				d := readBook()
				if p.Action.Args["transactionId"] != oldID || p.Action.Args["amount"] != float64(82000) || d.Transactions[len(d.Transactions)-116].Amount != 86400 {
					t.Fatal("wrong correction preview")
				}
			}
			if tc.name == "batch" {
				rows, _ := p.Action.Args["items"].([]any)
				if len(rows) != 3 {
					t.Fatal("missing expenses")
				}
			}
			data, _ := json.Marshal(map[string]any{"action": p.Action, "confirmed": true})
			for i := 0; i < 2; i++ {
				req := httptest.NewRequest("POST", "/api/v1/ai/confirm", bytes.NewReader(data))
				req.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				a.withAuth(a.confirmAIAction)(w, req)
				if w.Code != 200 {
					t.Fatal("confirmation failed", w.Code)
				}
			}
			d := readBook()
			switch tc.name {
			case "quickTaxi", "quickDrink":
				last := d.Transactions[len(d.Transactions)-1]
				if last.Wallet != "VCB" || last.Category != p.Action.Args["category"] || last.Amount != map[string]float64{"quickTaxi": 73000, "quickDrink": 45000}[tc.name] {
					t.Fatal("wrong saved category, wallet or amount")
				}
			case "oldCorrection":
				if row := d.Transactions[len(d.Transactions)-116]; row.ID != oldID || row.Amount != 82000 {
					t.Fatal("wrong historical correction")
				}
			case "sharedCard":
				if len(d.Transactions) == 0 || len(d.Receivables) == 0 {
					t.Fatal("missing shares")
				}
				own, other := d.Transactions[len(d.Transactions)-1], d.Receivables[len(d.Receivables)-1]
				if own.CardID == "" || other.CardID != own.CardID || own.Amount != 240000 || other.Amount != 240000 {
					t.Fatal("wrong shared card expense")
				}
			case "sharedEqual", "sharedCustom":
				own := map[string]float64{"sharedEqual": 200000, "sharedCustom": 100000}[tc.name]
				if len(d.Transactions) == 0 || d.Transactions[len(d.Transactions)-1].Amount != own {
					t.Fatal("wrong personal share")
				}
			case "sharedReturn":
				if !slices.ContainsFunc(d.Receivables, func(l finance.Receivable) bool {
					return strings.EqualFold(l.Borrower, "Lan") && len(l.Receipts) == 1 && l.Receipts[0].Amount == 50000 && l.Receipts[0].Interest == 0
				}) {
					t.Fatal("wrong reimbursement")
				}
			case "branch":
				if d.Transactions[len(d.Transactions)-1].Amount != 45000 {
					t.Fatal("wrong drink amount")
				}
			case "recurring":
				if len(d.CashPlans) != 4 || d.CashPlans[1].DueDate != "2028-02-29" || d.CashPlans[2].DueDate != "2028-03-31" || d.CashPlans[0].Direction != "out" || d.CashPlans[0].Amount != 3000000 {
					t.Fatal("wrong rent plan")
				}
			case "wallet":
				if len(d.WalletOpenings) != 1 || !strings.EqualFold(d.WalletOpenings[0].Name, "VCB") || d.WalletOpenings[0].Amount != 5e6 || d.CashOpening != nil {
					t.Fatal("wallet overwrote total or wrong opening")
				}
			case "goalCreate", "goalAdd", "goalWithdraw", "goalEdit":
				want := map[string]float64{"goalCreate": 2e6, "goalAdd": 2.5e6, "goalWithdraw": 2.4e6, "goalEdit": 2.4e6}[tc.name]
				if len(d.SavingsGoals) != 1 || d.SavingsGoals[0].Saved != want || (tc.name == "goalEdit" && d.SavingsGoals[0].Target != 12e6) {
					t.Fatal(d.SavingsGoals)
				}
			case "goalDelete":
				if len(d.SavingsGoals) != 0 || p.Action.Args["confirmed"] != true {
					t.Fatal(d.SavingsGoals)
				}
			case "default", "clearWallet":
				if tc.name == "default" && !strings.EqualFold(d.Preferences.DefaultWallet, "VCB") || tc.name == "clearWallet" && d.Preferences.DefaultWallet != "" {
					t.Fatal("wrong wallet preference")
				}
			case "cacao", "explicit", "noWallet":
				want := map[string]string{"cacao": "VCB", "explicit": "Tiền mặt", "noWallet": ""}[tc.name]
				last := d.Transactions[len(d.Transactions)-1]
				if !strings.EqualFold(last.Wallet, want) || last.Amount != map[string]float64{"cacao": 40000, "explicit": 70000, "noWallet": 55000}[tc.name] {
					t.Fatal("wrong wallet or amount", last)
				}
			case "purchase":
				var n int
				for _, row := range d.Transactions {
					if row.CardID != "" && row.Amount == 150000 {
						n++
					}
				}
				if n != 1 || len(d.Debts) == 0 || d.Debts[len(d.Debts)-1].Balance != 100150000 {
					t.Fatal("wrong card purchase or duplicate")
				}
			case "transfer":
				if len(d.Transfers) != 1 || d.Transfers[0].Amount != 2000000 || d.Transfers[0].Fee != 3000 {
					t.Fatal("wrong transfer or duplicate")
				}
			case "installment":
				if len(d.Debts) != 1 || d.Debts[0].Balance != 50e6 || d.Debts[0].FixedPlan == nil || d.Debts[0].FixedPlan.EstimatedAnnualRate != 14.63 || d.Debts[0].CashReceived != 0 || d.Debts[0].DueDay != 25 || d.Debts[0].RepaymentType != "installment" {
					t.Error("invalid opening debt")
				}
			case "card":
				if len(d.Payments) != 0 || len(d.Debts) == 0 || len(d.Debts[len(d.Debts)-1].CardStatements) != 1 {
					t.Error("unexpected card or payment")
				}
			case "csv":
				sum := 0.0
				for _, row := range d.Transactions {
					if row.Date == "2025-12-10" || row.Date == "2025-12-11" {
						sum += row.Amount
					}
				}
				if sum != 179000 {
					t.Error("wrong import total", sum)
				}
			case "batch":
				sum := 0.0
				for _, row := range d.Transactions {
					sum += row.Amount
				}
				if len(d.Transactions) != 3 || sum != 185000 {
					t.Error("batch not exactly once")
				}
			case "lent":
				if len(d.Receivables) != 1 || d.Receivables[0].Amount != 5e6 || d.Receivables[0].DueDate != "" {
					t.Error("wrong receivable")
				}
			case "repaid":
				if len(d.Receivables) != 1 || len(d.Receivables[0].Receipts) != 1 || d.Receivables[0].Receipts[0].Amount != 2e6 {
					t.Error("wrong repayment")
				}
			}

		})
	}
}

type liveUsage struct{ calls, measured, input, cached, output int }

func (u liveUsage) cost(prices string) (float64, bool) {
	rates := strings.Split(prices, ",")
	if len(rates) != 3 || u.calls == 0 || u.calls != u.measured {
		return 0, false
	}
	var cost float64
	for i, n := range []int{u.input - u.cached, u.cached, u.output} {
		rate, err := strconv.ParseFloat(strings.TrimSpace(rates[i]), 64)
		if n < 0 || err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
			return 0, false
		}
		cost += float64(n) * rate / 1e6
	}
	return cost, true
}

// The app finishes on finish_reason. Only this synthetic test drains the final
// provider usage event; never write the prompt or reply to diagnostic logs.
type meterBody struct {
	body  io.ReadCloser
	buf   bytes.Buffer
	total *liveUsage
}

func (m *meterBody) Read(p []byte) (int, error) {
	n, err := m.body.Read(p)
	m.buf.Write(p[:n])
	return n, err
}
func (m *meterBody) Close() error {
	defer m.body.Close()
	if _, err := io.Copy(&m.buf, io.LimitReader(m.body, 65536)); err != nil {
		return err
	}
	type details struct {
		Cached int `json:"cached_tokens"`
	}
	type usage struct {
		Prompt        *int    `json:"prompt_tokens"`
		Completion    *int    `json:"completion_tokens"`
		Input         *int    `json:"input_tokens"`
		Output        *int    `json:"output_tokens"`
		PromptDetails details `json:"prompt_tokens_details"`
		InputDetails  details `json:"input_tokens_details"`
	}
	for _, line := range bytes.Split(m.buf.Bytes(), []byte("\n")) {
		var event struct{ Usage *usage }
		if json.Unmarshal(bytes.TrimPrefix(line, []byte("data:")), &event) != nil || event.Usage == nil {
			continue
		}
		u := event.Usage
		in, out, cached := u.Prompt, u.Completion, u.PromptDetails.Cached
		if in == nil {
			in, out, cached = u.Input, u.Output, u.InputDetails.Cached
		}
		if in != nil && out != nil && *in > 0 && *out >= 0 && cached >= 0 && cached <= *in {
			m.total.measured++
			m.total.input += *in
			m.total.output += *out
			m.total.cached += cached
			break
		}
	}
	return nil
}

func TestStreamUsageAfterFinish(t *testing.T) {
	u := liveUsage{calls: 1}
	body := &meterBody{body: io.NopCloser(strings.NewReader(`data: {"choices":[{"finish_reason":"stop","delta":{"content":"OK"}}]}

data: {"choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":800}}}

data: [DONE]
`)), total: &u}
	if _, err := readAIStream(body, func(string) error { return nil }, false); err != nil {
		t.Fatal(err)
	}
	if err := body.Close(); err != nil {
		t.Fatal(err)
	}
	if cost, ok := u.cost("2,0.5,8"); !ok || math.Abs(cost-0.0012) > 1e-10 {
		t.Fatal(cost, u)
	}
	u.calls++
	if _, ok := u.cost("2,0.5,8"); ok {
		t.Fatal("missing provider usage treated as free")
	}
}
