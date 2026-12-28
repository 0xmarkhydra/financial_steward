package main

import (
	_ "embed"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"sort"
	"strings"
	"time"
)

const cardURI = "ui://financial-steward/finance-v1.html"
const cardMIME = "text/html;profile=mcp-app"

//go:embed finance_card.html
var cardHTML string

type financeCard struct {
	ShowAdvice     bool `json:"showAdvice,omitempty"`
	ReservePercent int  `json:"reservePercent,omitempty"`

	FlexibleBalance []float64 `json:"flexibleBalance,omitempty"`
	FlexibleSaving  []float64 `json:"flexibleSaving,omitempty"`

	From          string    `json:"from,omitempty"`
	Category      string    `json:"category,omitempty"`
	Detail        string    `json:"detail,omitempty"`
	Version       int       `json:"version"`
	Type          string    `json:"type"`
	Currency      string    `json:"currency"`
	Title         string    `json:"title"`
	Status        string    `json:"status"`
	Date          string    `json:"date"`
	Amount        *float64  `json:"amount,omitempty"`
	HouseholdNet  *float64  `json:"householdNet,omitempty"`
	HouseholdHold []float64 `json:"householdHold,omitempty"`
	OpeningBuffer float64   `json:"openingBuffer,omitempty"`
	ID            string    `json:"id,omitempty"`
	Revision      int64     `json:"revision,omitempty"`
	SpendNext     int       `json:"spendNext,omitempty"`
	SpendPeriod   string    `json:"spendPeriod,omitempty"`
	DueNext       int       `json:"dueNext,omitempty"`
	DueToday      []cardRow `json:"dueToday,omitempty"`
	Rows          []cardRow `json:"rows,omitempty"`
	More          int       `json:"more,omitempty"`
}
type cardRow struct {
	Label  string  `json:"label"`
	Amount float64 `json:"amount"`
	Detail string  `json:"detail,omitempty"`
}

func transactionReceipt(v finance.Transaction, op string, rev int64) financeCard {
	amount := v.Amount
	if v.Type == "expense" {
		amount = -amount
	}
	if v.RefundOf != "" {
		v.Category = "Hoàn tiền · " + v.Category
	}
	status := map[string]string{"record_card_purchase": "Đã ghi chi thẻ", "record_refund": "Đã hoàn", "record_transaction": "Đã ghi", "correct_transaction": "Đã sửa", "void_financial_record": "Đã xóa", "restore_transaction": "Đã khôi phục"}[op]
	detail := v.Wallet
	if label := v.OriginalLabel(); label != "" {
		if detail != "" {
			detail += " · "
		}
		detail += label
	}
	return financeCard{Version: 1, Type: "transaction", Detail: detail, Currency: "VND", Title: v.Category, Status: status, Date: v.Date, Amount: &amount, ID: v.ID, Revision: rev}
}

func reportCard(name string, out map[string]any, d finance.Data) financeCard {
	date, _ := out["asOf"].(string)
	card := financeCard{Version: 1, Currency: "VND", Date: date}
	switch name {
	case "query_savings_goals":
		return out["card"].(financeCard)
	case "query_net_worth":
		card.Type, card.Title, card.Status = "net_worth", "Tài sản ròng", "Theo sổ"
		card.Amount = out["netWorthRecorded"].(*float64)
		if card.Amount == nil {
			card.Status, card.Detail = "Thiếu số dư tổng", askWorthCash
			return card
		}
		card.Rows = []cardRow{
			{"Tiền hiện có", *out["cashBalanceRecorded"].(*float64), ""},
			{"Gốc còn phải thu", out["receivablePrincipal"].(float64), ""},
			{"Dư nợ vay", 0 - out["loanPrincipal"].(float64), ""},
			{"Dư nợ thẻ", 0 - out["cardBalance"].(float64), ""},
		}
		card.Detail = "Chỉ tính tiền và công nợ đã ghi. Chưa tính tài sản khác, dự thu hay lãi tương lai."
		if n, _ := out["investmentCapital"].(float64); n > 0 {
			card.Rows = append(card.Rows, cardRow{"Vốn chưa thu hồi", n, "Theo sổ"})
			card.Detail = "Vốn đầu tư tính theo số chưa thu hồi, không phải giá thị trường."
		}
		if out["missingInvestmentCapital"] == true {
			card.Status = "Tạm tính · Có khoản chưa rõ vốn"
		}
	case "suggest_spending_budget":
		card = out["cashRoom"].(cashRoom).card(date, false)
		if question, _ := out["monthlyPlanQuestion"].(string); question != "" && card.Amount != nil {
			card.Status = "Tạm tính"
			card.Title = strings.Replace(card.Title, "Có thể chi", "Còn lại", 1)
			if !strings.Contains(card.Detail, "?") {
				card.Detail += " " + question
			}
		}
		return card
	case "get_financial_summary":
		card.Type, card.Title, card.Status = "balance", "Số dư theo sổ", "Chưa có số dư đầu kỳ"
		if value, ok := out["cashBalanceRecorded"].(*float64); ok && value != nil {
			card.Amount = value
			card.Status = "Theo sổ"
		}

		card.Rows = []cardRow{{"Thu tháng này", out["monthIncomeRecorded"].(float64), ""}, {"Chi tháng này", out["monthExpenseRecorded"].(float64), ""}}
	case "list_upcoming_payments":
		card.Type, card.Title, card.Status = "deadlines", "Dự chi 30 ngày", "Theo lịch"
		if month, ok := out["calendarMonth"].(string); ok && len(month) == 7 {
			card.Title = "Dự chi tháng " + month[5:] + "/" + month[:4]
		}
		rows, _ := out["deadlines"].([]mcpDeadline)
		var total float64
		for _, n := range upcomingOutflows(rows) {
			total += n
		}
		card.Amount = &total
		labels := map[string]string{"loan_receivable": "Thu nợ", "scheduled_receivable": "Dự thu", "scheduled_payable": "Dự chi", "rollover": "Đáo hạn", "phuong_contribution": "Góp phường", "phuong_payout_expected": "Dự lĩnh", "card_rollover_fee": "Phí", "card_bank_minimum_check": "Đối soát", "card_minimum": "Tối thiểu", "contractual_installment": "Trả góp", "recurring_estimate": "Ước tính"}
		for _, r := range rows {
			label := labels[r.Kind]
			if verificationLabels[r.Kind] != "" {
				label = "Không cộng vào chi"
				card.Status = "Cần đối soát"
				if total == 0 {
					card.Amount = nil
				}
			}
			if label == "" {
				label = "Đến hạn"
			}
			card.Rows = append(card.Rows, cardRow{r.Name, r.Amount, r.Date + " · " + label})
		}
		if missing, _ := out["missingStatementCount"].(int); missing > 0 {
			card.Status = fmt.Sprintf("Thiếu %d sao kê", missing)
			if total == 0 {
				card.Amount = nil
			}
		}
	case "analyze_spending_behavior":
		if advice, ok := out["purchaseAdvice"].(map[string]any); ok {
			if price, ok := advice["purchasePrice"].(float64); ok {
				return purchaseCard(card, out, advice, price, d)
			}
		}
		card.Type, card.Title, card.Status = "spending", "Chi theo danh mục", "Tháng này"
		totals := map[string]float64{}
		var total float64
		if len(date) < 7 {
			return financeCard{}
		}
		for _, v := range d.SpendingTransactions() {
			if v.Spending() != 0 && v.Date >= date[:7]+"-01" && v.Date <= date {
				label := v.Category
				if secretChat.MatchString(label) {
					label = "Danh mục đã ẩn"
				}
				totals[label] += v.Spending()
				total += v.Spending()
			}
		}
		card.Amount = &total
		for label, amount := range totals {
			card.Rows = append(card.Rows, cardRow{label, amount, ""})
		}
		sort.Slice(card.Rows, func(i, j int) bool {
			a, b := card.Rows[i], card.Rows[j]
			if a.Amount == b.Amount {
				return a.Label < b.Label
			}
			return a.Amount > b.Amount
		})
	}
	if len(card.Rows) > 4 {
		card.More = len(card.Rows) - 4
		card.Rows = card.Rows[:4]
	}
	return card
}

func purchaseCard(c financeCard, out, advice map[string]any, price float64, d finance.Data) financeCard {
	c.Type, c.Title, c.Status = "spendable", "Giá dự kiến", "Tính thử · Chưa ghi sổ"
	c.Amount = &price
	room := out["cashRoom"].(cashRoom)
	cap, _ := advice["capIfStatementsPaid"].(*float64)
	daily := advice["overallDailyAfterPurchaseIfStatementsPaid"]
	if cap == nil {
		cap, _ = advice["oneTimeFlexibleCap"].(*float64)
		daily = advice["overallDailyAfterPurchase"]
	}
	switch {
	case advice["ambiguous"] == true:
		c.Detail = "Có nhiều danh mục trùng tên. Bạn muốn tính theo nhánh nào?"
		var branches []string
		for _, row := range out["recurringCategoryBudgets"].([]budgetStatus) {
			if row.focused {
				branches = append(branches, row.Category)
			}
		}
		if len(branches) > 1 {
			c.Detail = "Bạn muốn tính theo nhánh nào: " + strings.Join(branches, "; ") + "?"
		}
	case room.Incomplete:
		c.Detail = room.question
	case room.EarlyQuestion != "":
		c.Detail = room.EarlyQuestion
	case room.StatementCheck:
		c.Detail = "Cần đối chiếu số dư thẻ và sao kê trước khi tính."
	case room.Cash == nil:
		c.Detail = "Bạn đang có bao nhiêu trong ví và tài khoản?"
	case cap == nil:
		c.Detail = dailyIncomePrompt
	default:
		c.Rows = []cardRow{{"Trần chi một lần", *cap, ""}}
		if price > *cap {
			c.Rows = append(c.Rows, cardRow{"Vượt trần", price - *cap, "Không phải số tiền thiếu trong ví"})
		} else {
			c.Rows = append(c.Rows, cardRow{"Hạn mức còn sau khi mua", *cap - price, ""})
		}
		if n, ok := daily.(float64); ok {
			c.Rows = append(c.Rows, cardRow{"Chi chung mỗi ngày sau khi mua", n, "Kể cả hôm nay"})
		}
		if room.StatementExtra > 0 {
			c.Detail = "Đã giữ tiền trả đủ sao kê. "
		}
		if d.Preferences.MonthlyIncome == 0 && (d.Preferences.PlanConfigured || advice["trialIncome"] == float64(0)) {
			c.Detail += "Không có thu nhập tháng này, chỉ tính trên tiền hiện có. "
		}
		if advice["sharedOnly"] == true {
			c.Detail += "Dùng chung hạn mức nhóm cha. "
		} else if advice["categoryUnchecked"] == true && len(d.Budgets) > 0 {
			c.Detail += "Chưa xét hạn mức danh mục. "
		} else if advice["matchedBudgets"] == 0 {
			c.Detail += "Không có hạn mức riêng, chỉ xét ngân sách chung. "
		}
		if advice["needsEssentials"] == true || advice["needsReserve"] == true {
			missing, prompt := "dự phòng", planReserve
			if advice["needsEssentials"] == true {
				missing, prompt = "sinh hoạt", dailyLivingPrompt
			}
			c.Status = "Tạm tính · Chưa trừ " + missing
			if price <= *cap {
				c.Rows[1].Label = "Còn trước khi trừ " + missing
			}
			if len(c.Rows) > 2 {
				c.Rows[2].Label = "Tạm tính mỗi ngày sau khi mua"
			}
			c.Rows[0].Label = "Trần tạm tính"
			c.Detail += "Chưa thể kết luận nên mua. " + prompt
		}
	}
	return c
}

func cardTool(name string) bool {
	switch name {
	case "manage_savings_goal", "query_savings_goals", "query_net_worth", "suggest_spending_budget", "record_debt", "update_debt", "reconcile_debt_balance", "set_debt_installments", "query_spending", "get_financial_summary", "list_upcoming_payments", "analyze_spending_behavior", "record_refund", "record_transfer", "record_card_purchase", "record_transaction", "correct_transaction", "void_financial_record", "restore_transaction":
		return true
	}
	return false
}

func cardResource(read bool) map[string]any {
	r := map[string]any{"uri": cardURI, "mimeType": cardMIME, "name": "Quản gia tài chính", "_meta": map[string]any{"ui": map[string]any{"prefersBorder": false, "csp": map[string]any{"connectDomains": []string{}, "resourceDomains": []string{}}}}}
	if read {
		r["text"] = cardHTML
	}
	return r
}
func cardResult(name string, output any, data *finance.Data) any {
	if !cardTool(name) {
		return mcpToolResult(output, false)
	}
	var doc map[string]any
	raw, err := json.Marshal(output)
	if err != nil || json.Unmarshal(raw, &doc) != nil || doc == nil {
		return mcpToolResult(output, false)
	}
	if data != nil {
		card := reportCard(name, output.(map[string]any), *data)
		if card.Version == 1 {
			doc["card"] = card
		}
	}
	// Keep the legacy JSON text intact for MCP clients reading content[0].
	result := mcpToolResult(output, false).(map[string]any)
	if card, ok := doc["card"]; ok {
		result["structuredContent"] = map[string]any{"card": card}
	} else if doc["saved"] == true {
		result["structuredContent"] = map[string]any{"saved": true}
	}
	return result
}

const flowTitle = "Dòng tiền ròng tháng "
const incomeTitle = "Thu nhập theo sổ tháng "
const borrowedTitle = "Tổng gốc vay mới bằng tiền tháng "

func monthSummaryReply(d finance.Data, now time.Time, title string, previous bool) aiProposal {
	now = now.In(spendZone)
	period := "này"
	if previous {
		now = now.AddDate(0, 0, -now.Day())
		period = "trước"
	}
	out := mcpFinanceOutputAt(d, "get_financial_summary", now).(map[string]any)
	if title == flowTitle {
		net := out["monthNetRecorded"].(float64)
		c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: out["asOf"].(string), Title: title + period, Status: "Theo sổ", Amount: &net, Detail: "Dòng tiền ròng là mức thay đổi tiền mặt và tiền trong ví, không phải số dư hay số có thể chi."}
		c.Rows = []cardRow{
			{"Thu nhập", out["monthIncomeRecorded"].(float64), "Gồm lãi cho vay đã nhận"},
			{"Chi tiêu", out["monthExpenseRecorded"].(float64), "Đã trừ hoàn tiền"},
			{"Thu trừ chi", out["monthIncomeLessSpending"].(float64), "Trước điều chỉnh dòng tiền"},
		}
		for _, item := range []struct {
			key, label string
			sign       float64
		}{
			{"monthCardSpendingNet", "Điều chỉnh chi qua thẻ tín dụng", 1},
			{"monthBorrowedCash", "Tiền vay thực nhận", 1},
			{"monthPrincipalPaid", "Trả gốc vay và thẻ", -1},
			{"monthLentCash", "Cho vay bằng tiền", -1},
			{"monthPrincipalCollected", "Gốc cho vay thu hồi", 1},
			{"monthSharedAdvancedCash", "Ứng hộ khi chia hóa đơn", -1},
			{"monthSharedReimbursed", "Thu lại tiền ứng hộ", 1},
			{"phuongCashReceived", "Lĩnh phường", 1},
			{"phuongCashPaid", "Đóng phường", -1},
		} {
			if n := out[item.key].(float64); n != 0 {
				c.Rows = append(c.Rows, cardRow{item.label, n * item.sign, ""})
			}
		}
		if out["monthCardSpendingNet"].(float64) != 0 {
			c.Detail += " Chi qua thẻ đã tính vào chi tiêu nhưng chỉ trừ tiền khi trả thẻ."
		}
		return reportReply(c)
	}
	if title == borrowedTitle {
		principal := out["monthBorrowedPrincipal"].(float64)
		c := financeCard{Version: 1, Type: "spendable", Title: borrowedTitle + period, Currency: "VND", Date: out["asOf"].(string), Amount: &principal, Status: "Theo ngày giải ngân", Detail: "Tiền vay không phải thu nhập. Không tính nợ cũ và mua chịu.", Rows: []cardRow{{"Thực nhận", out["monthBorrowedCash"].(float64), "Chỉ phần này làm tăng tiền mặt"}}}
		if diff := out["monthDisbursementDifference"].(float64); diff > 0 {
			c.Rows = append(c.Rows, cardRow{"Chênh lệch khi giải ngân", diff, "Chưa xác định là phí hay khoản khác"})
		}
		return reportReply(c)
	}
	total := out["monthIncomeRecorded"].(float64)
	interest := out["monthLoanInterestReceived"].(float64)
	c := financeCard{Version: 1, Type: "spendable", Currency: "VND", Date: out["asOf"].(string), Title: incomeTitle + period, Status: "Theo sổ", Amount: &total, Detail: "Chỉ tính khoản đã nhận, không cộng thu nhập dự kiến."}
	if interest > 0 {
		c.Rows = append(c.Rows, cardRow{"Khoản thu khác", total - interest, ""}, cardRow{"Lãi cho vay đã nhận", interest, "Đã tính trong thu nhập"})
	}
	for _, item := range []struct{ key, label string }{
		{"monthBorrowedCash", "Tiền vay thực nhận"},
		{"monthPrincipalCollected", "Gốc cho vay thu hồi"},
		{"monthSharedReimbursed", "Thu lại tiền ứng hộ"},
		{"monthRefundsReceived", "Tiền hoàn mua hàng"},
		{"phuongCashReceived", "Tiền lĩnh phường"},
	} {
		if amount := out[item.key].(float64); amount > 0 {
			c.Rows = append(c.Rows, cardRow{item.label, amount, "Không cộng vào thu nhập"})
		}
	}
	if total == 0 {
		c.Detail += " Chưa thấy khoản thu trong kỳ. Tháng " + period + " bạn đã nhận lương hay khoản thu nào khác chưa?"
	}
	return reportReply(c)
}
