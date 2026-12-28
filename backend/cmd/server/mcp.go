package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

type mcpDeadline struct {
	Name   string  `json:"name"`
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	Kind   string  `json:"kind"`
}

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}
type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

func mcpReadTools() []any {
	vndAmount := map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}
	cardMinimums := func(withDate bool) map[string]any {
		fields := map[string]any{"card": map[string]any{"type": "string"}, "month": map[string]any{"type": "string"}, "amount": vndAmount}
		if withDate {
			fields["dueDate"] = map[string]any{"type": "string", "format": "date"}
		}
		return map[string]any{"type": "array", "minItems": 1, "maxItems": 60, "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"card", "month", "amount"}, "properties": fields}}
	}
	trialFields := map[string]any{"view": map[string]any{"type": "string", "enum": []string{"extraDebt", "household"}}, "reservePercent": map[string]any{"type": "integer", "minimum": 0, "maximum": 100}, "trialIncome": vndAmount, "trialEssentials": vndAmount, "trialReserve": vndAmount, "trialCash": vndAmount, "unlistedBills": map[string]any{"type": "array", "maxItems": 50, "items": vndAmount}}
	monthNumber := map[string]any{"type": "integer", "minimum": 1, "maximum": 12}
	trialFields["planMonths"] = monthNumber
	trialFields["openingCash"] = vndAmount
	trialFields["noIncomeMonths"] = map[string]any{"type": "array", "maxItems": 12, "uniqueItems": true, "items": monthNumber}
	trialFields["incomeOverrides"] = map[string]any{"type": "array", "maxItems": 12, "items": map[string]any{"type": "object", "required": []string{"month", "amount"}, "additionalProperties": false, "properties": map[string]any{"month": monthNumber, "amount": vndAmount}}}
	trialFields["savingTarget"] = vndAmount
	trialFields["monthlyCosts"] = map[string]any{"type": "array", "minItems": 1, "maxItems": 15, "items": map[string]any{"type": "object", "required": []string{"label", "amount"}, "additionalProperties": false, "properties": map[string]any{"label": map[string]any{"type": "string", "minLength": 1, "maxLength": 60}, "amount": vndAmount, "fromMonth": monthNumber, "throughMonth": monthNumber}}}
	trialFields["trialSaving"] = vndAmount
	trialFields["savingPercent"] = trialFields["reservePercent"]
	tools := []any{
		map[string]any{"name": "reconcile_ledger", "description": "Read-only internal consistency check of recorded financial events, wallet movements, outstanding debts and receivables. Does not access bank records or detect duplicate real-world payments.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}},
		map[string]any{"name": "query_savings_goals", "description": "Read progress and remaining amounts of all recorded savings goals. Use view=monthly for the monthly contribution card; optional firstContribution, trialCash (including earmarked cash) trialEssentials (full month outside scheduled bills), trialReserve (outside goals) and trialIncome (next month net income excluding borrowing; only use zero if explicit) are hypothetical VND amounts. For missing statements in the next calendar month only, pass cardMinimums as explicitly supplied card name, month YYYY-MM and minimum VND, not payments. Include dueDate YYYY-MM-DD only if provided; otherwise the simulation conservatively sets cash aside from day one. Carry previous assumptions across follow-ups, ask for missing amounts, never save them. monthlyPlan gives a level monthly contribution starting today, prioritizing early deadlines. Savings are earmarked within cash, not spending or additional assets.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"view": map[string]any{"type": "string", "enum": []string{"monthly"}}, "cardMinimums": cardMinimums(true), "firstContribution": vndAmount, "trialCash": vndAmount, "trialEssentials": vndAmount, "trialReserve": vndAmount, "trialIncome": vndAmount}, "additionalProperties": false}},
		map[string]any{"name": "query_net_worth", "description": "Current recorded net worth in VND. Use netWorthRecorded, not spendable money. Null means ask for total cash, never sum wallets. No historical or projected valuations.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}},
		map[string]any{"name": "get_financial_summary", "description": "Read-only financial summary in VND. monthFinancingCosts includes interest and fees already counted in monthExpenseRecorded and monthDebtPaid. rolloverFeesPaid is part of feesPaid. Principal is not a financing cost. monthBorrowedCash is net loan proceeds, not income. monthLoanDisbursed and monthLoanRepaid include shared bills. Use monthLentCash and monthPrincipalCollected for loans only. monthSharedAdvancedCash and monthSharedReimbursed are shared bills only, not income. monthDisbursementDifference is not necessarily fees. calendarRemainingPayable includes priorUnpaidCashPlans. If incompleteObligations is true, ask for reconciliation; do not infer a surplus.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}},
		map[string]any{"name": "list_upcoming_payments", "description": "Read-only upcoming debt deadlines, rollover markers and scheduled payables/receivables within 30 days by default. Use period=next_month for the entire next calendar month in Vietnam. Expected cash is not bank-verified.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"period": map[string]any{"type": "string", "enum": []string{"next_month"}}}, "additionalProperties": false}},
		map[string]any{"name": "suggest_spending_budget", "description": "For a standalone monthly household calculation based ONLY on stated figures, use view=household, trialIncome (monthly total), monthlyCosts (separate named VND amounts, exclude subtotals and savings), optional trialSaving (fixed monthly goal) OR savingPercent (whole 0-100 percent of monthly income, preserve on income changes). For household projections use planMonths=1..12, optionally savingTarget (total still to save across the horizon instead of a monthly goal), fromMonth and throughMonth on costs (inclusive 1-based months; equal for one-off expenses). Use incomeOverrides for months with different total household income (amount replaces income, never a delta). Supply the complete override list on edits; use 0 only for explicitly no income. Alternative noIncomeMonths is only for zero-income months; never combine both lists. With planMonths only, openingCash is money explicitly available for this plan at the start, never inferred from ledger, protected reserves or savings already counted toward a target. householdNet includes openingCash once after planned savings. householdHold lists how much of each monthly surplus to carry forward for later deficits. openingBuffer is the minimum additional cash needed at the start, not another cost. flexibleSaving, when present, is an alternative sequence of monthly contributions that replaces planned savings, never adds to them. flexibleBalance shows month-end balances for that alternative only; householdNet and householdHold describe the original plan. Do not double-count these amounts. Repeat the full scenario on follow-up unless continueHousehold is available. Never use for real affordability or combine with ledger assumptions. For a read-only monthly simulation, pass explicit VND assumptions from the conversation. Include prior answers only when starting a scenario from scratch. For percentage reserves pass reservePercent (integer 0-100), never alongside trialReserve; preserve the percentage when income changes. unlistedBills is an array of individual outstanding amounts this month not already in the ledger or essentials. Never include a subtotal, paid amount or duplicate. Use [] only if explicitly none; omit unknown values. With arguments use the returned message/card, not a write tool. Without arguments: if monthlyPlanQuestion is nonempty, monthly figures are provisional. Ask that question before recommending a spending amount; unconfigured fields are unknown, not zero. For early debt repayment call with view=extraDebt and only trialCash, trialEssentials, trialReserve and unlistedBills if known. Never assume zero reserve. Repeat trial inputs on follow-up. Use returned question or card; extraDebtRoom without this view is provisional before unrecorded bills, never a payoff quote. Null means verify obligations, cash, overdue items and essential spending first. Use list_financial_records for debt details. Before ranking extra payments, exclude card balances already covered by the full current statement and next-month statements due within seven days, net of actual payments. Also exclude unpaid installment principal reserved this month and early next month within seven days. Interest and fees do not reduce principal. Do not deduct reserved payments from extraDebtRoom again. Use cashRoom for spendable money now and month-end forecast. spendableNow already reserves nextMonthDueWithinWeek. Ask nextMonthPaymentQuestion if present before quoting spending room. Never spend expected income. Null spendableNow means missing cash or incomplete obligations. discretionaryMonthlyBudget is a full-month plan after scheduled bills (paid net of refunds and outstanding including overdue) and dated savings. Do not subtract these again. It is not remaining cash. Use monthlyNetAfterSpendingAndGoals for the signed monthly plan after actual flexible spending and essential overruns. A negative value is the total deficit; never add other shortfalls to it. If incompleteObligations is true, ask before quoting a surplus.", "inputSchema": map[string]any{"type": "object", "properties": trialFields, "additionalProperties": false}},
		map[string]any{"name": "analyze_spending_behavior", "description": "When purchaseAdvice.needsReserve is true, ask about trialReserve before recommending a purchase; zero only if confirmed. For a variable-income budget use irregularIncome=true. Compare the three completed months and simulate the lowest. Only override explicitly supplied monthly totals via incomeLastMonth, incomeTwoMonthsAgo or incomeThreeMonthsAgo (VND, zero only if confirmed). Optional trialEssentials outside bills, extraSaving (fixed VND) OR extraSavingPercent (whole percent) beyond reserve and goals. No writes. For irregularIncome, jobLoss or emergencyMonths: cardMinimums is the full list of explicitly provided future minimums for missing statements, one per card and YYYY-MM month. Only the next two months for irregularIncome, up to 12 future months for emergencyMonths or jobLoss. Never infer or record a payment. For an emergency fund target over 1-12 full months starting next month, pass emergencyMonths, optionally with jobLossEssentials. Pass emergencySaved only for explicitly earmarked VND, never total cash. contributionMonths (1-120) requires emergencySaved and is the time to build the fund, distinct from coverage. Optional fundMonthlyIncome is a trial net income for contributionMonths only, including explicit zero. For a what-if delay of a scheduled salary within the next 7 days, pass salaryDelayDays. Optionally supply salaryDate (original YYYY-MM-DD before delay), salaryAmount (net VND) and trialCash (current total cash including reserves) as explicitly provided. Carry them forward across replies. Returns a 7-day bill forecast, without editing the schedule. Prior-month refunds reduce net spending but do not reset this month’s living plan. Use estimatedFlexibleRemaining for planning. For a one-off purchase pass purchasePrice in VND and category if known. Optional trialReserve is the total cash to protect in VND, replacing the saved reserve for this simulation only. If categoryUnchecked, state overall estimate only and ask which category if budgets exist. overallDailyAfterPurchase is across categories including today; prefer overallDailyAfterPurchaseIfStatementsPaid. Prefer roomAfterPurchaseIfStatementsPaid over roomAfterPurchase; negative means over cap, not total cash deficit. Missing room means unknown. For loss of income or a runway estimate pass jobLoss=true, even with no amounts known. Optionally pass trialCash (total cash now including reserves and earmarked savings) and monthlySupport (hypothetical income at the start of each future month) in VND. Job-loss simulations only: jobLossEssentials is total monthly living costs outside scheduled bills including this month, futureEssentials overrides from next month. Do not combine a job loss scenario with a purchase, salary delay or emergency fund target. Zero requires explicit user input. categoryLimitOverlaps reports child limits above their closest shared cap, not actual overspending. Never add nested excesses. suggestedRemaining splits unused shared room proportionally after net spending, not saved limits or cash. Pass category for advice about a specific budget to put it first in the 10 returned rows; use the full path for a subcategory. Use for total category limits (categoryLimitTotal excludes nested caps), comparison to income and budget advice, including questions combining an overspend check with next steps. Compare cashRoom.spendableIfStatementsPaid with spendableNow when present; minimum payments may incur interest. For loss of income use noIncomeScenario (null if cash, obligations or essentials unknown). State assumptions and current month deficit and firstShortMonth. After 3 fully covered months use runway.coveredMonths and runway.firstShortMonth up to 12 months. Ask runway.question if present. If incompleteFrom is present ask question instead of estimating coverage. Use monthComparison for net spending across equal elapsed days in this month and last. incomeReplay repeats those three incomes in order at month starts, subtracting essentials and replayCostsByMonth (includes bills, goals, reserve, scheduled group contributions and debt payments). If replayQuestion is nonempty, monthly arrays are incomplete: ask it, never assume missing amounts are zero. cumulativeNetByMonth excludes opening cash. minimumOpening covers the largest cumulative shortfall. Alternatively minimumMonthlyTopUp is deposited at the start of each of the three months; never add both; netWithoutOpening excludes that buffer. Not a forecast. For irregular income use recordedIncomeByMonth (last three completed months, zero may mean missing data). lowestRecordedMonthlyIncome is a planning scenario only, null if any month has no income recorded. Ask nextMonthPaymentQuestion if nonempty. Daily cash limits and purchase caps already reserve nextMonthDueWithinWeek; never subtract it twice. Only with purchasePrice, repeat any user-specified trialCash (current balance), trialIncome (monthly income), trialEssentials (monthly living costs outside scheduled bills) in VND across follow-ups. Never invent missing amounts or save these simulations. For a discretionary purchase pass category and use purchaseAdvice.oneTimeFlexibleCap. If purchaseAdvice.needsEssentials is true, all caps and daily amounts are provisional: ask for living costs before recommending a purchase. Prefer capIfStatementsPaid when available to preserve full statement payment and goals; dailyLimitAfterStatementsAndGoals is the corresponding overall daily limit. If ambiguous ask for a full category path. sharedOnly means a shared cap, matchedBudgets=0 means cash and monthly plan only. remainingWithinParents includes parent constraints; oneTimeFlexibleCap also respects cash, monthly plan and dated savings (null if unknown). For category pace use projectedMonthSpend and projectedOverBy (linear estimate at current net pace, not actual overspending). Null means no projection. Read-only personal monthly budget planning, spending habits, category suggestions and daily allowance. Use recommendedDailyLimit for daily spending including today. It protects full statements and dated goals; confirmed zero income uses existing cash only. If null, resolve missing data (configuredEssentials=false means unknown living costs) or statement discrepancies first. Do not substitute a monthly projection. savingsNeededThroughMonthEnd excludes already allocated cash, overdue and undated goals. Never count expected income. Null means insufficient data. Suggestions are not saved budgets.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"irregularIncome": map[string]any{"type": "boolean", "enum": []bool{true}}, "incomeLastMonth": vndAmount, "incomeTwoMonthsAgo": vndAmount, "incomeThreeMonthsAgo": vndAmount, "extraSaving": vndAmount, "extraSavingPercent": trialFields["reservePercent"], "cardMinimums": cardMinimums(false), "emergencySaved": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "fundMonthlyIncome": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "contributionMonths": map[string]any{"type": "integer", "minimum": 1, "maximum": 120}, "emergencyMonths": map[string]any{"type": "integer", "minimum": 1, "maximum": 12}, "salaryDate": map[string]any{"type": "string", "format": "date"}, "salaryAmount": map[string]any{"type": "integer", "minimum": 1, "maximum": 9e15}, "salaryDelayDays": map[string]any{"type": "integer", "minimum": 1, "maximum": 30}, "jobLoss": map[string]any{"type": "boolean", "enum": []bool{true}}, "jobLossEssentials": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "futureEssentials": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "trialCash": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "trialIncome": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "trialEssentials": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "trialReserve": vndAmount, "purchasePrice": map[string]any{"type": "integer", "minimum": 1, "maximum": 9000000000000000}, "monthlySupport": map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000}, "category": map[string]any{"type": "string", "minLength": 1, "maxLength": 100}}, "additionalProperties": false}},
	}
	for _, raw := range tools {
		t := raw.(map[string]any)
		if t["name"] == "analyze_spending_behavior" {
			t["description"] = t["description"].(string) + " For affordability or purchase advice, unlistedBills is the explicit list of unpaid obligations through this month outside the ledger and living costs. Use [] only if the user explicitly confirms none; omit when unknown. Never count a paid, already recorded or subtotal amount. This is a read-only assumption, not a ledger change."
			t["inputSchema"].(map[string]any)["properties"].(map[string]any)["unlistedBills"] = trialFields["unlistedBills"]
			t["description"] = t["description"].(string) + " For filtered spending history use query_spending. For a current month category breakdown use view=recorded. For repeated discretionary costs to cut over the last 30 days use view=repeated. For current category budget pace and projected overspending use view=pace, optionally with category. No other parameters with view. Never use a view for affordability."
			t["inputSchema"].(map[string]any)["properties"].(map[string]any)["view"] = map[string]any{"type": "string", "enum": []string{"recorded", "repeated", "pace"}}
			t["description"] = t["description"].(string) + " For multi-month or salary-delay scenarios crossing a month, futureUnlistedBills is the complete explicitly confirmed list of unrecorded obligations after this month within the scenario's forecast window, each with amount and dueDate YYYY-MM-DD within the next 12 months. Salary-delay forecasts cover only the next seven days. Use [] only if the user confirms none within that window. Repeat recurring obligations as dated items only when the user provides their dates; never infer or save them."
			t["inputSchema"].(map[string]any)["properties"].(map[string]any)["futureUnlistedBills"] = map[string]any{"type": "array", "maxItems": 50, "items": map[string]any{"type": "object", "additionalProperties": false, "required": []string{"amount", "dueDate"}, "properties": map[string]any{"amount": vndAmount, "dueDate": map[string]any{"type": "string", "format": "date"}}}}
			t["description"] = t["description"].(string) + " For salary delay when unlistedBills has a positive total, currentUnlistedBills must list each amount and its user-provided dueDate in the current month. Their sum must equal unlistedBills. Do not invent dates."
			t["inputSchema"].(map[string]any)["properties"].(map[string]any)["currentUnlistedBills"] = t["inputSchema"].(map[string]any)["properties"].(map[string]any)["futureUnlistedBills"]
		}
	}
	return tools
}

var mcpTitles = map[string]string{
	"reconcile_ledger":              "Đối soát sổ",
	"query_savings_goals":           "Tiến độ tiết kiệm",
	"query_net_worth":               "Tài sản ròng",
	"get_financial_summary":         "Tổng hợp tài chính",
	"list_upcoming_payments":        "Lịch thanh toán",
	"suggest_spending_budget":       "Ngân sách",
	"analyze_spending_behavior":     "Phân tích chi tiêu",
	"list_financial_records":        "Tra cứu sổ",
	"record_transfer":               "Chuyển nội bộ",
	"record_refund":                 "Ghi hoàn tiền",
	"record_card_purchase":          "Chi bằng thẻ tín dụng",
	"record_transactions":           "Ghi nhiều khoản thu chi",
	"record_transaction":            "Ghi thu chi",
	"record_shared_expense":         "Chia hóa đơn",
	"record_loan_given":             "Cho vay",
	"record_loan_repayment":         "Thu hồi khoản vay",
	"estimate_installment_interest": "Tính lãi trả góp",
	"record_debt":                   "Thêm khoản nợ",
	"update_debt":                   "Sửa khoản nợ",
	"reconcile_debt_balance":        "Đối chiếu dư nợ",
	"set_card_statement":            "Sao kê thẻ",
	"set_wallet_balance":            "Số dư từng ví",
	"set_cash_opening":              "Số dư đầu ngày",
	"set_debt_installments":         "Lịch trả góp",
	"set_debt_payoff_terms":         "Phí tất toán",
	"estimate_debt_payoff":          "Ước tính tất toán",
	"record_debt_payment":           "Trả nợ",
	"create_cash_plan":              "Lập kế hoạch",
	"manage_investment":             "Đầu tư",
	"manage_savings_goal":           "Mục tiêu tiết kiệm",
	"edit_category":                 "Sửa hạng mục",
	"create_category":               "Tạo hạng mục",
	"manage_category":               "Quản lý danh mục",
	"set_budget":                    "Đặt ngân sách tháng",
	"record_phuong_entry":           "Ghi kỳ phường",
	"create_phuong_group":           "Tạo dây phường",
	"activate_phuong_group":         "Kích hoạt dây phường",
	"set_phuong_contribution":       "Đổi mức góp phường",
	"set_phuong_payout_plan":        "Kế hoạch lĩnh phường",
	"link_phuong_cash_plan":         "Liên kết kỳ phường",
	"get_phuong_projection":         "Dự tính kỳ phường",
	"create_rollover":               "Lịch đáo hạn",
	"update_rollover_status":        "Cập nhật đáo hạn",
	"settle_cash_plan":              "Hoàn tất kế hoạch",
	"cancel_cash_plan":              "Hủy kế hoạch",
	"set_loan_due_date":             "Hạn thu hồi nợ",
	"update_financial_preferences":  "Thiết lập tài chính",
	"correct_transaction":           "Sửa giao dịch",
	"remove_duplicate_debt":         "Xóa khoản nợ trùng",
	"restore_transaction":           "Khôi phục giao dịch",
	"void_financial_record":         "Xóa bản ghi",
	"value_asset":                   "Định giá tài sản",
	"query_spending":                "Tra cứu chi tiêu",
	"list_personal_reminders":       "Xem lời nhắc",
	"create_personal_reminder":      "Tạo lời nhắc",
	"update_personal_reminder":      "Sửa lời nhắc",
	"delete_personal_reminder":      "Xóa lời nhắc",
}

func mcpTools() []any {
	tools := mcpReadTools()
	for _, raw := range tools {
		raw.(map[string]any)["annotations"] = map[string]any{"readOnlyHint": true, "openWorldHint": false}
	}
	tools = append(tools, mcpExtraTools()...)
	tools = append(tools, valuationTool(), spendTool())
	return append(tools, reminderTools()...)
}

func mcpAccess(name string) string {
	if isReminderTool(name) {
		return oauthReminderScope
	}
	if name != "estimate_installment_interest" && isMCPExtra(name) {
		return oauthWriteScope
	}
	return oauthReadScope
}

func (a *server) mcp(w http.ResponseWriter, r *http.Request, s session) {
	if r.Method != http.MethodPost {
		fail(w, 405, "MCP chỉ hỗ trợ POST.")
		return
	}
	var req mcpRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if len(req.ID) == 0 {
		response(w, 400, mcpResponse{JSONRPC: "2.0", Error: map[string]any{"code": -32600, "message": "Request id required"}})
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		response(w, 400, mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32600, "message": "Invalid Request"}})
		return
	}
	var currency *bookCurrency
	if req.Method == "tools/list" || req.Method == "tools/call" {
		var err error
		if currency, err = a.currencyFor(r.Context(), s.user.ID); err != nil {
			fail(w, 500, "Không thể đọc dữ liệu.")
			return
		}
	}
	var result any
	switch req.Method {
	case "initialize":
		var init struct {
			Version string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &init)
		switch init.Version {
		case "2025-06-18", "2025-11-25":
		default:
			init.Version = "2025-03-26"
		}
		result = map[string]any{"protocolVersion": init.Version, "capabilities": map[string]any{"tools": map[string]any{}, "resources": map[string]any{}}, "serverInfo": map[string]any{"name": "financial-steward", "version": "0.3.0"}}
	case "ping":
		result = map[string]any{}

	case "resources/list":
		result = map[string]any{"resources": []any{cardResource(false)}}
	case "resources/templates/list":
		result = map[string]any{"resourceTemplates": []any{}}
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if json.Unmarshal(req.Params, &p) != nil || p.URI != cardURI {
			response(w, 200, mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32002, "message": "Resource not found"}})
			return
		}
		result = map[string]any{"contents": []any{cardResource(true)}}
	case "tools/list":
		tools := mcpTools()
		for _, raw := range tools {
			tool := raw.(map[string]any)
			scopes := []string{oauthReadScope}
			name := tool["name"].(string)
			tool["title"] = mcpTitles[name]
			if access := mcpAccess(name); access != oauthReadScope {
				scopes = append(scopes, access)
			}
			schemes := []any{map[string]any{"type": "oauth2", "scopes": scopes}}
			tool["securitySchemes"] = schemes
			meta, _ := tool["_meta"].(map[string]any)
			if meta == nil {
				meta = map[string]any{}
			}
			meta["securitySchemes"] = schemes
			if cardTool(tool["name"].(string)) {
				meta["ui"] = map[string]any{"resourceUri": cardURI}
				meta["openai/outputTemplate"] = cardURI
			}
			tool["_meta"] = meta
		}
		result = map[string]any{"tools": tools}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			response(w, 200, mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32602, "message": "Invalid params"}})
			return
		}
		if currency != nil && p.Arguments != nil {
			currency.arguments(p.Arguments, "")
		}
		if isReminderTool(p.Name) {
			if !oauthHasScope(s.scope, oauthReminderScope) {
				result = mcpScopeChallenge(w, s.scope, oauthReminderScope)
			} else {
				result = a.mcpReminder(r.Context(), s, p.Name, p.Arguments)
			}
			break
		}
		if p.Name == "estimate_installment_interest" {
			if err := validateExtra(p.Name, p.Arguments); err != nil {
				result = mcpToolResult(map[string]any{"error": err.Error()}, true)
				break
			}
			if p.Arguments["compareMonthlyBudget"] != true {
				result = mcpToolResult(map[string]any{"message": installmentAnswer(p.Arguments)}, false)
				break
			}
		}
		if p.Name == "reconcile_ledger" {
			if len(p.Arguments) > 0 {
				result = mcpToolResult(map[string]any{"error": "no arguments allowed"}, true)
				break
			}
			check, err := a.checkLedger(r.Context(), s.user.ID)
			if err != nil {
				result = mcpToolResult(map[string]any{"error": "cannot reconcile ledger"}, true)
			} else {
				result = mcpToolResult(check, false)
			}
			break
		}
		if p.Name == "value_asset" {
			out, ok := valuation(p.Arguments, time.Now())
			result = mcpToolResult(out, !ok)
			break
		}
		if p.Name == "query_spending" {
			result = a.querySpending(r.Context(), s.user.ID, p.Arguments)
			break
		}
		if p.Name != "estimate_installment_interest" && isMCPExtra(p.Name) {
			if !oauthHasScope(s.scope, oauthWriteScope) {
				result = mcpScopeChallenge(w, s.scope, oauthWriteScope)
			} else {
				output, err := a.mcpExtra(r.Context(), s.user.ID, p.Name, p.Arguments)
				if err != nil {
					result = mcpToolResult(map[string]any{"error": err.Error()}, true)
				} else {
					result = cardResult(p.Name, output, nil)
				}
			}
			break
		}
		initial, validGoal := monthlyGoalArgs(p.Arguments)
		monthlyGoals := p.Name == "query_savings_goals" && validGoal
		if (p.Name == "query_net_worth" || p.Name == "query_savings_goals") && len(p.Arguments) > 0 && !monthlyGoals {
			result = mcpToolResult(map[string]any{"error": "no arguments allowed"}, true)
			break
		}
		if p.Name != "estimate_installment_interest" && p.Name != "query_savings_goals" && p.Name != "query_net_worth" && p.Name != "get_financial_summary" && p.Name != "list_upcoming_payments" && p.Name != "suggest_spending_budget" && p.Name != "analyze_spending_behavior" {
			response(w, 200, mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32602, "message": "Unknown tool"}})
			return
		}
		var raw []byte
		if err := a.db.QueryRowContext(r.Context(), "SELECT data FROM financial_states WHERE user_id=$1", s.user.ID).Scan(&raw); err != nil {
			fail(w, 500, "Không thể đọc dữ liệu.")
			return
		}
		data, err := finance.Decode(raw)
		if err != nil {
			fail(w, 500, "Dữ liệu tài chính không hợp lệ.")
			return
		}
		if p.Name == "estimate_installment_interest" {
			result = mcpToolResult(map[string]any{"message": estimateFromTool(data, p.Arguments, nil, time.Now().In(spendZone))}, false)
			break
		}
		if p.Name == "suggest_spending_budget" && len(p.Arguments) > 0 {
			reply, ok := budgetTrial(data, time.Now(), p.Arguments)
			if !ok {
				result = mcpToolResult(map[string]any{"error": "invalid budget assumptions"}, true)
			} else {
				result = mcpToolResult(map[string]any{"message": reply.Message, "card": reply.report}, false)
			}
			break
		}
		if p.Name == "list_upcoming_payments" && len(p.Arguments) > 0 {
			if len(p.Arguments) != 1 || p.Arguments["period"] != "next_month" {
				result = mcpToolResult(map[string]any{"error": "invalid period"}, true)
			} else {
				result = cardResult(p.Name, nextMonthPayments(data, time.Now()), &data)
			}
			break
		}
		if p.Name == "analyze_spending_behavior" {
			if _, present := p.Arguments["view"]; present {
				reply, ok := spendingHistoryView(data, time.Now(), p.Arguments)
				if !ok {
					result = mcpToolResult(map[string]any{"error": "invalid spending view"}, true)
				} else {
					out := map[string]any{"message": reply.Message}
					if reply.report != nil {
						out["card"] = reply.report
					}
					result = cardResult(p.Name, out, nil)
				}
				break
			}
			before := data
			trial, args, known, valid := spendingAssumptions(data, time.Now(), p.Arguments)
			if !valid {
				result = mcpToolResult(map[string]any{"error": "invalid unrecorded obligations"}, true)
				break
			}
			if !known {
				focus, _ := budgetFocus(args)
				recorded := recordedSpendingOnly(before, time.Now(), focus)
				if len(args) == 0 {
					result = cardResult(p.Name, recorded, &before)
				} else {
					result = mcpToolResult(recorded, false)
				}
				break
			}
			futureRequired := multiPeriodSpending(args, time.Now())
			if _, supplied := args["futureUnlistedBills"]; futureRequired || supplied {
				var futureKnown, futureValid bool
				trial, args, futureKnown, futureValid = futureSpendingAssumptions(trial, time.Now(), args)
				if !futureValid {
					result = mcpToolResult(map[string]any{"error": "invalid future obligations"}, true)
					break
				}
				if !futureKnown && futureRequired {
					result = mcpToolResult(map[string]any{"assumptionsRequired": "futureUnlistedBills", "message": futureObligationsQuestion(args, time.Now())}, false)
					break
				}
			}
			if args["salaryDelayDays"] != nil {
				var datesKnown, datesValid bool
				trial, args, datesKnown, datesValid = currentDatedSpending(before, trial, time.Now(), args)
				if !datesValid {
					result = mcpToolResult(map[string]any{"error": "invalid current obligation dates"}, true)
					break
				}
				if !datesKnown {
					result = mcpToolResult(map[string]any{"assumptionsRequired": "currentUnlistedBills", "message": "Cần số tiền và ngày đến hạn từng khoản tháng này để tính dòng tiền theo ngày."}, false)
					break
				}
			}
			data, p.Arguments = trial, args
		}
		if p.Name == "analyze_spending_behavior" && len(p.Arguments) > 0 {
			if reply, ok := irregularTool(data, time.Now(), p.Arguments); ok {
				result = mcpToolResult(map[string]any{"message": reply.Message, "card": reply.report}, false)
				break
			}
			if reply, ok := emergencyTool(data, time.Now(), p.Arguments); ok {
				result = mcpToolResult(map[string]any{"message": reply.Message, "card": reply.report}, false)
				break
			}
			if reply, ok := salaryTool(data, time.Now(), p.Arguments); ok {
				result = mcpToolResult(map[string]any{"message": reply.Message, "card": reply.report}, false)
				break
			}
			if trial, ok := stressArgs(data, time.Now(), p.Arguments); ok {
				reply := stressProjection(data, time.Now(), trial, false)
				result = mcpToolResult(map[string]any{"message": reply.Message, "card": reply.report}, false)
				break
			}
			focus, valid := budgetFocus(p.Arguments)
			if !valid {
				result = mcpToolResult(map[string]any{"error": "invalid budget category"}, true)
			} else {
				now := time.Now().In(spendZone)
				scenario := purchaseScenario(data, now, p.Arguments)
				out := mcpFinanceOutputAt(scenario, p.Name, now, focus).(map[string]any)
				priceComparison(out, p.Arguments, data.Preferences)
				result = cardResult(p.Name, out, &scenario)
			}
			break
		}
		output := mcpFinanceOutput(data, p.Name)
		if monthlyGoals {
			out := output.(map[string]any)
			if len(p.Arguments) > 1 {
				plan, ok := trialGoalPlan(data, time.Now(), initial, p.Arguments)
				if !ok {
					result = mcpToolResult(map[string]any{"error": "invalid next-month card minimum"}, true)
					break
				}
				out["monthlyPlan"] = plan
			}
			out["card"] = out["monthlyPlan"]
		}
		result = cardResult(p.Name, output, &data)
	default:
		response(w, 200, mcpResponse{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32601, "message": "Method not found"}})
		return
	}
	if currency != nil {
		if raw, err := json.Marshal(result); err == nil {
			if value, ok := decodeNumbers(raw); ok {
				result = currency.outside(value, "")
			}
		}
	}
	response(w, 200, mcpResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
}

// ChatGPT's tool-level OAuth challenge is intentionally a JSON-RPC tool result.
// A plain isError does not trigger linking. Also advertise the same challenge
// in the HTTP header for clients that inspect it. Never change a token's scope here.
func mcpScopeChallenge(w http.ResponseWriter, current, required string) any {
	scopes := current + " " + required
	message := required + " permission required"
	challenge := fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource/mcp", error="insufficient_scope", scope="%s", error_description="%s"`, oauthOrigin(), scopes, message)
	w.Header().Set("WWW-Authenticate", challenge)
	w.Header().Set("Cache-Control", "no-store")
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": message}}, "isError": true, "_meta": map[string]any{"mcp/www_authenticate": []string{challenge}}}
}

// mcpFinanceOutput uses Vietnam local calendar dates, not the server's UTC date.
func mcpFinanceOutput(d finance.Data, tool string) any {
	loc, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		loc = time.FixedZone("ICT", 7*60*60)
	}
	return mcpFinanceOutputAt(d, tool, time.Now().In(loc))
}

// mcpFinanceOutputAt is intentionally pure so the date-sensitive rules can be tested.
func mcpFinanceOutputAt(d finance.Data, tool string, now time.Time, focus ...string) any {
	if tool == "query_savings_goals" {
		today := now.In(spendZone).Format(time.DateOnly)
		c := savingsReport(d, now)
		return map[string]any{"asOf": today, "currency": "VND", "goals": d.SavingsGoals, "monthlyPlan": monthlyGoalPlan(d, now, nil), "allocatedSavings": c.Amount, "card": c}
	}
	if tool == "query_net_worth" {
		return netWorth(d, now.In(spendZone).Format(time.DateOnly))
	}
	now = now.In(spendZone)
	today := now.Format("2006-01-02")
	loans, cards, receivable, future := balancesAt(d, today)
	paidForPeriod := map[string]finance.PriorPaid{}
	paidByDate, costsByDate := map[string]float64{}, map[string]float64{}
	cardCosts := 0.0
	for _, p := range d.Payments {
		if p.Date > today {
			continue
		}
		if strings.HasPrefix(p.Date, today[:7]) {
			paidByDate[p.DebtID] += p.Principal + p.Interest + p.Fee
			costsByDate[p.DebtID] += p.Interest + p.Fee
		}
		if p.Period == today[:7] || (p.Period == "" && strings.HasPrefix(p.Date, today[:7])) {
			paid := paidForPeriod[p.DebtID]
			paid.Add(p)
			paidForPeriod[p.DebtID] = paid
		}
	}
	minTotal, debtPlan := 0.0, 0.0
	cardBankMinimumRemaining, cardPlannedCash := 0.0, 0.0
	missingStatementCount := 0
	for _, v := range withStatements(d, today).Debts {
		v.Balance += future[v.ID]
		// Loan cash left on the payment date, including closed loans and payments
		// for another period. Card purchases already enter spending separately.
		if v.CreatedAt > today {
			continue
		}
		paid := paidForPeriod[v.ID]
		covered := paid.Principal + paid.Interest + paid.Fee
		if v.Kind == "card" {
			cardCosts += costsByDate[v.ID]
			debtPlan += costsByDate[v.ID]
			if v.Balance <= 0 {
				continue
			}
			if row, ok := finance.CardStatementFor(v, now.Format("2006-01")); ok {
				remaining := finance.CardMinimumRemaining(v, row, d.Payments, today)
				cardBankMinimumRemaining += remaining
				planned := row.MinimumDue
				if row.Method == "rollover" {
					planned = row.RolloverFee
					remaining = finance.CardRolloverFeeRemaining(v, row, d.Payments, today)
				}
				cardPlannedCash += planned
				minTotal += planned
				debtPlan += remaining
			} else {
				missingStatementCount++
				if len(v.CardStatements) == 0 {
					due := v.MonthlyDue(now, paid.Principal)
					minTotal += due
					debtPlan += max(0, due-covered)
				}
			}
			continue
		}
		debtPlan += paidByDate[v.ID]
		if v.Balance <= 0 {
			continue
		}
		due := v.MonthlyDue(now, paid.Principal)
		minTotal += due
		if len(v.Installments) > 0 {
			// An overpayment of principal cannot settle contractual interest or fees.
			var contract finance.PriorPaid
			for _, row := range v.Installments {
				if strings.HasPrefix(row.Date, today[:7]) {
					contract.Principal += row.Principal
					contract.Interest += row.Interest
					contract.Fee += row.Fee
				}
			}
			covered = min(paid.Principal, contract.Principal) + min(paid.Interest, contract.Interest) + min(paid.Fee, contract.Fee)
		} else if v.RepaymentType == "interest_only" {
			covered = paid.Interest
		} else if principalOnlyPeriod(v, today[:7]) {
			covered = paid.Principal
		}
		debtPlan += max(0, due-covered)
	}
	if tool == "analyze_spending_behavior" {
		result := spendingBehaviorMCP(d, now, debtPlan, focus...).(map[string]any)
		result["minimumDebtPayments"] = minTotal
		result["monthlyDebtAllocation"] = debtPlan
		if d.Preferences.ReservePercent > 0 {
			result["reservePercent"] = d.Preferences.ReservePercent
		}
		result["cardCostsPaidThisMonth"] = cardCosts
		return result
	}
	if tool == "get_financial_summary" {
		var income, expense, refunds, cardSpend float64
		month := now.Format("2006-01")
		for _, v := range d.SpendingTransactions() {
			if v.Date > today || len(v.Date) < 7 || v.Date[:7] != month {
				continue
			}
			if v.Spending() == 0 {
				income += v.Amount
			} else {
				expense += v.Spending()
				if v.CardID != "" {
					cardSpend += v.Spending()
				}
				if v.RefundOf != "" {
					refunds += v.Amount
				}
			}
		}
		principalPaid, costs := monthlyPayments(d.Payments, today)
		phuongIn, phuongOut := 0.0, 0.0
		for _, entry := range d.PhuongEntries {
			if entry.Date > today || len(entry.Date) < 7 || entry.Date[:7] != month {
				continue
			}
			if entry.Kind == "payout" {
				phuongIn += entry.Amount
			} else {
				phuongOut += entry.Amount
			}
		}
		var loanOut, loanIn, loanInterest, sharedOut, sharedIn float64
		for _, l := range d.Receivables {
			if l.Date > today {
				continue
			}
			if l.Origin != "opening" && l.CardID == "" && len(l.Date) >= 7 && l.Date[:7] == month {
				if l.BillID != "" {
					sharedOut += l.Amount
				} else {
					loanOut += l.Amount
				}
			}
			for _, p := range l.Receipts {
				if p.Date <= today && len(p.Date) >= 7 && p.Date[:7] == month {
					if l.BillID != "" {
						sharedIn += p.Amount
					} else {
						loanIn += p.Amount
					}
					loanInterest += p.Interest
					income += p.Interest
				}
			}
		}
		var borrowedPrincipal float64
		for _, debt := range d.Debts {
			if debt.Origin == "new_cash" && debt.CreatedAt >= month+"-01" && debt.CreatedAt <= today {
				borrowedPrincipal += debt.Original
			}
		}
		movement := finance.CashMovement(d, month+"-01", today)
		var investmentIn, investmentOut, investmentResult int64
		for _, e := range d.Investments {
			if e.Date >= month+"-01" && e.Date <= today {
				investmentIn += max(0, e.Cash())
				investmentOut += max(0, -e.Cash())
			}
		}
		for _, p := range d.Positions(today) {
			investmentResult += p.Profit
		}
		for _, p := range d.Positions(month + "-00") {
			investmentResult -= p.Profit
		}
		room := calculateRoom(d, now)
		return map[string]any{
			"cashBalanceRecorded": finance.CurrentCash(d, today), "cashOpening": d.CashOpening, "monthBorrowedCash": movement.Borrowed,
			"monthBorrowedPrincipal": borrowedPrincipal, "monthDisbursementDifference": borrowedPrincipal - movement.Borrowed,
			"monthSharedAdvancedCash": sharedOut, "monthSharedReimbursed": sharedIn,
			"receivableBalance": receivable, "monthLoanDisbursed": loanOut + sharedOut, "monthLoanRepaid": loanIn + sharedIn, "monthLentCash": loanOut, "monthPrincipalCollected": loanIn, "monthLoanInterestReceived": loanInterest,
			"currency": "VND", "asOf": today, "debtBalance": loans + cards,
			"calendarRemainingPayable": room.Due, "priorUnpaidCashPlans": room.Carry, "incompleteObligations": room.Incomplete,
			"monthlyDebtMinimum": minTotal, "monthIncomeRecorded": income,
			"cardCostsPaidThisMonth":          cardCosts,
			"monthlyCardBankMinimumRemaining": cardBankMinimumRemaining, "monthlyCardPlannedCash": cardPlannedCash, "missingStatementCount": missingStatementCount,
			"monthRefundsReceived": refunds, "monthExpenseRecorded": expense, "monthDebtPaid": principalPaid + costs.Total, "monthFinancingCosts": costs, "monthPrincipalPaid": principalPaid,
			"phuongCashReceived": phuongIn, "phuongCashPaid": phuongOut,
			"monthInvestmentIn": investmentIn, "monthInvestmentOut": investmentOut, "monthInvestmentResult": investmentResult, "monthNetRecorded": movement.Net, "monthCardSpendingNet": cardSpend, "monthIncomeLessSpending": income - expense,
			"note": "Cash balance is null until a user-confirmed start-of-day cash snapshot exists; calculated balance is not bank-verified.",
		}
	}
	if tool == "suggest_spending_budget" {
		room := spendingRoom(d, now)
		phuong := monthlyPhuongCommitment(d, now)
		beforeGoals := room.monthBeforeGoals(d.Preferences, debtPlan, phuong)
		afterGoals := beforeGoals - room.GoalPlan
		p := d.Preferences
		incomeKnown := p.PlanConfigured || p.MonthlyIncome > 0
		livingKnown := p.PlanConfigured || p.Essentials > 0
		reserveKnown := p.PlanConfigured || p.Reserve > 0
		question := ""
		switch {
		case !incomeKnown:
			question = planIncome
		case !livingKnown:
			question = planLiving
		case !reserveKnown:
			question = planReserve
		default:
			question = planUnlisted
		}
		result := map[string]any{
			"configuredIncome": incomeKnown, "configuredEssentials": livingKnown, "configuredReserve": reserveKnown, "monthlyPlanQuestion": question,
			"currency": "VND", "asOf": today, "monthlyIncomeAssumed": d.Preferences.MonthlyIncome, "cashRoom": room, "extraDebtRoom": extraDebtRoom(room, livingKnown && reserveKnown), "debtStrategy": d.Preferences.Strategy,
			"essentialsAssumed":   d.Preferences.Essentials,
			"reserveAssumed":      d.Preferences.Reserve,
			"minimumDebtPayments": minTotal, "monthlyDebtAllocation": debtPlan,
			"cardCostsPaidThisMonth":          cardCosts,
			"monthlyCardBankMinimumRemaining": cardBankMinimumRemaining, "monthlyCardPlannedCash": cardPlannedCash, "missingStatementCount": missingStatementCount,
			"phuongCommitmentThisMonth":      phuong,
			"unpaidCashPlansThroughMonthEnd": room.unpaidBills, "paidBillsThisMonth": room.PaidBills, "savingsNeededThroughMonthEnd": room.GoalPlan,
			"discretionaryMonthlyBudget":      max(0, afterGoals),
			"monthlyNetAfterSpendingAndGoals": room.monthAfterSpending(afterGoals, p.Essentials),
			"monthlyShortfallIncludingGoals":  max(0, -afterGoals),
			"minimumPaymentShortfall":         max(0, -beforeGoals),
			"warning":                         "Estimates depend on manually entered data. A minimum credit-card payment may be less than the full statement balance.",
		}
		if p.ReservePercent > 0 {
			result["reservePercent"] = p.ReservePercent
		}
		return result
	}
	upcoming := paymentSchedule(d, now, false)
	return map[string]any{
		"asOf": today, "currency": "VND", "deadlines": upcoming,
		"note": "Recurring dates are estimates. Card statements use recorded payments, not bank-verified credits. card_bank_minimum_check and installment_reconciliation are non-additive verification markers, not confirmed payments or planned cash; after principal reaches zero, confirm whether remaining scheduled interest and fees still apply.", "missingStatementCount": missingStatementCount,
	}
}

func projectsPrincipal(v finance.Debt) bool {
	return v.InterestFree && v.FixedPlan == nil && len(v.Installments) == 0 && v.Kind != "card" && v.Balance > 0 && v.Minimum > 0
}

// A quoted statement amount can include fees; an estimated principal target cannot.
func principalOnlyPeriod(v finance.Debt, period string) bool {
	return projectsPrincipal(v) && (v.Statement == nil || !strings.HasPrefix(v.Statement.NextDueDate, period))
}

func nextMonthPayments(d finance.Data, now time.Time) map[string]any {
	now = now.In(spendZone)
	start := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, spendZone)
	month := start.Format("2006-01")
	d = paymentsThrough(d, now.Format(time.DateOnly))
	rows := scheduleAsOf(d, start, true, now.Format(time.DateOnly))
	due := rows[:0]
	for _, r := range rows {
		if strings.HasPrefix(r.Date, month) {
			due = append(due, r)
		}
	}
	missing := 0
	for _, v := range d.Debts {
		if v.Kind == "card" && v.Balance > 0 {
			if _, ok := finance.CardStatementFor(v, month); !ok {
				missing++
			}
		}
	}
	return map[string]any{"asOf": now.Format(time.DateOnly), "currency": "VND", "calendarMonth": month, "deadlines": due, "missingStatementCount": missing, "plannedOutflow": upcomingOutflows(due)[month], "assumesInterestFreePaymentsOnTime": slices.ContainsFunc(d.Debts, projectsPrincipal), "note": "Estimates only. Assumes scheduled interest-free principal payments are made on time. Exclude receivables, rollover markers and verification markers from planned outflow; confirm whether installment interest and fees still apply after principal reaches zero."}
}

// The calendar includes unpaid items earlier this month. Upcoming queries
// instead start today and can span the next calendar month.
func paymentSchedule(d finance.Data, now time.Time, calendar bool) []mcpDeadline {
	cutoff := now.Format(time.DateOnly)
	return scheduleAsOf(paymentsThrough(d, cutoff), now, calendar, cutoff)
}

// Keep future start dates for projected schedules, not today's debt queries.
func currentDebts(d finance.Data, cutoff string) finance.Data {
	d = paymentsThrough(d, cutoff)
	future := func(v finance.Debt) bool { return v.CreatedAt > cutoff }
	if slices.ContainsFunc(d.Debts, future) {
		d.Debts = slices.DeleteFunc(slices.Clone(d.Debts), future)
	}
	return d
}

// The bank statement remains immutable. Show the current date for that
// period to agents without presenting it as a new statement or payment.
type statementView struct {
	AsOf         string  `json:"asOf"`
	PaidPeriods  int     `json:"paidPeriods"`
	TotalPeriods int     `json:"totalPeriods"`
	NextDueDate  string  `json:"nextDueDate"`
	NextAmount   float64 `json:"nextAmount"`
	OriginalDate string  `json:"originalNextDueDate,omitempty"`
}

func installmentStatement(v finance.Debt) *statementView {
	if v.Statement == nil {
		return nil
	}
	r := v.Statement
	view := statementView{AsOf: r.AsOf, PaidPeriods: r.PaidPeriods, TotalPeriods: r.TotalPeriods, NextDueDate: r.NextDueDate, NextAmount: r.NextAmount}
	month, err := time.Parse(time.DateOnly, view.NextDueDate)
	if err == nil {
		if effective := finance.DueInMonth(month, v.DueDayForMonth(month)); effective != view.NextDueDate {
			view.OriginalDate, view.NextDueDate = view.NextDueDate, effective
		}
	}
	return &view
}

func withStatements(d finance.Data, cutoff string) finance.Data {
	if len(d.DebtReconciliations) == 0 {
		return d
	}
	latest := d.InstallmentStatements(cutoff)
	paid := map[string]finance.PriorPaid{}
	for _, payment := range d.Payments {
		if r := latest[payment.DebtID]; r != nil && payment.Date <= r.AsOf {
			sum := paid[payment.DebtID]
			sum.Add(payment)
			paid[payment.DebtID] = sum
		}
	}
	d.Debts = slices.Clone(d.Debts)
	for i := range d.Debts {
		d.Debts[i].AtStatement = paid[d.Debts[i].ID]
		d.Debts[i].Statement = latest[d.Debts[i].ID]
	}
	return d
}

// Reverse future cash and card activity once. A payment made early for a
// later period still counts on the date the money moved.
func paymentsThrough(d finance.Data, cutoff string) finance.Data {
	d = withStatements(d, cutoff)
	adjust := futureAdjustments(d, cutoff)
	if len(adjust) == 0 {
		return d
	}
	d.Payments = slices.DeleteFunc(slices.Clone(d.Payments), func(p finance.Payment) bool { return p.Date > cutoff })
	d.DebtReconciliations = slices.DeleteFunc(slices.Clone(d.DebtReconciliations), func(r finance.DebtReconciliation) bool { return r.AsOf > cutoff })
	d.Transactions = slices.DeleteFunc(slices.Clone(d.Transactions), func(t finance.Transaction) bool { return t.CardID != "" && t.Date > cutoff })
	d.Receivables = slices.DeleteFunc(slices.Clone(d.Receivables), func(l finance.Receivable) bool { return l.CardID != "" && l.Date > cutoff })
	d.Debts = slices.Clone(d.Debts)
	for i, v := range d.Debts {
		d.Debts[i].Balance += adjust[v.ID]
	}
	return d
}

func scheduleAsOf(d finance.Data, now time.Time, calendar bool, cutoff string) []mcpDeadline {
	upcoming := make([]mcpDeadline, 0)
	start := now.Format(time.DateOnly)
	end := now.AddDate(0, 0, 30).Format("2006-01-02")
	if calendar {
		start = now.Format("2006-01") + "-01"
		end = time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}
	debtNames := map[string]string{}
	for _, v := range d.Debts {
		debtNames[v.ID] = v.Name
	}
	for _, l := range d.Receivables {
		left := loanProgress(l, cutoff).Remaining
		if left > 0 && l.DueDate != "" && l.DueDate <= end {
			upcoming = append(upcoming, mcpDeadline{Name: l.Borrower, Date: l.DueDate, Amount: left, Kind: "loan_receivable"})
		}
	}
	for _, plan := range d.CashPlans {
		if plan.Status != "planned" || plan.DueDate < start || plan.DueDate > end {
			continue
		}
		kind := "scheduled_payable"
		if plan.Direction == "in" {
			kind = "scheduled_receivable"
		}
		upcoming = append(upcoming, mcpDeadline{Name: plan.Title, Date: plan.DueDate, Amount: plan.Amount, Kind: kind})
	}
	for _, v := range d.Rollovers {
		if v.Status == "planned" && v.DueDate <= end {
			structured := false
			for _, debt := range d.Debts {
				if debt.ID == v.DebtID && v.Kind == "card" && len(v.DueDate) >= 7 {
					_, structured = finance.CardStatementFor(debt, v.DueDate[:7])
					break
				}
			}
			if structured {
				continue
			}
			name := debtNames[v.DebtID]
			if name == "" {
				name = "Khoản nợ"
			}
			upcoming = append(upcoming, mcpDeadline{Name: "Đáo hạn: " + name, Date: v.DueDate, Amount: v.Amount, Kind: "rollover"})
		}
	}
	entries := phuongThrough(d.PhuongEntries, cutoff)
	for _, g := range d.PhuongGroups {
		if g.Status != "active" {
			continue
		}
		for round := 1; round <= g.Rounds; round++ {
			day, err := phuongDate(g, round, now.Location())
			if err != nil {
				break
			}
			date := day.Format("2006-01-02")
			if date > end {
				break
			}
			if date < start {
				continue
			}
			projection := phuongProjectRound(g, entries, round)
			if projection.ExpectedOut > 0 {
				upcoming = append(upcoming, mcpDeadline{Name: g.Name, Date: date, Amount: projection.ExpectedOut, Kind: "phuong_contribution"})
			}
			for _, p := range projection.Payouts {
				if p.ExpectedNet != nil {
					upcoming = append(upcoming, mcpDeadline{Name: g.Name, Date: date, Amount: *p.ExpectedNet, Kind: "phuong_payout_expected"})
				}
			}
		}
	}
	type paymentKey struct{ debt, period string }
	paid := make(map[paymentKey]float64)
	paidInterest := make(map[paymentKey]float64)
	paidPrincipal := make(map[paymentKey]float64)
	for _, p := range d.Payments {
		period := p.Period
		if period == "" && len(p.Date) >= 7 {
			period = p.Date[:7]
		}
		key := paymentKey{p.DebtID, period}
		paid[key] += p.Principal + p.Interest + p.Fee
		paidInterest[key] += p.Interest
		paidPrincipal[key] += p.Principal
	}
	// Anchoring on day 1 prevents Go AddDate from skipping February/short months.
	anchor, _ := time.ParseInLocation(time.DateOnly, cutoff[:7]+"-01", now.Location())
	for _, v := range d.Debts {
		if v.Kind == "card" && len(v.CardStatements) > 0 {
			for _, row := range v.CardStatements {
				if row.DueDate > end || (calendar && row.DueDate < start) {
					continue
				}
				left := finance.CardMinimumRemaining(v, row, d.Payments, cutoff)
				if row.Method == "rollover" {
					if fee := finance.CardRolloverFeeRemaining(v, row, d.Payments, cutoff); fee > 0 {
						upcoming = append(upcoming, mcpDeadline{Name: "Phí đáo: " + v.Name, Date: row.DueDate, Amount: fee, Kind: "card_rollover_fee"})
					}
					if left > 0 {
						upcoming = append(upcoming, mcpDeadline{Name: "Đối soát ngân hàng (không cộng tiền chi dự kiến): " + v.Name, Date: row.DueDate, Amount: left, Kind: "card_bank_minimum_check"})
					}
				} else if left > 0 {
					upcoming = append(upcoming, mcpDeadline{Name: v.Name, Date: row.DueDate, Amount: left, Kind: "card_minimum"})
				}
			}
			continue
		}
		if len(v.Installments) > 0 {
			for _, row := range v.Installments {
				if row.Date > end || (calendar && row.Date < start) {
					continue
				}
				if v.Balance <= 0 {
					left := finance.InstallmentRemainingParts(v, row, d.Payments)
					if left.Interest+left.Fee > 0 {
						upcoming = append(upcoming, mcpDeadline{Name: "Đối soát lãi, phí theo lịch: " + v.Name, Date: row.Date, Amount: left.Interest + left.Fee, Kind: "installment_reconciliation"})
					}
					continue
				}
				left := finance.InstallmentRemaining(v, row, d.Payments)
				if left > 0 {
					upcoming = append(upcoming, mcpDeadline{Name: v.Name, Date: row.Date, Amount: left, Kind: "contractual_installment"})
				}
			}
			continue
		}
		if v.Balance <= 0 {
			continue
		}
		// Only explicitly interest-free payments can be projected entirely as principal.
		project := projectsPrincipal(v)
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		if project && anchor.Before(first) {
			first = anchor
		}
		for ; v.Balance > 0; first = first.AddDate(0, 1, 0) {
			if first.Format("2006-01-02") > end {
				break
			}
			date := finance.DueInMonth(first, v.DueDayForMonth(first))
			key := paymentKey{v.ID, date[:7]}
			minimum := v.MonthlyDue(first, paidPrincipal[key])
			if v.RepaymentType == "interest_only" {
				minimum -= paidInterest[key]
			} else if principalOnlyPeriod(v, key.period) {
				minimum -= paidPrincipal[key]
			} else {
				minimum -= paid[key]
			}
			interest := v.InterestExpected - paidInterest[key]
			if minimum <= 0 && v.InterestDueDay > 0 {
				date = finance.DueInMonth(first, v.InterestDueDay)
				minimum = interest
			}
			if minimum <= 0 || date > end || date < v.CreatedAt {
				continue
			}
			if date >= start {
				upcoming = append(upcoming, mcpDeadline{Name: v.Name, Date: date, Amount: minimum, Kind: "recurring_estimate"})
			}
			if project && (calendar || date >= start) {
				v.Balance -= minimum
			}
		}
	}
	sort.SliceStable(upcoming, func(i, j int) bool { return upcoming[i].Date < upcoming[j].Date })
	return upcoming
}
