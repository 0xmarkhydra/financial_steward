package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

func mcpToolResult(out any, failed bool) any {
	b, _ := json.Marshal(out)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(b)}}, "isError": failed}
}
func mcpExtraTools() []any {
	str := map[string]any{"type": "string"}
	date := map[string]any{"type": "string", "format": "date", "description": "YYYY-MM-DD; omit actual transaction dates only for today in Vietnam"}
	money := map[string]any{"type": "integer", "minimum": 0, "maximum": 9000000000000000, "description": "Whole VND"}
	integer := map[string]any{"type": "integer"}
	enum := func(values ...string) any { return map[string]any{"type": "string", "enum": values} }
	var tools []any
	add := func(name, description string, props map[string]any, required []string, write bool) {
		if name == "correct_transaction" || name == "void_financial_record" || name == "remove_duplicate_debt" || name == "manage_savings_goal" || name == "manage_investment" {
			props["previewRevision"], props["previewToken"] = integer, str
			description += " For corrections or deletions: first call with confirmed=false, show preview and wait for user confirmation. Repeat with confirmed=true, same requestKey and arguments, adding returned previewRevision and previewToken. If the book changes, preview again."
		}
		switch name {
		case "record_shared_expense", "record_transaction", "record_refund", "record_debt_payment", "record_debt", "record_phuong_entry", "record_loan_given", "record_loan_repayment", "settle_cash_plan", "correct_transaction", "set_wallet_balance":
			props["wallet"] = map[string]any{"type": "string", "description": "Explicit user-provided wallet or bank nickname only, no account numbers. For debt only for new_cash. Omit if unknown."}
		}
		if name == "record_transaction" || name == "record_transactions" || name == "record_shared_expense" || name == "record_card_purchase" {
			description += " Use list_financial_records kind=category defaults or configured personal paths. Never invent a category from transaction text. Ask if no suitable group exists."
		}
		if name == "record_transaction" || name == "record_transactions" {
			description += " Only tag expenses with need or trigger when explicitly stated by the user for that item. Never infer from category, merchant or document. Omit unknown tags."
		}
		if name == "record_transaction" || name == "record_card_purchase" {
			props["originalCurrency"] = str
			props["originalAmount"] = str
			description += " For a settled foreign purchase or income use amount only for actual bank-settled VND, with originalCurrency (uppercase code) and originalAmount (positive decimal string, dot separator). Never use an estimated rate to post."
		}
		if name == "record_debt" || name == "update_debt" {
			props["firstDueDate"] = map[string]any{"type": "string", "format": "date", "description": "Explicit first remaining monthly due date, only for a complete fixed installment plan. Omit if unknown."}
		}
		if name == "update_debt" {
			props["firstDueDate"] = map[string]any{"type": "string", "format": "date", "description": "First date under the changed schedule if supplied by the lender, or first date of a complete fixed plan."}
			description += " Installment dueDay alone applies from the first future cycle where neither old nor new date has arrived. Use firstDueDate when specified. Report effective month from dueDayHistory. Only regular monthly contractual rows can be shifted."
		}
		if name == "record_debt" || name == "update_debt" || name == "estimate_installment_interest" {
			props["remainingPayments"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 600, "description": "Remaining MONTHLY installments including the final one, not original term. First payment in one month."}
			props["fixedPayment"] = map[string]any{"type": "integer", "minimum": 1, "description": "Confirmed fixed total VND per period, not merely the minimum"}
			props["lastPayment"] = money
			props["includedFees"] = map[string]any{"type": "integer", "minimum": 0, "description": "Sum of all remaining fees and insurance included in payments; zero only if explicitly none"}
		}
		if name == "record_debt" || name == "update_debt" {
			props["includedPeriodicFee"] = map[string]any{"type": "integer", "minimum": 1, "description": "Flat VND fee included in EACH payment including the last, instead of includedFees. Only after confirming inclusion. If paid on top, add it to fixedPayment, minimum and lastPayment before saving."}
		}
		if name == "estimate_installment_interest" {
			props["trialIncome"], props["trialEssentials"], props["trialReserve"] = money, money, money
			props["compareMonthlyBudget"] = map[string]any{"type": "boolean", "description": "Only for a NEW proposed loan when the user asks if installments fit their budget. Compare one payment against the current month plan, not a future forecast or cash balance. Never use for existing debt. Optional trialIncome, trialEssentials (outside bills) and trialReserve replace only explicitly supplied monthly VND amounts for this comparison; repeat prior assumptions on follow-up."}
			props["downPayment"] = map[string]any{"type": "integer", "minimum": 0, "maximum": 9e15, "description": "New purchase only: upfront principal in VND, excluded from amount. Pass zero only if explicitly none."}
			props["upfrontFee"] = map[string]any{"type": "integer", "minimum": 0, "maximum": 9e15, "description": "New purchase only: one-time finance fee paid separately at purchase, never financed or included in installments. Pass zero only if explicitly none."}
			props["periodicFee"] = map[string]any{"type": "integer", "minimum": 1, "description": "Flat fee in VND for EACH month including the last. Use instead of includedFees."}
			props["feeIncluded"] = map[string]any{"type": "boolean", "description": "Only with periodicFee: true if included in quoted payments, false if paid on top. Omit if unknown; ask the user."}
		}
		if write {
			props["requestKey"] = map[string]any{"type": "string", "minLength": 8, "maxLength": 100, "description": "Unique operation key; reuse EXACTLY on retry"}
			required = append(required, "requestKey")
		}
		tools = append(tools, map[string]any{"name": name, "description": description, "inputSchema": map[string]any{"type": "object", "properties": props, "required": required, "additionalProperties": false}, "annotations": map[string]any{"readOnlyHint": !write, "destructiveHint": name == "manage_category" || name == "manage_savings_goal" || name == "void_financial_record" || name == "correct_transaction" || name == "remove_duplicate_debt", "idempotentHint": true, "openWorldHint": false}})
	}
	add("list_financial_records", "List recorded data. Use card_costs or loan_costs for actual financing costs by product including closed accounts. Optional query matches name or lender; fromDate/toDate inclusive on payment date. Rollover fees are already in feesPaid. For debt or receivable the only optional filter is query (short name of lender, debt or borrower, accent-insensitive). Never filter these by payment amount or date. Use kind=category for defaults (standard expense, income and debt groups), personal (configured categories) and records (historical labels including archived and unused). List defaults and personal, not historical descriptions. Requires expanded consent. For receivable, use principalRemaining, principalReceived and interestReceived as of asOf. For debt, principalPaidRecorded is principal from recorded payments only. nonCashPrincipalReduction is a signed statement adjustment (positive reduces debt), never a payment, interest or fee. For debt, use annualRateLabel and plannedTotalRemaining (includes principal, interest and fees, not early payoff); absent remaining values are unknown. If requiresReconciliation, ask about payoff or a revised schedule before quoting totals. Only canReplaceExpiredPlan permits update_debt with replaceExpiredPlan=true. For kind=cash_plan, optionally filter by query (part of title, accent-insensitive), amount (exact scheduled amount, not a partial payment), inclusive fromDate/toDate on due date, direction (expense for out, income for in). Check status and ask if several plans match. For kind=transaction only: use filters to search ALL stored transactions, newest date first. query matches category hierarchy, card or shared bill borrower (accent-insensitive); wallet exact; amount exact VND (also gross shared bill); fromDate/toDate inclusive. Totals cover all matched personal transactions across pages. billTotal includes billShares. alreadyRefunded is lifetime refunded principal on an expense, omitted if zero. Repeat filters with afterId=nextAfterId to page. No filters returns only last 100 stored transactions. Use returned IDs for later writes.", map[string]any{
		"kind":     enum("investment", "wallet", "debt", "card_costs", "loan_costs", "receivable", "transfer", "transaction", "cash_plan", "phuong_group", "rollover", "payment", "phuong_entry", "preferences", "budget", "category"),
		"fromDate": date, "toDate": date, "query": str, "wallet": str, "amount": money, "direction": enum("expense", "income", "refund"), "afterId": str,
		"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 25},
	}, []string{"kind"}, false)
	add("record_transfer", "Log an already completed transfer between the user’s own accounts (including cash withdrawal). No actual bank operation. amount is principal excluding fee; fee is extra paid from source. Ask if either account or ownership is unclear. Never use for paying another person.", map[string]any{"from": str, "to": str, "amount": money, "fee": money, "date": date}, []string{"from", "to", "amount"}, true)
	add("record_refund", "Record an actual partial or full expense refund. Resolve the original expense transactionId. amount is the amount received back. Never record as income.", map[string]any{"transactionId": str, "amount": money, "date": date}, []string{"transactionId", "amount"}, true)
	add("record_card_purchase", "Actual credit card purchase only. Look up the existing card debt ID first. Counts as spending and increases card debt, never cash. Not debit, cash advance, card statement or repayment.", map[string]any{"debtId": str, "amount": money, "category": str, "date": date, "note": str}, []string{"debtId", "amount", "category"}, true)
	need := enum("essential", "flexible")
	trigger := enum("planned", "impulse", "promotion", "emotion", "social")
	add("record_transactions", "Record 2–12 explicitly requested actual VND cash or bank income/expenses as one atomic batch. Preserve full category paths, dates and separate purchases even at equal prices. Ask for missing details. No refunds, credit cards, internal transfers or planned purchases. Retry with the same requestKey.", map[string]any{
		"items": map[string]any{"type": "array", "minItems": 2, "maxItems": 12, "items": map[string]any{
			"type": "object", "additionalProperties": false, "required": []string{"type", "amount", "category", "date"},
			"properties": map[string]any{"type": enum("income", "expense"), "amount": map[string]any{"type": "integer", "minimum": 1, "maximum": 9000000000000000}, "category": str, "wallet": str, "note": str, "need": need, "trigger": trigger, "date": map[string]any{"type": "string", "format": "date"}},
		}},
	}, []string{"items"}, true)
	add("record_transaction", "Use existing category paths such as Ăn uống > Ăn tiệm. Never assume a drink was bought outside. Omit wallet if not named: today’s entries use the configured default wallet if any. Record cash or debit income or expense only; never credit card purchases; never use for internal transfers, refunds or loan principal. No bank transfer.", map[string]any{"type": enum("income", "expense"), "amount": money, "category": str, "date": date, "note": str, "need": need, "trigger": trigger}, []string{"type", "amount", "category"}, true)
	add("manage_investment", "Actual investment cash only. Use same name for top-ups. invest: money out. recover: net received, principal first, no need for cost basis. interest: only explicitly identified gain included in amount (dividend: interest=amount). fee: separately paid only. close: explicit final sale, amount=0 if already recovered. opening: prior capital without cash movement. To reclassify an existing transaction pass its transactionId instead of amount after explicit request. undo: reverse latest named entry.", map[string]any{"operation": enum("invest", "recover", "fee", "close", "opening", "undo"), "name": str, "date": date, "wallet": str, "amount": money, "interest": money, "transactionId": str, "note": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"operation", "name"}, true)
	add("record_shared_expense", "One bill already paid in full by the user. For explicit credit card only, look up the card debtId and omit wallet. For cash/debit omit debtId. amount is gross; shares only lists others who owe reimbursement. For explicit equal split including user set equal=true and supply names only. Otherwise personalAmount and each other person's amount are required. Ask if payer, names or allocation unclear. Never also post a gross expense or loans.", map[string]any{
		"debtId": str, "amount": money, "category": str, "date": date, "personalAmount": money, "equal": map[string]any{"type": "boolean"},
		"shares": map[string]any{"type": "array", "minItems": 1, "maxItems": 12, "items": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"name": str, "amount": money}, "required": []string{"name"}}},
	}, []string{"amount", "category", "shares"}, true)
	add("record_loan_given", "Record actual lending with its date. For pre-existing outstanding money without a known disbursement use origin=opening, amount still owed, omit date and wallet (no cash flow). Never record a promise as payment. Omit unknown due date.", map[string]any{"origin": map[string]any{"type": "string", "enum": []string{"opening"}}, "borrower": str, "amount": money, "date": date, "dueDate": date, "note": str}, []string{"borrower", "amount"}, true)
	add("record_loan_repayment", "Record one repayment. amount is principal only (0 for interest only); interest is income, never record it separately. Ask for the split if unclear. Resolve loan ID first.", map[string]any{"loanId": str, "interest": money, "amount": money, "date": date}, []string{"loanId", "amount"}, true)
	add("estimate_installment_interest", "Calculate remaining interest and estimated nominal annual rate for monthly installments only from current principal (amount), fixed periodic payment, remaining count and total or flat monthly fees. For a full-term quote use initial principal and full monthly term without asking for confirmation. For a flat monthly fee pass quoted payments unchanged and periodicFee, never includedFees. No write. Omit unknown fields. Only omit lastPayment when the last installment is the same.", map[string]any{"amount": money}, []string{"amount"}, false)
	add("record_debt", "Explicitly interest-free: interestExpected=0. For pay-when-able use repaymentType=flexible and omit dueDay. Ask about missing interest unless the user asks to save without it. Never infer zero from missing interest. For fixed monthly interest only use interestExpected (VND) and dueDay, never infer APR. Record a debt owed by the user. Legacy/opening debts create no cash. For a new cash loan explicitly provide origin=new_cash, actual disbursement date and cashReceived; loan cash is never income.", map[string]any{"name": str, "lender": str, "kind": enum("bank", "card", "personal", "installment", "other"), "amount": money, "minimum": money, "dueDate": date, "minimumDue": money, "interestExpected": money, "apr": map[string]any{"type": "number", "minimum": 0, "maximum": 1000}, "dueDay": integer, "date": date, "note": str, "origin": enum("opening_spent", "opening_remaining", "new_cash", "non_cash"), "cashReceived": money, "repaymentType": enum("interest_only", "installment", "flexible")}, []string{"name", "amount", "kind"}, true)
	add("update_debt", "For an installment debt without payments, add fixedPayment, remainingPayments and either includedFees or includedPeriodicFee together; reuse principal. To replace an expired schedule only on explicit request, also pass replaceExpiredPlan=true and firstDueDate. Prior payments are preserved; the first new period must follow all recorded payment periods. Use remaining balance, not original principal. Never replace an active schedule. apr is the explicit contractual annual percentage, never an estimate. Explicitly interest-free: interestExpected=0. For pay-when-able use repaymentType=flexible and omit dueDay. Never infer zero from missing interest. For fixed monthly interest only supply interestExpected (VND) and dueDay together. Update confirmed name, lender, classification or repayment metadata of an existing debt by ID. Preserves original principal, balance, cash disbursement, date, and payment history. Never creates a new debt or payment. Origin changes only between non-cash origins; new cash disbursements cannot be reclassified here. Supply only confirmed fields.", map[string]any{"debtId": str, "replaceExpiredPlan": map[string]any{"type": "boolean"}, "apr": map[string]any{"type": "number", "exclusiveMinimum": 0, "maximum": 1000}, "interestExpected": money, "dueDay": integer, "name": str, "lender": str, "origin": enum("opening_spent", "opening_remaining", "non_cash"), "repaymentType": enum("interest_only", "installment", "flexible"), "note": str, "reason": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"debtId", "reason", "confirmed"}, true)
	add("reconcile_debt_balance", "Reconcile confirmed current principal, today in Vietnam. No cash movement. For recurring estimates optionally provide paidPeriods, totalPeriods, nextDueDate (earliest outstanding installment), nextAmount (that period only) together, and dueDay if changed. Only when statement confirms no earlier arrears. Never infer progress from principal. For fixed or detailed monthly contracts require all progress fields, matching existing term and next payment; do not replace the contract. Reuse requestKey on retry.", map[string]any{"debtId": str, "asOf": date, "balance": money, "source": str, "paidPeriods": money, "totalPeriods": integer, "nextDueDate": date, "nextAmount": money, "dueDay": integer, "confirmed": map[string]any{"type": "boolean"}}, []string{"debtId", "asOf", "balance", "source", "confirmed"}, true)
	add("set_card_statement", "Save confirmed card statement and chosen method for one due month. No cash movement; does not change live principal. For rollover, supply estimated service fee separately; bank minimum remains independently tracked.", map[string]any{"debtId": str, "period": str, "dueDate": date, "overdueDate": date, "statementBalance": money, "minimumDue": money, "method": enum("minimum", "rollover"), "rolloverFee": money}, []string{"debtId", "period", "dueDate", "statementBalance", "minimumDue", "method"}, true)
	add("set_wallet_balance", "Set CURRENT balance of ONE explicitly named wallet or bank. Not income. Does not change total cash. Never infer a wallet or sum wallets.", map[string]any{"amount": money, "date": date}, []string{"wallet", "amount"}, true)
	add("set_cash_opening", "Never use for one wallet or account. Set the user-confirmed total cash, bank and wallet balance at the START of a specified day, before any transactions on that day. Never guess. Replaces the previous snapshot, not an income transaction.", map[string]any{"amount": money, "date": date}, []string{"amount", "date"}, true)
	add("set_debt_installments", "Save exact contractual installments for an existing debt; no cash movement. Fee terms separately verified against the contract.", map[string]any{"debtId": str, "installments": map[string]any{"type": "array", "minItems": 1, "maxItems": 600, "items": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"date": date, "principal": money, "interest": money, "fee": money}, "required": []string{"date", "principal", "interest", "fee"}}}}, []string{"debtId", "installments"}, true)
	add("set_debt_payoff_terms", "Record a percentage of remaining principal as early repayment fee; verified only with contract or lender quote.", map[string]any{"debtId": str, "percent": map[string]any{"type": "number", "minimum": 0, "maximum": 100}, "verified": map[string]any{"type": "boolean"}, "source": str}, []string{"debtId", "percent", "verified", "source"}, true)
	add("estimate_debt_payoff", "Estimate current payoff with explicitly supplied accrued interest and other fees; not a lender quote. Missing amounts remain unknown.", map[string]any{"debtId": str, "accruedInterest": money, "otherFees": money}, []string{"debtId"}, false)
	add("record_debt_payment", "Record only an actual payment on a resolved debt. For paid card rollover service fees pass cardMethod=rollover, fee and the statement period (defaults to payment month). No principal or interest. Do not also create a transaction. Pass totalPaid when the user reports a total, plus only known principal, interest and fee. Never put the total in principal, invent zeros or split using estimated APR. Without totalPaid provide all three components. With totalPaid and fee plus principal or interest the other is calculated. period is YYYY-MM of the installment, date is the actual cash date.", map[string]any{"debtId": str, "totalPaid": money, "principal": money, "interest": money, "fee": money, "date": date, "period": str, "note": str, "cardMethod": enum("minimum", "rollover")}, []string{"debtId"}, true)
	add("create_cash_plan", "Schedule expected income or expense, never actual cash. For recurring payments require frequency and occurrences including the first dueDate. Ask for missing count, never assume one. Each period has a separate plan ID.", map[string]any{"frequency": enum("daily", "weekly", "monthly", "yearly"), "occurrences": map[string]any{"type": "integer", "minimum": 2, "maximum": 120}, "title": str, "direction": enum("in", "out"), "amount": money, "dueDate": date, "note": str}, []string{"title", "direction", "amount", "dueDate"}, true)
	add("manage_savings_goal", "Reserve existing cash without a transfer, expense or income. Use exact goal name. create: target total VND, optional dueDate and amount already set aside only if explicit. add/withdraw: amount is the positive change only. edit: change target or dueDate. delete: ask first, require confirmed=true. Never treat monthly intentions as actual savings.", map[string]any{"name": str, "operation": enum("create", "add", "withdraw", "edit", "delete"), "target": money, "amount": money, "dueDate": date, "confirmed": map[string]any{"type": "boolean"}}, []string{"operation", "name"}, true)
	add("edit_category", "Rename or move a category. Use full paths for name and newName. Include descendants only if explicitly requested with includeChildren=true. First call confirmed=false; show preview and wait for confirmation, then repeat with confirmed=true, same requestKey, previewToken and previewRevision.", map[string]any{"kind": enum("income", "expense"), "name": str, "newName": str, "includeChildren": map[string]any{"type": "boolean"}, "confirmed": map[string]any{"type": "boolean"}, "previewToken": str, "previewRevision": integer}, []string{"kind", "name", "newName", "confirmed"}, true)
	add("create_category", "Create an income or expense category without a transaction. Supply the full path in name, e.g. Đi lại > Taxi/thuê xe > Đi công tác. Preview with confirmed=false. Show it and wait for confirmation, then repeat with confirmed=true, the same requestKey, previewToken and previewRevision.", map[string]any{"kind": enum("income", "expense"), "name": str, "confirmed": map[string]any{"type": "boolean"}, "previewToken": str, "previewRevision": integer}, []string{"kind", "name", "confirmed"}, true)
	add("manage_category", "Create or change one exact income or expense category, including linked refunds. For create put the new full path in fromCategory only, without a transaction. No implicit descendants. Use rename_branch only to explicitly move an entire custom subtree. First call with confirmed=false for preview. Show it and wait for explicit confirmation, then repeat with confirmed=true and both previewRevision and previewToken from the response, reusing requestKey. Rename requires unused target; merge requires existing target. Archive prevents new entries but preserves history.", map[string]any{"operation": enum("create", "rename", "rename_branch", "merge", "archive", "restore"), "kind": enum("expense", "income"), "fromCategory": str, "toCategory": str, "confirmed": map[string]any{"type": "boolean"}, "previewRevision": integer, "previewToken": str}, []string{"operation", "kind", "fromCategory", "confirmed"}, true)
	add("set_budget", "Set daily, weekly or monthly spending caps on explicit request only. period is day, week (Monday to Sunday) or month (default) and applies to every row, so use one call per period. Never convert a weekly or daily amount into a monthly one. For one use category and amount. For 2–12 use only budgets with every requested category and amount, never split into separate calls. Ask about missing values or ambiguous parent vs child scope before submitting any cap. Preserve clear items and submit the complete batch after clarification. Never infer rent from a generic home label.", map[string]any{
		"category": str, "amount": money, "period": enum("day", "week", "month"),
		"budgets": map[string]any{"type": "array", "minItems": 2, "maxItems": 12, "items": map[string]any{
			"type": "object", "additionalProperties": false, "properties": map[string]any{"category": str, "amount": money}, "required": []string{"category", "amount"},
		}},
	}, []string{}, true)
	add("set_phuong_contribution", "Change total VND due per round across ALL shares from round inclusive until the next rate change. No payment or payout. For an existing group after receiving at round N, use round N+1 and the new TOTAL, not the increment. No payout amount needed. Only on explicit correction, never for a one-off payment.", map[string]any{"groupId": str, "round": integer, "amount": money}, []string{"groupId", "round", "amount"}, true)
	add("record_phuong_entry", "Record actual contribution, net payout or fee. For multi-share payout provide shareIndex (1-based), confirmed postPayoutIncrement per future round, and withheldContribution if already deducted. Resolve group ID first.", map[string]any{"groupId": str, "round": integer, "kind": enum("contribution", "payout", "fee"), "amount": money, "date": date, "note": str, "shareIndex": integer, "postPayoutIncrement": money, "withheldContribution": money, "coversRound": map[string]any{"type": "boolean"}}, []string{"groupId", "round", "kind", "amount"}, true)
	add("create_phuong_group", "Record a phuong arrangement. Contribution is per share when shareCount is supplied. Prefer intervalDays for exact day intervals or intervalMonths for calendar months; cycle is the legacy fallback. Never guess rounds or schedule.", map[string]any{"name": str, "organizer": str, "role": enum("member", "organizer"), "contribution": money, "cycle": enum("daily", "weekly", "monthly"), "intervalDays": integer, "intervalMonths": integer, "shareCount": integer, "anchorRound": integer, "monthlyDays": map[string]any{"type": "array", "items": integer, "minItems": 1, "maxItems": 28}, "status": enum("draft", "active"), "startDate": date, "rounds": integer, "payoutRound": integer, "payoutExpected": money, "note": str}, []string{"name", "role", "contribution", "cycle"}, true)
	add("activate_phuong_group", "Complete a draft with confirmed anchor date, anchor round and total rounds. Optional legacyPlanLinks atomically supersede exact matching manual plans before activation. No cash movement.", map[string]any{"groupId": str, "startDate": date, "anchorRound": integer, "rounds": integer, "legacyPlanLinks": map[string]any{"type": "array", "minItems": 1, "maxItems": 520, "items": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"planId": str, "round": integer, "shareIndex": integer}, "required": []string{"planId", "round"}}}}, []string{"groupId", "startDate", "anchorRound", "rounds"}, true)
	add("set_phuong_payout_plan", "Set or replace expected net payout for one share. Never records cash. coversRound means all remaining contribution for this round will be covered, not deducted again. Unknown fields omitted.", map[string]any{"groupId": str, "shareIndex": integer, "round": integer, "expectedNet": money, "expectedIncrement": money, "expectedWithheld": money, "coversRound": map[string]any{"type": "boolean"}}, []string{"groupId", "shareIndex", "round"}, true)
	add("link_phuong_cash_plan", "Supersede a matching manual planned cashflow with the group projection atomically. Exact direction, amount and date must match; no actual money recorded.", map[string]any{"groupId": str, "planId": str, "round": integer, "shareIndex": integer}, []string{"groupId", "planId", "round"}, true)
	add("get_phuong_projection", "Read per-round confirmed obligations and conditional forecast, no real cash movement.", map[string]any{"groupId": str, "round": integer}, []string{"groupId", "round"}, false)
	add("create_rollover", "Schedule a debt maturity/rollover marker, not a payment or refinance action. Resolve debt ID.", map[string]any{"debtId": str, "kind": enum("card", "loan"), "dueDate": date, "amount": money, "fee": money, "funding": enum("own", "bank_transfer", "refinance", "other"), "note": str}, []string{"debtId", "kind", "dueDate", "amount", "funding"}, true)
	add("update_rollover_status", "Mark an existing rollover completed or cancelled, without recording cash or changing debt principal.", map[string]any{"rolloverId": str, "status": enum("completed", "cancelled"), "date": date}, []string{"rolloverId", "status"}, true)
	add("settle_cash_plan", "Record an actual completed receipt/payment once, linked to the cash plan. For a partial receipt/payment use partial=true and remainingDueDate (YYYY-MM-DD) for the unpaid balance. For a smaller final amount set partial=false only when explicitly final; otherwise ask. Not for loan principal, phuong or debt repayments; use their dedicated tools.", map[string]any{"planId": str, "amount": money, "date": date, "category": str, "partial": map[string]any{"type": "boolean"}, "remainingDueDate": date}, []string{"planId", "amount", "category"}, true)
	add("cancel_cash_plan", "Cancel one open plan after confirmation. With following=true cancel this and later open plans of the same series only. No money movement.", map[string]any{"planId": str, "following": map[string]any{"type": "boolean"}, "confirmed": map[string]any{"type": "boolean"}}, []string{"planId", "confirmed"}, true)
	add("set_loan_due_date", "Set the explicitly agreed repayment date for an existing loan.", map[string]any{"loanId": str, "dueDate": date}, []string{"loanId", "dueDate"}, true)
	add("update_financial_preferences", "Update only requested preferences. For a recurring reserve as a whole percentage of planned income use reservePercent (0-100) instead of reserve. A fixed reserve replaces a prior percentage. Changing monthlyIncome alone automatically recalculates percentage reserves. To remember an expense label separately set expenseAlias and expenseGroup; to forget use expenseAlias and forgetAlias=true. Both require explicit user confirmation (confirmed=true). No historical edits. Set defaultWallet (nickname only) or clearDefaultWallet=true ONLY on explicit request, separately from budget changes. Never infer a default from a transaction.", map[string]any{"expenseAlias": str, "expenseGroup": str, "forgetAlias": map[string]any{"type": "boolean"}, "confirmed": map[string]any{"type": "boolean"}, "defaultWallet": str, "clearDefaultWallet": map[string]any{"type": "boolean"}, "monthlyIncome": money, "essentials": money, "reserve": money, "reservePercent": map[string]any{"type": "integer", "minimum": 0, "maximum": 100}, "strategy": enum("avalanche", "snowball")}, []string{}, true)
	add("correct_transaction", "Correct an existing income/expense by ID. For shared bills, amount is only the personal part. Category changes also update linked refunds. Preserve unprovided fields.", map[string]any{"transactionId": str, "amount": money, "category": str, "date": date, "note": str, "reason": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"transactionId", "reason", "confirmed"}, true)
	add("remove_duplicate_debt", "Remove a confirmed duplicate historical debt while preserving the specified existing canonical debt. Both must have matching principal, balance, APR, opening date and due day. Refuses linked payment, rollover, installment or payoff data on the duplicate and any cash disbursement. No actual payment or cash movement. Explicit user confirmation required.", map[string]any{"duplicateDebtId": str, "keepDebtId": str, "reason": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"duplicateDebtId", "keepDebtId", "reason", "confirmed"}, true)
	add("restore_transaction", "Undo only the most recent standalone transaction deletion while the book is unchanged. Use the exact requestKey of the previous void_financial_record as deletionKey, its recordId as transactionId and a NEW requestKey. Only after the user explicitly requests undo. Never recreate by recording a new expense.", map[string]any{"transactionId": str, "deletionKey": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"transactionId", "deletionKey", "confirmed"}, true)
	add("void_financial_record", "Keep the requestKey for restore_transaction if the user asks to undo a transaction deletion. For a split expense use kind=shared_bill and recordId of the personal transaction, only after explicit confirmation to remove the entire bill and every linked receivable. Remove an erroneous standalone transaction, internal transfer including fee, debt payment, loan repayment or phuong entry; requires explicit user confirmation and reason. Restores debt principal where applicable. Does not reverse any real bank transfer.", map[string]any{"kind": enum("transaction", "shared_bill", "transfer", "payment", "loan_receipt", "phuong_entry"), "recordId": str, "reason": str, "confirmed": map[string]any{"type": "boolean"}}, []string{"kind", "recordId", "reason", "confirmed"}, true)
	return tools
}

var extraNames = func() map[string]bool {
	names := map[string]bool{}
	for _, t := range mcpExtraTools() {
		names[t.(map[string]any)["name"].(string)] = true
	}
	return names
}()

func isMCPExtra(name string) bool {
	return extraNames[name]
}

func validateExtra(name string, args map[string]any) error {
	tools := mcpExtraTools()
	if isReminderTool(name) {
		tools = reminderTools()
	}
	for _, t := range tools {
		tool := t.(map[string]any)
		if tool["name"] != name {
			continue
		}
		schema := tool["inputSchema"].(map[string]any)
		props := schema["properties"].(map[string]any)
		for _, k := range schema["required"].([]string) {
			if _, ok := args[k]; !ok {
				return fmt.Errorf("missing %s", k)
			}
		}
		for k, v := range args {
			p, ok := props[k].(map[string]any)
			if !ok {
				return fmt.Errorf("unknown argument %s", k)
			}
			switch p["type"] {
			case "string":
				s, ok := v.(string)
				if !ok || strings.TrimSpace(s) == "" || len(s) > 2000 {
					return fmt.Errorf("invalid %s", k)
				}
				if vals, ok := p["enum"].([]string); ok {
					found := false
					for _, x := range vals {
						if s == x {
							found = true
						}
					}
					if !found {
						return fmt.Errorf("invalid %s", k)
					}
				}
				if p["format"] == "date" {
					d, e := time.Parse("2006-01-02", s)
					if e != nil || d.Format("2006-01-02") != s {
						return fmt.Errorf("invalid %s", k)
					}
				}
			case "array":
				if name == "record_transactions" && k == "items" {
					// applyMCPWrite validates each item as a single transaction before committing.
					rows, ok := v.([]any)
					if !ok || len(rows) < 2 || len(rows) > 12 {
						return fmt.Errorf("invalid batch")
					}
					break
				}
				if k == "budgets" {
					rows, ok := v.([]any)
					if !ok || len(rows) < 2 || len(rows) > 12 || args["category"] != nil || args["amount"] != nil {
						return fmt.Errorf("budget: Mỗi lần đặt từ 2 đến 12 hạn mức riêng nhé.")
					}
					for _, row := range rows {
						item, _ := row.(map[string]any)
						n, _ := item["amount"].(float64)
						label, _ := item["category"].(string)
						if len(item) != 2 || label == "" || n <= 0 || n > 9e15 || n != float64(int64(n)) {
							return fmt.Errorf("budget: Bạn cho Cú tên và hạn mức dương cho từng nhóm nhé.")
						}
					}
					break
				}
				if k == "shares" {
					rows, ok := v.([]any)
					if !ok || len(rows) < 1 || len(rows) > 12 {
						return fmt.Errorf("bill: Ai cần gửi lại tiền cho bạn? Cú hỗ trợ tối đa 12 người khác.")
					}
					for _, row := range rows {
						m, ok := row.(map[string]any)
						name, named := m["name"].(string)
						if !ok || !named || strings.TrimSpace(name) == "" {
							return fmt.Errorf("bill: Bạn cho Cú tên từng người cần trả lại tiền nhé.")
						}
						if args["equal"] == true {
							if len(m) != 1 {
								return fmt.Errorf("bill: Chia đều cả bạn hay từng người có phần riêng?")
							}
						} else if n, ok := m["amount"].(float64); len(m) != 2 || !ok || n <= 0 || n > 9e15 || n != float64(int64(n)) {
							return fmt.Errorf("bill: Mỗi người phải gửi lại bao nhiêu đồng?")
						}
					}
					break
				}
				if k == "legacyPlanLinks" {
					rows, ok := v.([]any)
					if !ok || len(rows) < 1 || len(rows) > 520 {
						return fmt.Errorf("invalid legacyPlanLinks")
					}
					for _, row := range rows {
						m, ok := row.(map[string]any)
						if !ok || len(m) < 2 || len(m) > 3 {
							return fmt.Errorf("invalid legacy link")
						}
						id, ok := m["planId"].(string)
						if !ok || strings.TrimSpace(id) == "" || len(id) > 100 {
							return fmt.Errorf("invalid planId")
						}
						for key, val := range m {
							if key == "planId" {
								continue
							}
							if key != "round" && key != "shareIndex" {
								return fmt.Errorf("unknown link field")
							}
							n, ok := val.(float64)
							if !ok || n < 1 || n > 520 || n != float64(int(n)) {
								return fmt.Errorf("invalid link round/share")
							}
						}
						if _, ok := m["round"]; !ok {
							return fmt.Errorf("missing link round")
						}
					}
					break
				}
				if k == "monthlyDays" {
					rows, ok := v.([]any)
					if !ok || len(rows) < 1 || len(rows) > 28 {
						return fmt.Errorf("invalid monthlyDays")
					}
					for _, row := range rows {
						n, ok := row.(float64)
						if !ok || n < 1 || n > 28 || n != float64(int(n)) {
							return fmt.Errorf("invalid monthly day")
						}
					}
					break
				}
				rows, ok := v.([]any)
				if !ok || len(rows) == 0 || len(rows) > 600 {
					return fmt.Errorf("invalid %s", k)
				}
				for _, row := range rows {
					obj, ok := row.(map[string]any)
					if !ok || len(obj) != 4 {
						return fmt.Errorf("invalid installment row")
					}
					date, ok := obj["date"].(string)
					if !ok {
						return fmt.Errorf("invalid installment date")
					}
					parsed, err := time.Parse("2006-01-02", date)
					if err != nil || parsed.Format("2006-01-02") != date {
						return fmt.Errorf("invalid installment date")
					}
					for _, field := range []string{"principal", "interest", "fee"} {
						n, ok := obj[field].(float64)
						if !ok || n < 0 || n > 9000000000000000 || n != float64(int64(n)) {
							return fmt.Errorf("invalid installment %s", field)
						}
					}
				}
			case "boolean":
				if _, ok := v.(bool); !ok {
					return fmt.Errorf("invalid %s", k)
				}
			case "number", "integer":
				n, ok := v.(float64)
				if !ok || n < 0 || n > 9000000000000000 || (p["type"] == "integer" && n != float64(int64(n))) {
					return fmt.Errorf("invalid %s", k)
				}
			}
		}
		if fee, ok := args["includedPeriodicFee"].(float64); ok && (fee <= 0 || args["includedFees"] != nil) {
			return fmt.Errorf("use a positive includedPeriodicFee instead of includedFees")
		}
		if name == "estimate_installment_interest" {
			if args["compareMonthlyBudget"] != true && (args["trialIncome"] != nil || args["trialEssentials"] != nil || args["trialReserve"] != nil) {
				return fmt.Errorf("budget assumptions require compareMonthlyBudget")
			}
			if fee, ok := args["periodicFee"].(float64); ok {
				if fee <= 0 || args["includedFees"] != nil {
					return fmt.Errorf("use a positive periodicFee instead of includedFees")
				}
			} else if args["feeIncluded"] != nil {
				return fmt.Errorf("feeIncluded requires periodicFee")
			}
		}
		if name == "list_financial_records" && len(args) > 1 {
			from, _ := args["fromDate"].(string)
			to, _ := args["toDate"].(string)
			limit, limited := args["limit"].(float64)
			if args["kind"] == "cash_plan" {
				if args["wallet"] != nil || args["afterId"] != nil || limited || args["direction"] == "refund" {
					return fmt.Errorf("invalid cash plan filters")
				}
			} else if args["kind"] == "card_costs" || args["kind"] == "loan_costs" {
				for k := range args {
					if k != "kind" && k != "query" && k != "fromDate" && k != "toDate" {
						return fmt.Errorf("invalid financing cost filter")
					}
				}
			} else if args["kind"] == "investment" || args["kind"] == "debt" || args["kind"] == "receivable" {
				if len(args) != 2 || args["query"] == nil {
					return fmt.Errorf("only query can filter loans")
				}
			} else if args["kind"] != "transaction" {
				return fmt.Errorf("invalid transaction filters")
			}
			if to != "" && from > to || limited && (limit < 1 || limit > 25) || args["amount"] == float64(0) {
				return fmt.Errorf("invalid transaction filters")
			}
			for _, key := range []string{"query", "wallet", "afterId"} {
				if v, ok := args[key].(string); ok && (len(v) > 140 || searchText(v) == "") {
					return fmt.Errorf("invalid %s", key)
				}
			}
		}
		return nil
	}
	return fmt.Errorf("unknown tool")
}
func supersedePhuongPlan(d *finance.Data, g finance.PhuongGroup, planID string, round, share int) (any, error) {
	if g.Status != "active" || round < 1 || round > g.Rounds {
		return nil, fmt.Errorf("group round not active")
	}
	day, err := phuongDate(g, round, time.FixedZone("ICT", 7*3600))
	if err != nil {
		return nil, err
	}
	projected := phuongProjectRound(g, d.PhuongEntries, round)
	for i := range d.CashPlans {
		p := &d.CashPlans[i]
		if p.ID != planID {
			continue
		}
		if p.Status != "planned" || p.DueDate != day.Format("2006-01-02") {
			return nil, fmt.Errorf("plan date or status mismatch")
		}
		expected := projected.ExpectedOut
		if p.Direction == "in" {
			expected = 0
			for _, pp := range projected.Payouts {
				if pp.ShareIndex == share && pp.ExpectedNet != nil {
					expected = *pp.ExpectedNet
				}
			}
		}
		if expected <= 0 || p.Amount != expected {
			return nil, fmt.Errorf("plan amount mismatch")
		}
		p.Status = "cancelled"
		p.Note += " | Superseded by phuong " + g.ID + ":" + fmt.Sprint(round) + ":" + fmt.Sprint(share)
		return *p, nil
	}
	return nil, fmt.Errorf("cash plan not found")
}
func clearDebtInterest(v *finance.Debt) error {
	if v.Kind == "card" {
		return fmt.Errorf("cannot clear card interest")
	}
	for _, row := range v.Installments {
		if row.Interest > 0 {
			return fmt.Errorf("cannot clear contractual interest")
		}

	}
	if v.RepaymentType == "interest_only" || (v.Kind != "installment" && v.RepaymentType != "installment" && len(v.Installments) == 0 && v.InterestExpected > 0 && v.Minimum == v.InterestExpected && v.DueDay == v.InterestDueDay) {
		v.Minimum, v.DueDay, v.RepaymentType = 0, 0, "flexible"
	}
	if p := v.FixedPlan; p != nil && p.Total(v.Minimum)-p.Fees != p.Principal(v.Original) {
		return fmt.Errorf("installment: Lịch trả góp vẫn có tiền lãi sau khi trừ phí. Bạn kiểm tra lại số kỳ, kỳ cuối và phí trước khi đổi về 0%%/năm nhé.")
	}
	v.InterestFree = true
	v.APR, v.InterestExpected, v.InterestDueDay = 0, 0, 0
	return nil
}

func fixedInterest(v *finance.Debt, amount, day float64) error {
	if amount <= 0 || day < 1 || day > 31 || day != float64(int(day)) || v.Kind == "card" || v.Kind == "installment" || len(v.Installments) > 0 || v.RepaymentType == "installment" || (v.Minimum > 0 && v.Minimum != amount && v.RepaymentType != "interest_only") {
		return fmt.Errorf("monthly interest requires a positive amount, valid day and no conflicting payment schedule")
	}
	v.InterestFree = false
	v.RepaymentType = "interest_only"
	v.Minimum, v.InterestExpected = amount, amount
	v.DueDay, v.InterestDueDay = int(day), int(day)
	return nil
}

func debtReceiptTerms(v finance.Debt, quote string) string {
	if len(v.Installments) > 0 {
		terms := scheduleTerms(v)
		if len(v.DueDayHistory) > 1 {
			change := v.DueDayHistory[len(v.DueDayHistory)-1]
			terms += fmt.Sprintf("\nNgày trả: %02d hằng tháng từ %s", change.Day, change.FromMonth)
		}
		return terms
	}
	text := ""
	if v.RepaymentType == "interest_only" && v.Minimum > 0 {
		text += fmt.Sprintf("\nLãi: %s/tháng · ngày %d", vnd(v.Minimum), v.DueDay)
		if rate := debtRate(v); rate != "" {
			text += "\n" + rate
		}
		return text
	}
	if v.Minimum > 0 {
		if quote != "" || v.FixedPlan != nil {
			text += fmt.Sprintf("\nCố định: %s/tháng · ngày %d", vnd(v.Minimum), v.DueDay)
			if quote != "" {
				text += "\n" + quote
			}
		} else {
			text += fmt.Sprintf("\nTối thiểu: %s/tháng · ngày %d", vnd(v.Minimum), v.DueDay)
		}
	}
	if v.InterestExpected > 0 && v.FixedPlan == nil {
		text += "\nLãi dự kiến: " + vnd(v.InterestExpected) + "/tháng"
	}
	if quote != "" && v.APR == 0 && !v.InterestFree {
		return text
	}
	if rate := debtRate(v); rate != "" {
		text += "\n" + rate
		if v.InterestFree && v.DueDay == 0 {
			text += " · Trả linh hoạt, không có hạn cố định"
		}
		return text
	}
	if v.RepaymentType == "installment" {
		return text + "\nĐể tính lãi suất (%/năm), bạn trả cố định bao nhiêu mỗi kỳ, còn mấy kỳ và có phí không?"
	}
	return text + "\nChưa rõ lãi suất (%/năm)"
}

// Apply the signed change to outstanding debt, preserving the original
// opening balance and any statements already issued by the bank.
func adjustCard(d *finance.Data, id string, delta float64) error {
	if id == "" {
		return nil
	}
	for i := range d.Debts {
		card := &d.Debts[i]
		if card.ID == id && card.Kind == "card" {
			if card.Balance+delta < 0 {
				return fmt.Errorf("card overpayment requires reconciliation")
			}
			card.Balance += delta
			return nil
		}
	}
	return fmt.Errorf("credit card not found")
}

// Resolve before signing in chat, or after the replay check for direct MCP.
func withExpenseDefaults(p finance.Preferences, name string, args map[string]any, today string) map[string]any {
	if name == "record_transactions" {
		items, _ := args["items"].([]any)
		rows := slices.Clone(items)
		for i, item := range rows {
			if row, ok := item.(map[string]any); ok {
				rows[i] = withExpenseDefaults(p, "record_transaction", row, today)
			}
		}
		args = maps.Clone(args)
		args["items"] = rows
		return args
	}
	if name == "record_shared_expense" || name == "record_card_purchase" || name == "record_transaction" && args["type"] == "expense" {
		category, _ := args["category"].(string)
		for _, rule := range p.ExpenseAliases {
			if spendKey(category) == spendKey(rule.Name) {
				args = maps.Clone(args)
				args["category"] = rule.Group + " > " + rule.Name
				break
			}
		}
	}
	wallet := p.DefaultWallet
	if wallet == "" || args["debtId"] != nil || (name != "record_transaction" && name != "record_shared_expense") || args["wallet"] != nil || (args["date"] != nil && args["date"] != today) {
		return args
	}
	row := maps.Clone(args)
	row["wallet"] = wallet
	return row
}

func applyMCPWrite(d *finance.Data, name string, args map[string]any, recordID, today string) (any, error) {
	if name == "record_transactions" {
		rows, ok := args["items"].([]any)
		if !ok || len(rows) < 2 || len(rows) > 12 || len(args) != 2 {
			return nil, fmt.Errorf("invalid batch")
		}
		// Stage the entire batch before committing a single revision and receipt.
		batch := finance.Empty()
		var entries []any
		for i, v := range rows {
			item, ok := v.(map[string]any)
			if !ok || item["date"] == nil {
				return nil, fmt.Errorf("invalid transaction")
			}
			for key := range item {
				switch key {
				case "type", "amount", "date", "category", "wallet", "note", "need", "trigger":
				default:
					return nil, fmt.Errorf("invalid transaction field")
				}
			}
			row := maps.Clone(item)
			row["requestKey"] = args["requestKey"]
			rid, e := id()
			if e != nil {
				return nil, e
			}
			entry, e := applyMCPWrite(&batch, "record_transaction", row, rid, today)
			if e != nil {
				return nil, fmt.Errorf("transaction %d: %w", i+1, e)
			}
			entries = append(entries, entry)
		}
		// Check cross-record constraints once against the full book.
		next := *d
		next.Transactions = append(slices.Clip(d.Transactions), batch.Transactions...)
		if err := next.Validate(); err != nil {
			return nil, err
		}
		*d = next
		return entries, nil
	}
	if err := validateExtra(name, args); err != nil {
		return nil, err
	}
	s := func(k string) string { v, _ := args[k].(string); return strings.TrimSpace(v) }
	n := func(k string) float64 { v, _ := args[k].(float64); return v }
	date := s("date")
	if date == "" {
		date = today
	}
	if date > today {
		return nil, fmt.Errorf("actual transaction date cannot be in future")
	}
	amount := n("amount")
	var output any
	switch name {
	case "record_transfer":
		if !finance.ValidWallet(s("from")) || !finance.ValidWallet(s("to")) {
			return nil, fmt.Errorf("use wallet nicknames only")
		}
		v := finance.Transfer{ID: recordID, From: s("from"), To: s("to"), Amount: int64(amount), Fee: int64(n("fee")), Date: date}
		d.Transfers = append(d.Transfers, v)
		output = v
	case "record_refund":
		for _, orig := range d.Transactions {
			if orig.ID != s("transactionId") || orig.Type != "expense" {
				continue
			}
			v := finance.Transaction{CardID: orig.CardID, Wallet: s("wallet"), ID: recordID, Type: "income", RefundOf: orig.ID, Amount: amount, Category: orig.Category, Need: orig.Need, Trigger: orig.Trigger, Date: date}
			if err := adjustCard(d, v.CardID, -v.Amount); err != nil {
				return nil, err
			}
			d.Transactions = append(d.Transactions, v)
			output = v
			break
		}
	case "record_card_purchase":
		v := finance.Transaction{OriginalCurrency: s("originalCurrency"), OriginalAmount: s("originalAmount"), ID: recordID, CardID: s("debtId"), Date: date, Category: s("category"), Amount: amount, Type: "expense", Note: s("note")}
		if err := adjustCard(d, v.CardID, v.Amount); err != nil {
			return nil, err
		}
		d.Transactions = append(d.Transactions, v)
		output = v
	case "record_transaction":
		v := finance.Transaction{OriginalCurrency: s("originalCurrency"), OriginalAmount: s("originalAmount"), Wallet: s("wallet"), ID: recordID, Type: s("type"), Amount: amount, Category: s("category"), Date: date, Note: s("note"), Need: s("need"), Trigger: s("trigger")}
		d.Transactions = append(d.Transactions, v)
		output = v
	case "manage_investment":
		return changeInvestment(d, finance.Investment{ID: recordID, Name: s("name"), Operation: s("operation"), Date: date, Wallet: s("wallet"), Amount: int64(amount), Interest: int64(n("interest")), Note: s("note")}, args, today)
	case "record_shared_expense":
		return recordSharedBill(d, args, recordID, date)
	case "record_loan_given":
		if s("origin") == "opening" {
			date = today
		}
		v := finance.Receivable{Origin: s("origin"), Wallet: s("wallet"), ID: recordID, Borrower: s("borrower"), Amount: amount, Date: date, DueDate: s("dueDate"), Note: s("note"), Receipts: []finance.LoanReceipt{}}
		d.Receivables = append(d.Receivables, v)
		output = v
	case "record_loan_repayment":
		found := false
		for i := range d.Receivables {
			l := &d.Receivables[i]
			if l.ID != s("loanId") {
				continue
			}
			if l.BillID != "" && n("interest") > 0 {
				return nil, fmt.Errorf("bill: Khoản chia hóa đơn không tính lãi.")
			}
			found = true
			l.Receipts = append(l.Receipts, finance.LoanReceipt{Wallet: s("wallet"), ID: recordID, Amount: amount, Interest: n("interest"), Date: date})
			output = *l
			break
		}
		if !found {
			return nil, fmt.Errorf("loan not found")
		}
	case "record_debt":
		if amount <= 0 && s("kind") != "card" {
			return nil, fmt.Errorf("amount must be positive")
		}
		if hasInstallmentQuote(args) {
			if s("repaymentType") != "installment" || s("kind") == "card" || n("minimum") != n("fixedPayment") {
				return nil, fmt.Errorf("fixed installment terms required")
			}
		}
		v := finance.Debt{Wallet: s("wallet"), ID: recordID, Name: s("name"), Lender: s("lender"), Kind: s("kind"), Original: amount, Balance: amount, APR: n("apr"), Minimum: n("minimum"), DueDay: int(n("dueDay")), CreatedAt: date, Note: s("note"), Origin: s("origin"), CashReceived: n("cashReceived"), RepaymentType: s("repaymentType")}
		if hasInstallmentQuote(args) {
			if question := completePlan(&v, nil, args, today); question != "" {
				return nil, fmt.Errorf("installment: %s", question)
			}
		} else if args["firstDueDate"] != nil {
			return nil, fmt.Errorf("first due date requires a fixed plan")
		}
		if args["minimumDue"] != nil || args["dueDate"] != nil {
			due, err := time.Parse("2006-01-02", s("dueDate"))
			if err != nil || v.Kind != "card" || args["minimumDue"] == nil || v.DueDay != due.Day() || v.Minimum != 0 || v.Origin == "new_cash" {
				return nil, fmt.Errorf("invalid initial card statement")
			}
			v.CardStatements = []finance.CardStatement{{Period: due.Format("2006-01"), DueDate: s("dueDate"), MinimumDue: n("minimumDue"), StatementBalance: amount, Method: "minimum"}}
			if err := finance.ValidateCardStatements(v); err != nil {
				return nil, err
			}
		}
		if v.DueDay == 0 && v.RepaymentType != "flexible" {
			return nil, fmt.Errorf("missing dueDay")
		}
		if args["interestExpected"] == float64(0) {
			if v.APR > 0 || v.RepaymentType == "interest_only" {
				return nil, fmt.Errorf("conflicting interest")
			}
			if err := clearDebtInterest(&v); err != nil {
				return nil, err
			}
		} else if _, ok := args["interestExpected"]; ok {
			if err := fixedInterest(&v, n("interestExpected"), n("dueDay")); err != nil {
				return nil, err
			}
		}
		if v.Origin == "new_cash" && s("date") == "" {
			return nil, fmt.Errorf("actual disbursement date required")
		}
		d.Debts = append(d.Debts, v)
		output = v
	case "reconcile_debt_balance":
		if args["confirmed"] != true || s("asOf") != today || s("source") == "" || len(s("source")) > 2000 {
			return nil, fmt.Errorf("confirmed current statement date and source required")
		}
		for i := range d.Debts {
			v := &d.Debts[i]
			if v.ID != s("debtId") {
				continue
			}
			if v.Kind == "card" {
				return nil, fmt.Errorf("card requires separate reconciliation")
			}
			for _, p := range d.Payments {
				if p.DebtID == v.ID && p.Date > today {
					return nil, fmt.Errorf("future payment requires separate reconciliation")
				}
			}
			if n("balance") > v.Original {
				return nil, fmt.Errorf("statement principal exceeds original principal")
			}
			row := finance.DebtReconciliation{ID: recordID, DebtID: v.ID, AsOf: today, Before: v.Balance, After: n("balance"), Source: s("source")}
			updated := *v
			if args["paidPeriods"] != nil || args["totalPeriods"] != nil || args["nextDueDate"] != nil || args["nextAmount"] != nil || args["dueDay"] != nil {
				if args["paidPeriods"] == nil || n("paidPeriods") != math.Trunc(n("paidPeriods")) || n("paidPeriods") >= n("totalPeriods") || n("totalPeriods") > 600 || n("nextAmount") <= 0 || s("nextDueDate") < today || v.RepaymentType != "installment" || v.InterestExpected > 0 {
					return nil, fmt.Errorf("incomplete installment statement")
				}
				row.PaidPeriods, row.TotalPeriods = int(n("paidPeriods")), int(n("totalPeriods"))
				row.NextDueDate, row.NextAmount = s("nextDueDate"), n("nextAmount")
				if prior := d.InstallmentStatements(today)[v.ID]; prior != nil && row.TotalPeriods == prior.TotalPeriods && row.PaidPeriods < prior.PaidPeriods {
					return nil, fmt.Errorf("installment: Sao kê trước đã xác nhận %d/%d kỳ. Bạn kiểm tra lại số kỳ đã trả nhé.", prior.PaidPeriods, prior.TotalPeriods)
				}
				next, err := time.Parse(time.DateOnly, row.NextDueDate)
				day := v.DueDayForMonth(next)
				if args["dueDay"] != nil {
					day = int(n("dueDay"))
				}
				if err != nil || day < 1 || day > 31 || finance.DueInMonth(next, day) != row.NextDueDate {
					return nil, fmt.Errorf("installment: ngày kỳ tiếp theo không khớp ngày trả hàng tháng")
				}
				for _, p := range d.Payments {
					if p.DebtID == v.ID && !p.BeforePeriod(row.NextDueDate) {
						return nil, fmt.Errorf("statement overlaps recorded payment")
					}
				}
				if args["dueDay"] != nil && day != v.DueDayForMonth(next) {
					tmp := *d
					tmp.Debts = slices.Clone(d.Debts)
					_, err := applyMCPWrite(&tmp, "update_debt", map[string]any{"debtId": v.ID, "confirmed": true, "dueDay": n("dueDay"), "firstDueDate": row.NextDueDate, "reason": row.Source, "requestKey": s("requestKey")}, recordID, today)
					if err != nil {
						return nil, err
					}
					updated = tmp.Debts[i]
				}
			}
			if updated.FixedPlan != nil || len(updated.Installments) > 0 {
				if _, ok := updated.ContractRemainder(row); !ok || row.After > row.Before {
					return nil, fmt.Errorf("installment: Sao kê chưa khớp lịch trả. Bạn kiểm tra dư gốc, số kỳ và tiền kỳ tới nhé.")
				}
			}
			updated.Balance = row.After
			candidate := *d
			candidate.Debts = slices.Clone(d.Debts)
			candidate.Debts[i] = updated
			candidate.DebtReconciliations = append(slices.Clip(d.DebtReconciliations), row)
			if err := candidate.Validate(); err != nil {
				return nil, err
			}
			*d = candidate
			return row, nil
		}
	case "update_debt":
		if args["confirmed"] != true {
			return nil, fmt.Errorf("explicit confirmation required")
		}
		for i := range d.Debts {
			if d.Debts[i].ID != s("debtId") {
				continue
			}
			v := d.Debts[i]
			if args["replaceExpiredPlan"] == true {
				now, err := time.Parse(time.DateOnly, today)
				if err != nil || !expiredPlan(v, now) || v.RepaymentType != "installment" || v.Kind == "card" {
					return nil, fmt.Errorf("installment: Chỉ thay lịch đã hết kỳ của khoản trả góp còn dư gốc. Bạn kiểm tra lại lịch hiện tại nhé.")
				}
				first, err := time.Parse(time.DateOnly, s("firstDueDate"))
				if err != nil || first.Before(now) || !hasInstallmentQuote(args) {
					return nil, fmt.Errorf("installment: Lịch mới bắt đầu ngày nào, còn mấy kỳ, trả đều bao nhiêu và tổng phí bao nhiêu?")
				}
				if finance.FirstDueDate(s("firstDueDate"), v.DueDay) != s("firstDueDate") {
					v.DueDay = first.Day()
				}
				v.FixedPlan, v.Installments = nil, nil
			}
			changed := false
			if args["apr"] != nil {
				if n("apr") <= 0 || n("apr") > 1000 || args["interestExpected"] == float64(0) {
					return nil, fmt.Errorf("invalid contractual annual rate")
				}
				v.APR, v.InterestFree, changed = n("apr"), false, true
			}
			if _, ok := args["name"]; ok {
				if strings.TrimSpace(s("name")) == "" {
					return nil, fmt.Errorf("debt name must not be empty")
				}
				v.Name = strings.TrimSpace(s("name"))
				changed = true
			}
			if _, ok := args["lender"]; ok {
				if strings.TrimSpace(s("lender")) == "" {
					return nil, fmt.Errorf("lender must not be empty")
				}
				v.Lender = strings.TrimSpace(s("lender"))
				changed = true
			}
			if _, ok := args["origin"]; ok {
				if v.Origin == "new_cash" || v.CashReceived != 0 {
					return nil, fmt.Errorf("cannot reclassify a cash disbursement using metadata update")
				}
				v.Origin = s("origin")
				changed = true
			}
			rescheduled := false
			if args["dueDay"] != nil && (args["interestExpected"] == nil || args["interestExpected"] == float64(0)) && !hasInstallmentQuote(args) && v.RepaymentType == "installment" {
				day := n("dueDay")
				now, err := time.Parse(time.DateOnly, today)
				if err != nil || day != math.Trunc(day) || day < 1 || day > 31 || v.DueDay < 1 || len(v.CreatedAt) < 7 {
					return nil, fmt.Errorf("installment: ngày trả hàng tháng không hợp lệ")
				}
				date := s("firstDueDate")
				if _, explicit := args["firstDueDate"]; !explicit {
					cycle := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
					if cycle.Format("2006-01") == v.CreatedAt[:7] || finance.DueInMonth(cycle, v.DueDayForMonth(cycle)) <= today || finance.DueInMonth(cycle, int(day)) <= today {
						cycle = cycle.AddDate(0, 1, 0)
					}
					date = finance.DueInMonth(cycle, int(day))
				}
				first, err := time.Parse(time.DateOnly, date)
				if err != nil || date < today || finance.DueInMonth(first, int(day)) != date {
					return nil, fmt.Errorf("installment: cung cấp ngày đến hạn đầu tiên của lịch mới và ngày trả hàng tháng")
				}
				month := first.Format("2006-01")
				if len(v.CreatedAt) < 7 || month <= v.CreatedAt[:7] || (month == today[:7] && finance.DueInMonth(first, v.DueDayForMonth(first)) < today) {
					return nil, fmt.Errorf("installment: không thể đổi hồi tố kỳ đã đến hạn")
				}
				for _, payment := range d.Payments {
					period := payment.Period
					if period == "" && len(payment.Date) >= 7 {
						period = payment.Date[:7]
					}
					if payment.DebtID == v.ID && period >= month {
						return nil, fmt.Errorf("installment: kỳ đã có thanh toán cần được đối soát trước khi đổi lịch")
					}
				}
				if len(v.Installments) > 0 {
					rows := slices.Clone(v.Installments)
					moved := false
					for j, row := range rows {
						cycle, err := time.Parse(time.DateOnly, row.Date)
						if err != nil {
							return nil, fmt.Errorf("invalid installment date")
						}
						if cycle.Format("2006-01") < month {
							continue
						}
						if row.Date < today || finance.DueInMonth(cycle, v.DueDayForMonth(cycle)) != row.Date {
							return nil, fmt.Errorf("installment: lịch trả không đều, cần đối soát từng kỳ với ngân hàng")
						}
						rows[j].Date = finance.DueInMonth(cycle, int(day))
						if !moved && args["firstDueDate"] != nil && rows[j].Date != date {
							return nil, fmt.Errorf("installment: không có kỳ trả trong tháng đã chọn")
						}
						if !moved {
							month = cycle.Format("2006-01")
						}
						moved = true
					}
					if !moved {
						return nil, fmt.Errorf("installment: không còn kỳ nào để đổi ngày")
					}
					v.Installments = rows
				}
				history := slices.Clone(v.DueDayHistory)
				if len(history) == 0 {
					history = append(history, finance.DueDayChange{FromMonth: v.CreatedAt[:7], Day: v.DueDay})
				}
				last := history[len(history)-1]
				if month < last.FromMonth {
					return nil, fmt.Errorf("installment: kỳ này đã có lịch thay đổi")
				}
				if int(day) != last.Day {
					change := finance.DueDayChange{FromMonth: month, Day: int(day), ChangedOn: today}
					if month == last.FromMonth {
						history[len(history)-1] = change
					} else {
						history = append(history, change)
					}
					if v.FixedPlan != nil && len(v.FixedPlan.FirstDueDate) >= 7 && v.FixedPlan.FirstDueDate[:7] >= month {
						plan := *v.FixedPlan
						start, _ := time.Parse(time.DateOnly, plan.FirstDueDate)
						plan.FirstDueDate = finance.DueInMonth(start, int(day))
						v.FixedPlan = &plan
					}
				}
				v.DueDayHistory, v.DueDay, changed, rescheduled = history, int(day), true, true
			}
			if args["interestExpected"] == float64(0) {
				if s("repaymentType") == "interest_only" || (s("repaymentType") == "installment" && v.RepaymentType != "installment" && v.Kind != "installment") {
					return nil, fmt.Errorf("conflicting repayment type")
				}
				if err := clearDebtInterest(&v); err != nil {
					return nil, err
				}
				changed = true
			}
			if _, ok := args["repaymentType"]; ok {
				if s("repaymentType") == "flexible" && (v.Kind == "installment" || v.RepaymentType == "installment" || len(v.Installments) > 0 || v.Minimum > 0 || v.InterestExpected > 0) {
					return nil, fmt.Errorf("conflicting payment schedule")
				}
				if s("repaymentType") == "interest_only" && len(v.Installments) > 0 {
					return nil, fmt.Errorf("existing contractual installments conflict with interest-only classification")
				}
				v.RepaymentType = s("repaymentType")
				if v.RepaymentType == "flexible" && v.Kind != "card" {
					v.DueDay = 0
				}
				changed = true
			}
			if _, ok := args["note"]; ok {
				v.Note = s("note")
				changed = true
			}
			if args["interestExpected"] == float64(0) {
				if v.RepaymentType == "flexible" && v.Minimum == 0 {
					v.DueDay = 0
				}
			} else if args["interestExpected"] != nil || args["dueDay"] != nil && !rescheduled {
				if d.Debts[i].RepaymentType == "installment" || (s("repaymentType") != "" && s("repaymentType") != "interest_only") {
					return nil, fmt.Errorf("conflicting repayment type")
				}
				if err := fixedInterest(&v, n("interestExpected"), n("dueDay")); err != nil {
					return nil, err
				}
				changed = true
			}
			if hasInstallmentQuote(args) {
				if question := completePlan(&v, d.Payments, args, today); question != "" {
					return nil, fmt.Errorf("installment: %s", question)
				}
				changed = true
			} else if args["firstDueDate"] != nil && !rescheduled {
				return nil, fmt.Errorf("first due date requires a fixed plan")
			}
			if !changed {
				return nil, fmt.Errorf("provide at least one debt metadata field")
			}
			d.Debts[i] = v
			output = v
			break
		}
	case "set_card_statement":
		for i := range d.Debts {
			if d.Debts[i].ID != s("debtId") {
				continue
			}
			v := d.Debts[i]
			row := finance.CardStatement{Period: s("period"), DueDate: s("dueDate"), OverdueDate: s("overdueDate"), StatementBalance: n("statementBalance"), MinimumDue: n("minimumDue"), Method: s("method"), RolloverFee: n("rolloverFee")}
			rows := append([]finance.CardStatement(nil), v.CardStatements...)
			found := false
			for j := range rows {
				if rows[j].Period == row.Period {
					rows[j] = row
					found = true
					break
				}
			}
			if !found {
				rows = append(rows, row)
			}
			v.CardStatements = rows
			if err := finance.ValidateCardStatements(v); err != nil {
				return nil, err
			}
			d.Debts[i] = v
			output = map[string]any{"statement": row, "bankMinimumRemaining": finance.CardMinimumRemaining(v, row, d.Payments, today)}
			break
		}
	case "set_wallet_balance":
		if date != today {
			return nil, fmt.Errorf("wallet balance must be current")
		}
		if err := d.SetWalletBalance(s("wallet"), today, int64(amount)); err != nil {
			return nil, err
		}
		output = map[string]any{"wallet": s("wallet"), "balance": amount, "date": today}
	case "set_cash_opening":
		if s("date") == "" || date > today {
			return nil, fmt.Errorf("opening date must not be in the future")
		}
		d.CashOpening = &finance.CashOpening{Date: date, Amount: amount}
		output = d.CashOpening
	case "set_debt_installments", "set_debt_payoff_terms":
		for i := range d.Debts {
			v := &d.Debts[i]
			if v.ID != s("debtId") {
				continue
			}
			if name == "set_debt_installments" {
				raw, err := json.Marshal(args["installments"])
				if err != nil {
					return nil, err
				}
				var rows []finance.Installment
				if err := json.Unmarshal(raw, &rows); err != nil {
					return nil, err
				}
				v.FixedPlan = nil
				v.Installments = rows
			} else {
				v.PayoffTerms = &finance.PayoffTerms{Percent: n("percent"), Verified: args["verified"] == true, Source: s("source")}
			}
			output = *v
			break
		}
	case "record_debt_payment":
		v := finance.Payment{Wallet: s("wallet"), ID: recordID, DebtID: s("debtId"), Date: date, Period: s("period"), Principal: n("principal"), Interest: n("interest"), Fee: n("fee"), Note: s("note"), CardMethod: s("cardMethod")}
		found := false
		for i := range d.Debts {
			if d.Debts[i].ID == v.DebtID {
				if !d.Debts[i].AllowsPaymentDate(date, v.CardMethod, today) {
					return nil, fmt.Errorf("invalid payment date")
				}
				if statement := d.InstallmentStatements(today)[v.DebtID]; statement != nil && v.BeforePeriod(statement.NextDueDate) {
					return nil, fmt.Errorf("payment: Kỳ này đã được đối soát. Bạn trả trước cho kỳ %s hay kỳ nào khác?", statement.NextDueDate[:7])
				}
				if question := resolvePayment(d.Debts[i], args, &v); question != "" {
					return nil, fmt.Errorf("payment: %s", question)
				}
				found = true
				d.Debts[i].Balance -= v.Principal
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("debt not found")
		}
		d.Payments = append(d.Payments, v)
		closeDebtPlan(d, v)
		output = v
	case "create_cash_plan":
		v := finance.CashPlan{ID: recordID, Title: s("title"), Direction: s("direction"), Amount: amount, DueDate: s("dueDate"), Status: "planned", Note: s("note")}
		if args["frequency"] != nil || args["occurrences"] != nil {
			return scheduleSeries(d, v, s("frequency"), int(n("occurrences")), today)
		}
		d.CashPlans = append(d.CashPlans, v)
		output = v
	case "manage_savings_goal":
		return changeGoal(d, args, recordID, today)
	case "manage_category":
		return changeCategory(d, args, recordID)
	case "set_budget":
		rows, batch := args["budgets"].([]any)
		if !batch {
			rows = []any{args}
		}
		if period := s("period"); period == "day" || period == "week" {
			return setPeriodBudgets(d, rows, period, batch)
		}
		limits := slices.Clone(d.Budgets)
		changes := make([]finance.Budget, 0, len(rows))
		seen := map[string]bool{}
		for _, row := range rows {
			item := row.(map[string]any)
			label, _ := item["category"].(string)
			n, _ := item["amount"].(float64)
			v := finance.Budget{Category: strings.TrimSpace(label), Limit: n}
			key, valid := spendFilterKey(v.Category)
			if !valid || n <= 0 {
				return nil, fmt.Errorf("budget: Nhập danh mục và hạn mức tháng lớn hơn 0.")
			}
			if seen[key] {
				return nil, fmt.Errorf("budget: Nhóm %s xuất hiện hai lần. Bạn muốn dùng hạn mức nào?", v.Category)
			}
			seen[key] = true
			found := -1
			for i, old := range limits {
				if budgetKey(old.Category) == key {
					if found >= 0 {
						return nil, fmt.Errorf("budget: Có nhiều ngân sách cùng nhóm. Hãy sửa từng mục trong Ngân sách.")
					}
					found = i
				}
			}
			if found >= 0 {
				v.Category = limits[found].Category
				limits[found] = v
			} else {
				limits = append(limits, v)
			}
			changes = append(changes, v)
		}
		d.Budgets = limits
		output = changes[0]
		if batch {
			output = changes
		}
	case "set_phuong_contribution":
		round := int(n("round"))
		for i, g := range d.PhuongGroups {
			if g.ID != s("groupId") {
				continue
			}
			if (g.Status != "active" && g.Status != "paused") || round < 1 || round > g.Rounds || amount <= 0 {
				return nil, fmt.Errorf("Kiểm tra lại trạng thái dây, kỳ bắt đầu và tổng mức góp.")
			}
			g.Rates = slices.Clone(g.Rates)
			j := 0
			for j < len(g.Rates) && g.Rates[j].Round < round {
				j++
			}
			rate := finance.PhuongRate{Round: round, Amount: amount}
			if j < len(g.Rates) && g.Rates[j].Round == round {
				g.Rates[j] = rate
			} else {
				g.Rates = slices.Insert(g.Rates, j, rate)
			}
			d.PhuongGroups[i] = g
			output = g
			break
		}
	case "record_phuong_entry":
		v := finance.PhuongEntry{Wallet: s("wallet"), ID: recordID, GroupID: s("groupId"), Round: int(n("round")), Kind: s("kind"), Amount: amount, Date: date, Note: s("note"), ShareIndex: int(n("shareIndex")), WithheldContribution: n("withheldContribution"), CoversRound: args["coversRound"] == true}
		if _, ok := args["postPayoutIncrement"]; ok {
			inc := n("postPayoutIncrement")
			v.PostPayoutIncrement = &inc
		}
		found := false
		for _, g := range d.PhuongGroups {
			if g.ID != v.GroupID {
				continue
			}
			found = true
			if g.Status == "draft" || g.Status == "completed" {
				return nil, fmt.Errorf("group not open for actual entries")
			}
			if v.Round < 1 || v.Round > g.Rounds {
				return nil, fmt.Errorf("round outside group")
			}
			for _, e := range d.PhuongEntries {
				if e.GroupID == g.ID && e.Kind == "payout" && v.Kind == "payout" && max(1, e.ShareIndex) == max(1, v.ShareIndex) {
					return nil, fmt.Errorf("share already paid out")
				}
			}
			remaining := phuongRoundRemaining(g, d.PhuongEntries, v.Round)
			if v.Kind == "contribution" && v.Amount > remaining {
				return nil, fmt.Errorf("contribution exceeds round outstanding")
			}
			if v.Kind == "payout" && v.CoversRound && v.WithheldContribution > 0 && v.WithheldContribution != remaining {
				return nil, fmt.Errorf("full coverage conflicts with withholding amount")
			}
			if v.Kind == "payout" && v.WithheldContribution > remaining {
				return nil, fmt.Errorf("withholding exceeds round outstanding")
			}
		}
		if !found {
			return nil, fmt.Errorf("phuong group not found")
		}
		d.PhuongEntries = append(d.PhuongEntries, v)
		output = v
	case "create_phuong_group":
		v := finance.PhuongGroup{ID: recordID, Name: s("name"), Organizer: s("organizer"), Role: s("role"), Contribution: n("contribution"), Cycle: s("cycle"), IntervalDays: int(n("intervalDays")), IntervalMonths: int(n("intervalMonths")), ShareCount: int(n("shareCount")), AnchorRound: int(n("anchorRound")), StartDate: s("startDate"), Rounds: int(n("rounds")), PayoutRound: int(n("payoutRound")), PayoutExpected: n("payoutExpected"), Status: "active", Note: s("note")}
		if s("status") == "draft" || v.Rounds == 0 || v.StartDate == "" {
			v.Status = "draft"
		}
		if rows, ok := args["monthlyDays"].([]any); ok {
			for _, row := range rows {
				v.MonthlyDays = append(v.MonthlyDays, int(row.(float64)))
			}
		}
		d.PhuongGroups = append(d.PhuongGroups, v)
		output = v
	case "activate_phuong_group":
		for i := range d.PhuongGroups {
			g := &d.PhuongGroups[i]
			if g.ID != s("groupId") {
				continue
			}
			if g.Status != "draft" {
				return nil, fmt.Errorf("only drafts can be activated")
			}
			g.StartDate = s("startDate")
			g.AnchorRound = int(n("anchorRound"))
			g.Rounds = int(n("rounds"))
			g.Status = "active"
			if err := d.Validate(); err != nil {
				return nil, err
			}
			if rows, ok := args["legacyPlanLinks"].([]any); ok {
				for _, row := range rows {
					m := row.(map[string]any)
					share, _ := m["shareIndex"].(float64)
					if _, err := supersedePhuongPlan(d, *g, m["planId"].(string), int(m["round"].(float64)), int(share)); err != nil {
						return nil, err
					}
				}
			}
			output = *g
			break
		}
	case "set_phuong_payout_plan":
		for i := range d.PhuongGroups {
			g := &d.PhuongGroups[i]
			if g.ID != s("groupId") {
				continue
			}
			share := int(n("shareIndex"))
			if g.Status == "completed" {
				return nil, fmt.Errorf("group completed")
			}
			for _, e := range d.PhuongEntries {
				if e.GroupID == g.ID && e.Kind == "payout" && max(1, e.ShareIndex) == share {
					return nil, fmt.Errorf("share already paid out")
				}
			}
			if len(g.PayoutPlans) == 0 && g.PayoutRound > 0 {
				p := finance.PhuongPayoutPlan{ShareIndex: 1, Round: g.PayoutRound}
				if g.PayoutExpected > 0 {
					v := g.PayoutExpected
					p.ExpectedNet = &v
				}
				g.PayoutPlans = append(g.PayoutPlans, p)
				g.PayoutRound = 0
				g.PayoutExpected = 0
			}
			p := finance.PhuongPayoutPlan{ShareIndex: share, Round: int(n("round")), CoversRound: args["coversRound"] == true}
			if _, ok := args["expectedNet"]; ok {
				v := n("expectedNet")
				p.ExpectedNet = &v
			}
			if _, ok := args["expectedIncrement"]; ok {
				v := n("expectedIncrement")
				p.ExpectedIncrement = &v
			}
			if _, ok := args["expectedWithheld"]; ok {
				v := n("expectedWithheld")
				p.ExpectedWithheld = &v
			}
			found := false
			for j := range g.PayoutPlans {
				if g.PayoutPlans[j].ShareIndex == share {
					g.PayoutPlans[j] = p
					found = true
					break
				}
			}
			if !found {
				g.PayoutPlans = append(g.PayoutPlans, p)
			}
			output = *g
			break
		}
	case "link_phuong_cash_plan":
		for _, g := range d.PhuongGroups {
			if g.ID == s("groupId") {
				p, err := supersedePhuongPlan(d, g, s("planId"), int(n("round")), int(n("shareIndex")))
				if err != nil {
					return nil, err
				}
				output = p
				break
			}
		}
	case "create_rollover":
		v := finance.Rollover{ID: recordID, DebtID: s("debtId"), Kind: s("kind"), DueDate: s("dueDate"), Amount: amount, Fee: n("fee"), Funding: s("funding"), Status: "planned", Note: s("note")}
		d.Rollovers = append(d.Rollovers, v)
		output = v
	case "update_rollover_status":
		for i := range d.Rollovers {
			v := &d.Rollovers[i]
			if v.ID != s("rolloverId") {
				continue
			}
			if v.Status != "planned" {
				return nil, fmt.Errorf("rollover already closed")
			}
			v.Status = s("status")
			if v.Status == "completed" {
				v.CompletedAt = date
			}
			output = *v
			break
		}
	case "settle_cash_plan", "cancel_cash_plan":
		for i := range d.CashPlans {
			v := &d.CashPlans[i]
			if v.ID != s("planId") {
				continue
			}
			if v.Status != "planned" {
				return nil, fmt.Errorf("cash plan already closed")
			}
			if name == "cancel_cash_plan" {
				if args["confirmed"] != true {
					return nil, fmt.Errorf("confirmation required")
				}
				if args["following"] == true {
					if v.SeriesID == "" {
						return nil, fmt.Errorf("schedule: Đây là lịch một lần. Bạn muốn hủy riêng kỳ này không?")
					}
					var cancelled []finance.CashPlan
					for j := range d.CashPlans {
						p := &d.CashPlans[j]
						if p.SeriesID == v.SeriesID && p.Status == "planned" && p.DueDate >= v.DueDate {
							p.Status = "cancelled"
							cancelled = append(cancelled, *p)
						}
					}
					output = cancelled
					break
				}
				v.Status = "cancelled"
			} else {
				if amount < v.Amount && args["partial"] == nil {
					return nil, fmt.Errorf("schedule: Số thực tế thấp hơn dự kiến %s. Kỳ này đã xong hay mới một phần? Nếu còn, bạn cho Cú ngày dự kiến nhé. Chưa ghi sổ.", vnd(v.Amount-amount))
				}
				partial := args["partial"] == true
				if !partial && args["remainingDueDate"] != nil {
					return nil, fmt.Errorf("schedule: Đây là thanh toán một phần hay đã xong cả kỳ?")
				}
				var rest finance.CashPlan
				if partial {
					if amount <= 0 || amount >= v.Amount {
						return nil, fmt.Errorf("schedule: Số tiền thực nhận hoặc đã trả một phần là bao nhiêu?")
					}
					if s("remainingDueDate") < today {
						return nil, fmt.Errorf("schedule: Phần còn lại %s dự kiến vào ngày nào?", vnd(v.Amount-amount))
					}
					rest = *v
					var err error
					rest.ID, err = id()
					if err != nil {
						return nil, err
					}
					rest.Amount -= amount
					rest.DueDate = s("remainingDueDate")
					v.Amount = amount
				}
				typ := "expense"
				if v.Direction == "in" {
					typ = "income"
				}
				d.Transactions = append(d.Transactions, finance.Transaction{Wallet: s("wallet"), ID: recordID, Type: typ, Amount: amount, Category: s("category"), Date: date, Note: "Theo lịch: " + v.Title})
				v.Status = "completed"
				v.CompletedAt = date
				v.LinkedTransactionID = recordID
				if partial {
					output = *v
					d.CashPlans = append(d.CashPlans, rest)
					break
				}
			}
			output = *v
			break
		}
	case "set_loan_due_date":
		for i := range d.Receivables {
			v := &d.Receivables[i]
			if v.ID == s("loanId") {
				v.DueDate = s("dueDate")
				output = *v
				break
			}
		}
	case "update_financial_preferences":
		p := &d.Preferences
		if args["expenseAlias"] != nil || args["expenseGroup"] != nil || args["forgetAlias"] != nil || args["confirmed"] != nil {
			return changeAlias(d, args)
		}
		if args["defaultWallet"] != nil || args["clearDefaultWallet"] != nil {
			if len(args) != 2 || !(finance.ValidWallet(s("defaultWallet")) || args["clearDefaultWallet"] == true) {
				return nil, fmt.Errorf("provide only a wallet nickname or clearDefaultWallet=true")
			}
			p.DefaultWallet = s("defaultWallet")
			output = *p
			break
		}
		pct, byRate := args["reservePercent"].(float64)
		if byRate {
			if pct < 0 || pct > 100 || pct != float64(int(pct)) || args["reserve"] != nil {
				return nil, fmt.Errorf("provide one reserve amount or percentage")
			}
			if args["monthlyIncome"] == nil && !p.PlanConfigured && p.MonthlyIncome == 0 {
				return nil, fmt.Errorf("monthly income required for percentage reserve")
			}
		}
		// A confirmed complete plan distinguishes deliberate zeros from an empty book.
		if args["monthlyIncome"] != nil && args["essentials"] != nil && (args["reserve"] != nil || byRate) {
			p.PlanConfigured = true
		}
		changed := false
		if _, ok := args["monthlyIncome"]; ok {
			p.SetMonthlyIncome(n("monthlyIncome"))
			changed = true
		}
		if _, ok := args["essentials"]; ok {
			p.Essentials = n("essentials")
			changed = true
		}
		if _, ok := args["reserve"]; ok {
			p.ReservePercent = 0
			p.Reserve = n("reserve")
			changed = true
		} else if byRate {
			p.ReservePercent = int(pct)
			p.Reserve = finance.PercentReserve(p.MonthlyIncome, int(pct))
			changed = true
		}
		if _, ok := args["strategy"]; ok {
			p.Strategy = s("strategy")
			changed = true
		}
		if !changed {
			return nil, fmt.Errorf("provide at least one preference")
		}
		output = *p
	case "correct_transaction":
		if args["confirmed"] != true {
			return nil, fmt.Errorf("explicit confirmation required")
		}
		for _, p := range d.CashPlans {
			if p.LinkedTransactionID == s("transactionId") {
				return nil, fmt.Errorf("linked cash plan transaction cannot be corrected separately")
			}
		}
		for i := range d.Transactions {
			v := &d.Transactions[i]
			if v.ID != s("transactionId") {
				continue
			}
			changed := false
			if _, ok := args["amount"]; ok {
				old := v.Spending()
				v.Amount = amount
				if err := adjustCard(d, v.CardID, v.Spending()-old); err != nil {
					return nil, err
				}
				changed = true
			}
			if _, ok := args["wallet"]; ok {
				v.Wallet = s("wallet")
				changed = true
			}
			if _, ok := args["category"]; ok {
				if v.RefundOf != "" && v.Category != s("category") {
					return nil, fmt.Errorf("bill: Hãy đổi danh mục trên khoản chi gốc để cập nhật cả tiền hoàn.")
				}
				v.Category = s("category")
				for j := range d.Transactions {
					if d.Transactions[j].RefundOf == v.ID {
						d.Transactions[j].Category = v.Category
					}
				}
				changed = true
			}
			if _, ok := args["date"]; ok {
				v.Date = date
				changed = true
			}
			if _, ok := args["note"]; ok {
				v.Note = s("note")
				changed = true
			}
			for j := range d.Receivables {
				l := &d.Receivables[j]
				if l.BillID != v.ID {
					continue
				}
				l.Date, l.Wallet = v.Date, v.Wallet
				if args["category"] != nil {
					l.Note = "Chia hóa đơn · " + v.Category
				}
			}
			if !changed {
				return nil, fmt.Errorf("provide at least one correction")
			}
			output = *v
			break
		}
	case "remove_duplicate_debt":
		if args["confirmed"] != true {
			return nil, fmt.Errorf("explicit confirmation required")
		}
		duplicateID, keepID := s("duplicateDebtId"), s("keepDebtId")
		if duplicateID == keepID {
			return nil, fmt.Errorf("distinct debt IDs required")
		}
		duplicateIndex, keepIndex := -1, -1
		for i, v := range d.Debts {
			if v.ID == duplicateID {
				duplicateIndex = i
			}
			if v.ID == keepID {
				keepIndex = i
			}
		}
		if duplicateIndex < 0 || keepIndex < 0 {
			return nil, fmt.Errorf("debt not found")
		}
		duplicate, keep := d.Debts[duplicateIndex], d.Debts[keepIndex]
		if duplicate.Origin != "opening_spent" || keep.Origin != "opening_spent" || duplicate.CashReceived != 0 || keep.CashReceived != 0 ||
			duplicate.Original != keep.Original || duplicate.Balance != keep.Balance || duplicate.APR != keep.APR || duplicate.CreatedAt != keep.CreatedAt || duplicate.DueDay != keep.DueDay ||
			duplicate.InterestFree != keep.InterestFree || duplicate.RepaymentType != keep.RepaymentType || duplicate.Minimum != keep.Minimum || duplicate.InterestDueDay != keep.InterestDueDay || duplicate.InterestExpected != keep.InterestExpected {
			return nil, fmt.Errorf("historical debts do not match")
		}
		if len(duplicate.Installments) > 0 || duplicate.PayoffTerms != nil || duplicate.FixedPlan != nil || duplicate.Kind == "card" || keep.Kind == "card" {
			return nil, fmt.Errorf("duplicate has additional contract data; reconcile manually")
		}
		for _, p := range d.Payments {
			if p.DebtID == duplicateID {
				return nil, fmt.Errorf("duplicate has linked payments; reconcile manually")
			}
		}
		for _, p := range d.Rollovers {
			if p.DebtID == duplicateID {
				return nil, fmt.Errorf("duplicate has linked rollovers; reconcile manually")
			}
		}
		d.Debts = append(d.Debts[:duplicateIndex], d.Debts[duplicateIndex+1:]...)
		output = map[string]any{"removedDebtId": duplicate.ID, "keptDebt": keep, "removedDuplicateBalance": duplicate.Balance}
	case "void_financial_record":
		if args["confirmed"] != true {
			return nil, fmt.Errorf("explicit confirmation required")
		}
		target := s("recordId")
		switch s("kind") {
		case "shared_bill", "transaction":
			for _, p := range d.CashPlans {
				if p.LinkedTransactionID == target {
					return nil, fmt.Errorf("linked cash plan transaction cannot be voided separately")
				}
			}
			if s("kind") == "shared_bill" {
				return voidSharedBill(d, target)
			}
			for _, r := range d.Receivables {
				if r.BillID == target {
					return nil, fmt.Errorf("bill: Đây là hóa đơn đã chia. Bạn muốn xóa cả hóa đơn và các khoản phải thu liên quan không?")
				}
			}
			for i, v := range d.Transactions {
				if v.ID == target {
					output = v
					if err := adjustCard(d, v.CardID, -v.Spending()); err != nil {
						return nil, err
					}
					d.Transactions = append(d.Transactions[:i], d.Transactions[i+1:]...)
					break
				}
			}
		case "transfer":
			for i, v := range d.Transfers {
				if v.ID == target {
					output = v
					d.Transfers = append(d.Transfers[:i], d.Transfers[i+1:]...)
					break
				}
			}
		case "payment":
			for i, v := range d.Payments {
				if v.ID == target {
					for j := range d.Debts {
						if d.Debts[j].ID == v.DebtID {
							d.Debts[j].Balance += v.Principal
							break
						}
					}
					output = v
					d.Payments = append(d.Payments[:i], d.Payments[i+1:]...)
					reopenDebtPlan(d, v.ID)
					break
				}
			}
		case "loan_receipt":
			for i := range d.Receivables {
				l := &d.Receivables[i]
				for j, v := range l.Receipts {
					if v.ID == target {
						output = v
						l.Receipts = append(l.Receipts[:j], l.Receipts[j+1:]...)
						break
					}
				}
				if output != nil {
					break
				}
			}
		case "phuong_entry":
			for i, v := range d.PhuongEntries {
				if v.ID == target {
					output = v
					d.PhuongEntries = append(d.PhuongEntries[:i], d.PhuongEntries[i+1:]...)
					break
				}
			}
		}
	default:
		return nil, fmt.Errorf("unknown write tool")
	}
	if output == nil {
		return nil, fmt.Errorf("record not found")
	}
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return output, nil
}

// Changes before the opening snapshot do not affect today's recorded cash.
func cashChangePreview(opening *finance.CashOpening, today string, old, next finance.Transaction) string {
	if opening == nil || opening.Date > today {
		return "Chưa có số dư đầu kỳ để đối chiếu."
	}
	movement := func(row finance.Transaction) float64 {
		return finance.CashMovement(finance.Data{Transactions: []finance.Transaction{row}}, opening.Date, today).Net
	}
	delta := movement(next) - movement(old)
	switch {
	case delta > 0:
		return "Số dư theo sổ tăng " + vnd(delta)
	case delta < 0:
		return "Số dư theo sổ giảm " + vnd(-delta)
	case old.Date < opening.Date && next.Date < opening.Date:
		return "Trước ngày chốt số dư " + opening.Date + ", số dư hiện tại không đổi."
	default:
		return "Số dư theo sổ không đổi."
	}
}

func correctionPreview(before, after finance.Data, v finance.Transaction, today string) string {
	var old finance.Transaction
	var refunded, shares float64
	for _, row := range before.Transactions {
		if row.ID == v.ID {
			old = row
		}
		if row.RefundOf == v.ID && row.Date <= today {
			refunded += row.Amount
		}
	}
	describe := func(t finance.Transaction) string {
		c := transactionReceipt(t, "correct_transaction", 0)
		text := fmt.Sprintf("%s · %s · %s", c.Title, t.Date, vnd(*c.Amount))
		if t.Wallet != "" {
			text += " · " + t.Wallet
		}
		return text
	}
	lines := []string{"Trước: " + describe(old), "Sau: " + describe(v)}
	if old.Note != v.Note {
		lines = append(lines, "Thay đổi ghi chú.")
	}
	for _, l := range after.Receivables {
		if l.BillID == v.ID {
			shares += l.Amount
		}
	}
	if shares > 0 {
		lines = append(lines, "Phần của bạn: "+vnd(v.Amount)+" · Tổng hóa đơn: "+vnd(v.Amount+shares)+" · Giữ nguyên phần người khác.")
	}
	if refunded > 0 {
		lines = append(lines, "Đã hoàn "+vnd(refunded)+" · Chi ròng sau sửa "+vnd(v.Amount-refunded))
	}
	if v.CardID != "" {
		for _, card := range after.Debts {
			if card.ID == v.CardID {
				lines = append(lines, "Dư nợ thẻ "+card.Name+" sau sửa "+vnd(debtBalanceAt(after, card, today))+" · Tiền mặt không đổi")
				break
			}
		}
	} else {
		lines = append(lines, cashChangePreview(after.CashOpening, today, old, v))
	}
	return strings.Join(lines, "\n")
}

// Simulate on the freshly decoded book only; never return free-form notes.
func deletionPreview(d finance.Data, name string, args map[string]any) (string, error) {
	fields := maps.Clone(args)
	fields["confirmed"] = true
	label := deletionLabel(d, name, args)
	today := time.Now().In(spendZone).Format(time.DateOnly)
	record, err := applyMCPWrite(&d, name, fields, "preview", today)
	if err != nil {
		return "", err
	}
	return deletionSummary(d, record, label, today)
}

func deletionLabel(d finance.Data, name string, args map[string]any) string {
	if name == "remove_duplicate_debt" {
		for _, v := range d.Debts {
			if v.ID == args["duplicateDebtId"] {
				return v.Name
			}
		}
	} else if args["kind"] == "loan_receipt" {
		for _, l := range d.Receivables {
			for _, r := range l.Receipts {
				if r.ID == args["recordId"] {
					return l.Borrower
				}
			}
		}
	}
	return ""
}

func deletionSummary(d finance.Data, record any, label, today string) (string, error) {
	switch v := record.(type) {
	case sharedBill:
		return v.deletionSummary(), nil
	case finance.Transaction:
		c := transactionReceipt(v, "void_financial_record", 0)
		text := fmt.Sprintf("Xóa %s · %s · %s", c.Title, v.Date, vnd(*c.Amount))
		if v.CardID != "" {
			for _, debt := range d.Debts {
				if debt.ID == v.CardID {
					text += fmt.Sprintf(" · Dư nợ thẻ %s sau xóa %s", debt.Name, vnd(debtBalanceAt(d, debt, today)))
					break
				}
			}
		} else {
			if v.Wallet != "" {
				text += " · Ví " + v.Wallet
			}
			text += "\n" + cashChangePreview(d.CashOpening, today, v, finance.Transaction{})
		}
		return text, nil
	case finance.Transfer:
		return fmt.Sprintf("Xóa chuyển từ %s sang %s · %s · %s · Phí %s", v.From, v.To, v.Date, vnd(float64(v.Amount)), vnd(float64(v.Fee))), nil
	case finance.Payment:
		for _, debt := range d.Debts {
			if debt.ID == v.DebtID {
				return fmt.Sprintf("Xóa lần trả %s · %s · Gốc %s · Lãi %s · Phí %s · Dư gốc sau xóa %s", debt.Name, v.Date, vnd(v.Principal), vnd(v.Interest), vnd(v.Fee), vnd(debtBalanceAt(d, debt, today))), nil
			}
		}
	case finance.LoanReceipt:
		return fmt.Sprintf("Xóa lần thu từ %s · %s · Gốc %s · Lãi %s", label, v.Date, vnd(v.Amount), vnd(v.Interest)), nil
	case finance.PhuongEntry:
		for _, g := range d.PhuongGroups {
			if g.ID == v.GroupID {
				return fmt.Sprintf("Xóa giao dịch phường %s · Kỳ %d · %s · %s", g.Name, v.Round, v.Date, vnd(v.Amount)), nil
			}
		}
	case finance.SavingsGoal:
		return fmt.Sprintf("Xóa mục tiêu %s · Bỏ dành riêng %s · Số dư không đổi", v.Name, vnd(v.Saved)), nil
	case map[string]any:
		if keep, ok := v["keptDebt"].(finance.Debt); ok {
			return fmt.Sprintf("Xóa khoản trùng %s · %s · %s · Giữ khoản %s", label, keep.CreatedAt, vnd(keep.Balance), keep.Name), nil
		}
	}
	return "", fmt.Errorf("cannot identify record for deletion")
}

func (a *server) mcpExtra(ctx context.Context, userID, name string, args map[string]any) (any, error) {
	if err := validateExtra(name, args); err != nil {
		return nil, err
	}
	if name == "edit_category" {
		args = maps.Clone(args)
		name = "manage_category"
		args["operation"], args["fromCategory"], args["toCategory"] = "rename", args["name"], args["newName"]
		if args["includeChildren"] == true {
			args["operation"] = "rename_branch"
		}
		delete(args, "name")
		delete(args, "newName")
		delete(args, "includeChildren")
	}
	if name == "create_category" {
		args = maps.Clone(args)
		name = "manage_category"
		args["operation"], args["fromCategory"] = "create", args["name"]
		delete(args, "name")
	}
	if name == "list_financial_records" || name == "estimate_debt_payoff" || name == "get_phuong_projection" {
		var raw []byte
		if err := a.db.QueryRowContext(ctx, "SELECT data FROM financial_states WHERE user_id=$1", userID).Scan(&raw); err != nil {
			return nil, fmt.Errorf("cannot load records")
		}
		d, err := finance.Decode(raw)
		if err != nil {
			return nil, err
		}
		return readMCPRecords(d, name, args)
	}
	if name == "manage_category" || name == "correct_transaction" || name == "void_financial_record" || name == "remove_duplicate_debt" || name == "manage_savings_goal" && args["operation"] == "delete" || name == "manage_investment" && (args["transactionId"] != nil || args["operation"] == "undo" || args["operation"] == "close") {
		if a.aiKey == "" || args["confirmed"] == nil {
			return nil, fmt.Errorf("explicit preview and confirmation required")
		}
		sign := func(rev int64) string {
			fields := maps.Clone(args)
			delete(fields, "confirmed")
			delete(fields, "previewRevision")
			delete(fields, "previewToken")
			return a.signAction(session{user: user{ID: userID}}, aiAction{Name: "mcp-" + name + "-preview", Args: fields, Revision: &rev})
		}
		if args["confirmed"] != true {
			var revision int64
			var raw []byte
			if err := a.db.QueryRowContext(ctx, "SELECT revision,data FROM financial_states WHERE user_id=$1", userID).Scan(&revision, &raw); err != nil {
				return nil, err
			}
			d, err := finance.Decode(raw)
			if err != nil {
				return nil, err
			}
			var preview string
			if name == "manage_investment" {
				today := time.Now().In(spendZone).Format(time.DateOnly)
				record, err := applyMCPWrite(&d, name, args, "preview", today)
				if err != nil {
					return nil, err
				}
				preview = investmentText(d, record.(finance.Investment), today)
			} else if name == "manage_category" {
				if err := checkCategoryRules(ctx, a.db, userID, args); err != nil {
					return nil, err
				}
				preview, err = changeCategory(&d, args, "preview")
			} else if name == "correct_transaction" {
				before := d
				d.Transactions = slices.Clone(d.Transactions)
				fields := maps.Clone(args)
				fields["confirmed"] = true
				today := time.Now().In(spendZone).Format(time.DateOnly)
				record, e := applyMCPWrite(&d, name, fields, "preview", today)
				if e != nil {
					return nil, e
				}
				if e = checkArchived(before, d); e != nil {
					return nil, e
				}
				preview = correctionPreview(before, d, record.(finance.Transaction), today)
			} else {
				preview, err = deletionPreview(d, name, args)
			}
			if err != nil {
				return nil, err
			}
			return map[string]any{"preview": preview, "previewRevision": revision, "previewToken": sign(revision), "saved": false}, nil
		}
		n, ok := args["previewRevision"].(float64)
		if !ok {
			return nil, fmt.Errorf("preview this change first")
		}
		expected := int64(n)
		token, _ := args["previewToken"].(string)
		if !hmac.Equal([]byte(token), []byte(sign(expected))) {
			return nil, fmt.Errorf("preview mismatch")
		}
		return a.writeMCP(ctx, userID, name, args, &expected)
	}
	return a.writeMCP(ctx, userID, name, args, nil)
}

func (a *server) writeMCP(ctx context.Context, userID, name string, args map[string]any, expected *int64) (any, error) {
	return a.writeWithTurn(ctx, userID, name, args, expected, nil, nil)
}

func (a *server) writeWithTurn(ctx context.Context, userID, name string, args map[string]any, expected *int64, turn *receiptTurn, action *aiAction) (any, error) {
	key, _ := args["requestKey"].(string)
	if len(key) < 8 || len(key) > 100 || strings.TrimSpace(key) != key {
		return nil, fmt.Errorf("invalid requestKey")
	}
	payload, _ := json.Marshal(args)
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(append([]byte(name+":"), payload...)))
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("cannot begin write")
	}
	defer tx.Rollback()
	commit := func(out any) (any, error) {
		if action != nil {
			if err := finishChatAction(ctx, tx, userID, *action); err != nil {
				return nil, fmt.Errorf("cannot save chat receipt: %w", err)
			}
		}
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit uncertain; retry with same requestKey")
		}
		return out, nil
	}
	var raw []byte
	var revision int64
	if err = tx.QueryRowContext(ctx, "SELECT revision FROM financial_states WHERE user_id=$1 FOR UPDATE", userID).Scan(&revision); err != nil {
		return nil, fmt.Errorf("cannot load financial state")
	}
	if claim, ok := ctx.Value(activeTurn{}).(activeTurn); ok {
		var valid bool
		if err := tx.QueryRowContext(ctx, "SELECT true FROM ai_chats WHERE id=$1 AND user_id=$2 AND turn_id=$3 AND turn_until>clock_timestamp() FOR UPDATE", claim.thread, userID, claim.token).Scan(&valid); err != nil {
			return nil, fmt.Errorf("chat turn expired")
		}
	}
	var storedFingerprint string
	var stored []byte
	err = tx.QueryRowContext(ctx, "SELECT fingerprint,result FROM mcp_write_receipts WHERE user_id=$1 AND request_key=$2", userID, key).Scan(&storedFingerprint, &stored)
	if err == nil {
		if fingerprint != storedFingerprint {
			return nil, fmt.Errorf("requestKey already used with different arguments")
		}
		return commit(json.RawMessage(stored))
	}
	if err != sql.ErrNoRows {
		return nil, fmt.Errorf("cannot check request receipt")
	}
	if expected != nil && revision != *expected {
		return nil, fmt.Errorf("state changed")
	}
	appendOnly := name == "record_transaction" || name == "record_transactions"
	// Only use validated revisions with current ledger and spending checkpoints.
	// An explicit wallet may change the wallet count; validate the whole book then.
	compact := false
	items, _ := args["items"].([]any)
	explicitWallet := args["wallet"] != nil || slices.ContainsFunc(items, func(item any) bool {
		row, _ := item.(map[string]any)
		return row["wallet"] != nil
	})
	if appendOnly && !explicitWallet {
		err = tx.QueryRowContext(ctx, `SELECT jsonb_build_object('version',s.data->'version','preferences',s.data->'preferences','budgets',s.data->'budgets','periodBudgets',s.data->'periodBudgets')
 FROM financial_states s JOIN ledger_checkpoint l USING(user_id)
 JOIN spend_index i USING(user_id)
 WHERE s.user_id=$1 AND s.revision=l.revision
 AND i.revision=s.revision AND i.path_version=4`, userID).Scan(&raw)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		compact = err == nil
	}
	if !compact {
		if err = tx.QueryRowContext(ctx, "SELECT data FROM financial_states WHERE user_id=$1", userID).Scan(&raw); err != nil {
			return nil, fmt.Errorf("cannot load financial state")
		}
	}
	previous, err := finance.Decode(raw)
	if err != nil {
		return nil, err
	}
	next := previous
	if !appendOnly {
		next, err = finance.Decode(raw)
		if err != nil {
			return nil, err
		}
	}
	recordID, err := id()
	if err != nil {
		return nil, fmt.Errorf("cannot generate record ID")
	}
	today := time.Now().In(time.FixedZone("ICT", 7*3600)).Format("2006-01-02")
	var record any
	if turn != nil {
		if err = turn.check(ctx, tx, userID, name, revision); err != nil {
			return nil, err
		}
	}
	if name == "restore_transaction" {
		deletionKey, _ := args["deletionKey"].(string)
		target, _ := args["transactionId"].(string)
		if turn != nil {
			deletionKey = turn.deletionKey
			if deletionKey == "" {
				deletionKey = turn.key("void_financial_record", revision-1)
			}
		}
		if args["confirmed"] != true || len(deletionKey) < 8 || len(deletionKey) > 100 || target == "" || len(target) > 100 {
			return nil, fmt.Errorf("confirmed undo requires the original deletion key and transaction ID")
		}
		record, err = restoreTransaction(ctx, tx, userID, deletionKey, target, revision, &next)
		if err != nil {
			return nil, fmt.Errorf("cannot restore: verify last deletion and unchanged book")
		}
	} else if name == stewardClose {
		links, _ := args["links"].([]stewardLink)
		record, err = linkPaidPlans(&next, links, today)
	} else if action != nil {
		record, err = applyChatWrite(&next, name, args, recordID, today)
	} else {
		if turn == nil {
			args = withExpenseDefaults(next.Preferences, name, args, today)
		}
		record, err = applyMCPWrite(&next, name, args, recordID, today)
	}
	if err != nil {
		return nil, err
	}
	if name == "manage_category" {
		if args["confirmed"] != true {
			return nil, fmt.Errorf("confirmation required")
		}
		if err = checkCategoryRules(ctx, tx, userID, args); err != nil {
			return nil, err
		}
	}
	if err = checkArchived(previous, next); err != nil {
		return nil, err
	}
	revision++
	var added []finance.Transaction
	from, to := previous, next
	update := "UPDATE financial_states SET data=$1,revision=$2,updated_at=now() WHERE user_id=$3"
	if appendOnly {
		added = next.Transactions[len(previous.Transactions):]
		from, to = finance.Data{}, finance.Data{Transactions: added}
		raw, err = json.Marshal(added)
		update = `UPDATE financial_states SET data=jsonb_set(data,'{transactions}',
          coalesce(nullif(data->'transactions','null'::jsonb),'[]'::jsonb) || $1::jsonb),
          revision=$2,updated_at=now() WHERE user_id=$3`
	} else {
		raw, err = json.Marshal(next)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot serialize state")
	}
	params := []any{raw, revision, userID}
	if compact {
		ids := make([]string, len(added))
		for i, row := range added {
			if row.CardID != "" || row.RefundOf != "" || row.Wallet != "" && row.Wallet != previous.Preferences.DefaultWallet {
				return nil, fmt.Errorf("unexpected linked transaction")
			}
			ids[i] = row.ID
		}
		// Check the remaining cross-record invariants without sending old
		// transactions to Go. IDs share a namespace with internal transfers.
		update += ` AND coalesce(jsonb_array_length(nullif(data->'transactions','null'::jsonb)),0) <= $4
 AND NOT (jsonb_path_query_array(data,'$.transactions[*].id') ?| $5::text[])
 AND NOT (jsonb_path_query_array(data,'$.transfers[*].id') ?| $5::text[])`
		params = append(params, finance.MaxRecords-len(added), ids)
	}
	written, err := tx.ExecContext(ctx, update, params...)
	if err != nil {
		return nil, fmt.Errorf("cannot update state")
	}
	if n, e := written.RowsAffected(); e != nil || n != 1 {
		return nil, fmt.Errorf("transaction limit or duplicate ID")
	}
	changes := financeStateChanges(from, to)
	if name == "manage_category" {
		changes = append(changes, journalChange{Kind: "category_change", Action: "updated", ID: recordID, Title: record.(string)})
	}
	for _, c := range changes {
		if _, err = tx.ExecContext(ctx, "INSERT INTO financial_journal (user_id,revision,event_type,action,record_id,title,amount) VALUES ($1,$2,$3,$4,$5,$6,$7)", userID, revision, c.Kind, c.Action, c.ID, c.Title, c.Amount); err != nil {
			return nil, fmt.Errorf("cannot write audit journal")
		}
	}
	source := "mcp:" + name
	if action != nil || turn != nil || expected != nil && name == "set_cash_opening" {
		source = "chat:" + name
	}
	if err = syncLedger(ctx, tx, userID, revision, previous, next, source, added); err != nil {
		return nil, fmt.Errorf("cannot post ledger: %w", err)
	}
	var receiptRows []finance.Transaction
	if len(next.Transactions) > len(previous.Transactions) {
		receiptRows = next.Transactions[len(previous.Transactions):]
	}
	alerts, err := spendAfterWrite(ctx, tx, userID, revision, previous, next, time.Now(), added, receiptRows)
	if err != nil {
		return nil, fmt.Errorf("cannot update spending totals: %w", err)
	}
	bill, isBill := record.(sharedBill)
	transaction, isTransaction := record.(finance.Transaction)
	debt, isDebt := record.(finance.Debt)
	if name == "void_financial_record" || name == "correct_transaction" || name == "update_debt" || name == "remove_duplicate_debt" {
		record = map[string]any{"affectedRecord": record, "reason": args["reason"], "operation": name}
	}
	result := map[string]any{"saved": true, "revision": revision, "record": record, "currency": "VND", "note": "Recorded only; no money transferred"}
	if len(alerts) > 0 {
		result["spendingAlerts"] = alerts
	}
	if isTransaction && (name == "record_card_purchase" || name == "record_refund" || name == "record_transaction" || name == "correct_transaction" || name == "void_financial_record" || name == "restore_transaction") {
		card := transactionReceipt(transaction, name, revision)
		if transaction.CardID != "" {
			for _, v := range next.Debts {
				if v.ID == transaction.CardID {
					card.Detail = fmt.Sprintf("Thẻ %s · Dư nợ %s · Tiền mặt không đổi", v.Name, vnd(debtBalanceAt(next, v, today)))
					if label := transaction.OriginalLabel(); label != "" {
						card.Detail += " · " + label
					}
					break
				}
			}
		}
		if name == "record_refund" {
			original, net := refundBalance(next, transaction.RefundOf)
			detail := "Chi gốc " + vnd(original.Amount) + " · Chi ròng " + vnd(net)
			if net == 0 {
				detail = "Đã hoàn đủ " + vnd(original.Amount) + " · Chi ròng " + vnd(0)
			}
			if card.Detail != "" {
				detail += " · " + card.Detail
			}
			card.Detail = detail
		}
		card.Rows = alerts
		result["card"] = card
		if name == "restore_transaction" {
			result["transactionIds"] = []string{transaction.ID}
		}
		if turn != nil {
			if err = turn.appendChat(ctx, tx, userID, card); err != nil {
				return nil, err
			}
		}
	}
	if isDebt && (name == "record_debt" || name == "update_debt" || name == "set_debt_installments") {
		quote := ""
		if hasInstallmentQuote(args) {
			quote, _ = installmentQuote(planArgs(debt, args))
			quote += "\nKỳ đầu dự kiến: " + debt.FixedPlan.FirstDueDate
		}
		debt.Balance = debtBalanceAt(next, debt, today)
		detail := strings.TrimSpace(debtReceiptTerms(debt, quote))
		if name == "record_debt" && debt.Origin == "new_cash" && debt.CashReceived < debt.Original {
			detail = fmt.Sprintf("Thực nhận: %s · Chênh lệch: %s\n%s", vnd(debt.CashReceived), vnd(debt.Original-debt.CashReceived), detail)
		}
		result["debtReceipt"] = "Đã ghi sổ · " + debt.Name + "\nDư gốc: " + vnd(debt.Balance) + "\n" + detail
		if args["minimumDue"] == nil {
			status := "Đã thêm khoản nợ"
			if name == "set_debt_installments" {
				status = "Đã lưu lịch trả góp"
			} else if name == "update_debt" {
				status = "Đã sửa khoản nợ"
			}
			result["card"] = financeCard{Version: 1, Type: "debt", Currency: "VND", Title: debt.Name,
				Status: status, Date: today, ID: debt.ID, Amount: &debt.Balance, Revision: revision,
				Detail: detail}
		}
	}
	if name == "set_card_statement" || (name == "record_debt" && args["minimumDue"] != nil) {
		for _, card := range next.Debts {
			if (name == "set_card_statement" && card.ID == args["debtId"]) || (name == "record_debt" && card.ID == recordID) {
				row, ok := finance.CardStatementFor(card, args["dueDate"].(string)[:7])
				if ok {
					result["debtReceipt"] = fmt.Sprintf("Đã lưu sao kê %s · %s\nDư nợ: %s · Tối thiểu: %s\nHạn: %s · Chưa ghi thanh toán", card.Name, row.Period, vnd(row.StatementBalance), vnd(row.MinimumDue), row.DueDate)
				}
				break
			}
		}
	}
	switch name {
	case stewardClose:
		message, _ := args["message"].(string)
		if err = stewardNote(ctx, tx, userID, strings.TrimSpace(closedPlansMessage(record.([]finance.CashPlan))+"\n\n"+message)); err != nil {
			return nil, fmt.Errorf("cannot save report")
		}
	case "set_budget":
		if period, _ := args["period"].(string); period == "day" || period == "week" {
			result["debtReceipt"] = "Đã đặt ngân sách " + budgetFrequency[period] + "\n" + strings.Join(budgetLines(record), "\n")
			break
		}
		result["debtReceipt"] = strings.TrimSpace("Đã đặt ngân sách tháng\n" + strings.Join(budgetLines(record), "\n") + "\n" + budgetPlanWarning(next))
	case "manage_investment":
		e := record.(finance.Investment)
		result["debtReceipt"] = "Đã lưu · " + investmentText(next, e, today)
		result["position"] = next.Positions(today)[e.Name]
	case "manage_savings_goal":
		g := record.(finance.SavingsGoal)
		if args["operation"] == "delete" {
			result["debtReceipt"] = "Đã xóa mục tiêu " + g.Name + ". Số dư không đổi."
		} else {
			card := savingsCard([]finance.SavingsGoal{g}, today)
			card.Title = g.Name
			card.Status = "Đã cập nhật mục tiêu"
			card.Rows = nil
			card.Detail = goalProgress(g, today) + " · Số dư không đổi."
			result["card"] = card
			result["debtReceipt"] = "Đã cập nhật mục tiêu " + g.Name + "\n" + goalProgress(g, today) + "\nSố dư không đổi."
		}
	case "manage_category":
		result["debtReceipt"] = "Đã lưu · " + record.(string)
	case "update_financial_preferences":
		if args["monthlyIncome"] != nil || args["essentials"] != nil || args["reserve"] != nil || args["reservePercent"] != nil {
			p := next.Preferences
			text := "Đã cập nhật kế hoạch hằng tháng"
			if args["monthlyIncome"] != nil {
				text += "\nThu nhập dự kiến: " + vnd(p.MonthlyIncome)
			}
			if args["essentials"] != nil {
				text += "\nSinh hoạt thiết yếu: " + vnd(p.Essentials)
			}
			if args["reserve"] != nil || args["reservePercent"] != nil || args["monthlyIncome"] != nil && p.ReservePercent > 0 {
				text += "\nDự phòng: " + vnd(p.Reserve)
				if p.ReservePercent > 0 {
					text += fmt.Sprintf(" (%d%% thu nhập)", p.ReservePercent)
				}
			}
			text += "\nChỉ cập nhật kế hoạch, không đổi số dư."
			if args["monthlyIncome"] != nil {
				text = strings.TrimSpace(text + "\n" + budgetPlanWarning(next))
			}
			result["debtReceipt"] = text
		} else if args["expenseAlias"] != nil {
			result["debtReceipt"] = "Đã lưu · " + aliasSummary(args)
		} else if args["clearDefaultWallet"] == true {
			result["debtReceipt"] = "Đã bỏ ví mặc định. Giao dịch cũ giữ nguyên."
		} else if args["defaultWallet"] != nil {
			result["debtReceipt"] = "Ví mặc định: " + next.Preferences.DefaultWallet + ". Chỉ áp dụng cho thu chi hôm nay khi bạn không nêu ví."
		}
	case "set_wallet_balance":
		result["debtReceipt"] = "Đã cập nhật " + args["wallet"].(string) + ": " + vnd(args["amount"].(float64)) + " · Không thay đổi số dư tổng."
	case "record_transfer":
		v := record.(finance.Transfer)
		changes := v.Postings()
		result["accountChanges"] = changes
		text := fmt.Sprintf("Đã ghi chuyển nội bộ · %s\n%s −%s · %s +%s\n", v.Date, v.From, vnd(float64(-changes[v.From])), v.To, vnd(float64(changes[v.To])))
		detail := "Tổng số dư không đổi."
		if v.Fee > 0 {
			detail = "Chỉ tính phí " + vnd(float64(v.Fee)) + " vào chi tiêu."
		}
		result["debtReceipt"] = text + detail
		amount := float64(v.Amount)
		result["card"] = financeCard{Version: 1, Type: "transfer", Currency: "VND", ID: v.ID, Revision: revision, Status: "Đã ghi chuyển nội bộ", Title: v.From + " → " + v.To, Date: v.Date, Amount: &amount, Detail: detail, Rows: alerts}
	case "void_financial_record":
		if isBill {
			result["debtReceipt"] = "Đã xóa hóa đơn · " + bill.Personal.Category + " · " + bill.Personal.Date + " và các khoản phải thu liên quan."
		}
	case "record_shared_expense":
		result["debtReceipt"] = "Đã chia hóa đơn · " + bill.Personal.Category + " · " + vnd(args["amount"].(float64)) + "\n" + bill.summary()
	case "set_phuong_contribution":
		result["debtReceipt"] = "Đã đổi mức góp · " + phuongRateText(record.(finance.PhuongGroup), int(args["round"].(float64)))
	case "record_loan_given", "record_loan_repayment", "set_loan_due_date":
		l := record.(finance.Receivable)
		left := loanProgress(l, today).Remaining
		text := "Đã ghi cho " + l.Borrower + " vay " + vnd(l.Amount) + " · " + l.Date
		if l.Origin == "opening" {
			text = "Đã ghi nợ từ trước: " + l.Borrower + " còn nợ " + vnd(left) + " · Không trừ ví"
		}
		if name == "record_loan_repayment" {
			r := l.Receipts[len(l.Receipts)-1]
			text = "Đã thu gốc từ " + l.Borrower + ": " + vnd(r.Amount)
			if l.BillID != "" {
				text = "Đã thu lại tiền ứng hộ từ " + l.Borrower + ": " + vnd(r.Amount)
			}
			if r.Interest > 0 {
				text = fmt.Sprintf("Đã thu từ %s: %s\nGốc %s · Lãi %s", l.Borrower, vnd(r.Amount+r.Interest), vnd(r.Amount), vnd(r.Interest))
			}
			text += " · Còn phải thu " + vnd(left)
		}
		if name == "set_loan_due_date" {
			text = "Đã cập nhật khoản cho " + l.Borrower + " vay · Còn phải thu " + vnd(left)
			if l.BillID != "" {
				text = "Đã cập nhật hạn thu tiền ứng hộ từ " + l.Borrower + " · Còn phải thu " + vnd(left)
			}
		}
		if l.DueDate != "" && left > 0 {
			text += " · Hạn " + l.DueDate
		}
		result["debtReceipt"] = text
	case "reconcile_debt_balance":
		r := record.(finance.DebtReconciliation)
		for _, v := range next.Debts {
			if v.ID != r.DebtID {
				continue
			}
			detail := fmt.Sprintf("Dư gốc trước: %s · Còn: %s", vnd(r.Before), vnd(r.After))
			if r.TotalPeriods > 0 {
				detail += fmt.Sprintf("\nTheo sao kê: đã trả %d/%d kỳ · Còn %d kỳ\nKỳ tới %s · %s", r.PaidPeriods, r.TotalPeriods, r.TotalPeriods-r.PaidPeriods, r.NextDueDate, vnd(r.NextAmount))
			}
			detail += "\nKhông ghi thanh toán, số dư tiền không đổi."
			result["debtReceipt"] = fmt.Sprintf("Đã đối soát %s · %s\n%s", v.Name, r.AsOf, detail)
			result["card"] = financeCard{Version: 1, Type: "debt", Currency: "VND", Title: v.Name,
				Status: "Đã đối soát dư gốc", Date: r.AsOf, ID: v.ID, Amount: &r.After, Revision: revision, Detail: detail}
			break
		}
	case "record_debt_payment":
		payment := record.(finance.Payment)
		snapshot := currentDebts(next, today)
		for _, v := range snapshot.Debts {
			if v.ID == payment.DebtID {
				if action != nil && payment.CardMethod != "rollover" {
					var parts []string
					if payment.Principal > 0 {
						parts = append(parts, "Gốc "+vnd(payment.Principal))
					}
					if payment.Interest > 0 {
						parts = append(parts, "Lãi "+vnd(payment.Interest))
					}
					if payment.Fee > 0 {
						parts = append(parts, "Phí "+vnd(payment.Fee))
					}
					detail := strings.Join(parts, " · ")
					if payment.Note != "" && slices.Contains(action.Preview, payment.Note) {
						detail += " (tạm tính)"
					}
					balance := "Đã trả hết gốc"
					if v.Balance > 0 {
						balance = "Dư gốc còn " + vnd(v.Balance)
					}
					if len(parts) > 1 {
						balance = "Tổng " + vnd(payment.Principal+payment.Interest+payment.Fee) + " · " + balance
					}
					result["debtReceipt"] = fmt.Sprintf("Đã ghi trả %s · %s\n%s\n%s", v.Name, payment.Date, detail, balance)
					break
				}
				result["debtReceipt"] = fmt.Sprintf("Đã ghi trả %s · %s\nGốc %s · Lãi %s · Phí %s\nDư gốc còn %s", v.Name, payment.Date, vnd(payment.Principal), vnd(payment.Interest), vnd(payment.Fee), vnd(v.Balance))
				cost := paymentsByDebt(snapshot.Payments)[v.ID]
				if payment.CardMethod == "rollover" {
					result["debtReceipt"] = fmt.Sprintf("Đã ghi phí đáo thẻ %s · %s · %s\nDư gốc không đổi: %s", v.Name, payment.Date, vnd(payment.Fee), vnd(v.Balance))
				}
				result["debtReceipt"] = result["debtReceipt"].(string) + fmt.Sprintf("\nChi phí đã trả %s · Lãi %s · Phí %s", vnd(cost.Total), vnd(cost.Interest), vnd(cost.Fees))
				if progress := paymentProgress(v, payment, snapshot.Payments); progress != "" {
					result["debtReceipt"] = result["debtReceipt"].(string) + "\n" + progress
				}
				if rate := debtRate(v); rate != "" && (v.Balance > 0 || v.APR > 0) {
					result["debtReceipt"] = result["debtReceipt"].(string) + "\n" + rate
				}
				if summary := planSummary(v, cost); summary != "" {
					result["debtReceipt"] = result["debtReceipt"].(string) + "\n" + summary
				}
				break
			}
		}
		if closed := closedDebtPlan(next, payment.ID); closed != "" && result["debtReceipt"] != nil {
			result["debtReceipt"] = result["debtReceipt"].(string) + "\n" + closed
		}
	case "create_cash_plan", "cancel_cash_plan":
		if rows, ok := record.([]finance.CashPlan); ok {
			verb := "Đã lên lịch " + vnd(rows[0].Amount) + "/kỳ ·"
			if name == "cancel_cash_plan" {
				verb = "Đã hủy lịch"
			}
			result["debtReceipt"] = verb + " " + rows[0].Title + " · " + seriesSummary(rows, args)
		} else {
			plan := record.(finance.CashPlan)
			verb := "Đã lên lịch dự chi "
			if plan.Direction == "in" {
				verb = "Đã lên lịch dự thu "
			}
			if name == "cancel_cash_plan" {
				verb = "Đã hủy lịch "
			}
			result["debtReceipt"] = verb + plan.Title + " · " + vnd(plan.Amount) + " · " + plan.DueDate + " · Số dư không đổi."
		}
		if notice := scheduleChangeNotice(previous, next, time.Now()); notice != "" {
			result["debtReceipt"] = result["debtReceipt"].(string) + "\n" + notice
		}
	case "settle_cash_plan":
		result["transactionIds"] = []string{recordID}
		if args["partial"] == true {
			v := record.(finance.CashPlan)
			rest := next.CashPlans[len(next.CashPlans)-1]
			result["remainingPlan"] = rest
			result["debtReceipt"] = "Đã ghi một phần " + v.Title + " · " + vnd(v.Amount) + "\n" + remainingPlanText(rest)
		}
	case "record_transaction", "record_card_purchase", "record_refund":
		result["transactionIds"] = []string{record.(finance.Transaction).ID}
	case "record_transactions":
		var ids []string
		for _, row := range record.([]any) {
			ids = append(ids, row.(finance.Transaction).ID)
		}
		result["transactionIds"] = ids
	case "correct_transaction":
		result["transactionIds"] = []any{args["transactionId"]}
	}
	if action != nil && action.ImportSummary != "" {
		result["importSummary"] = "Đã ghi " + action.ImportSummary
	}
	if action != nil && len(action.StatementRefs) > 0 {
		ids, ok := result["transactionIds"].([]string)
		if !ok || len(ids) != len(action.StatementRefs) || (name != "record_transaction" && name != "record_transactions") {
			return nil, fmt.Errorf("invalid statement references")
		}
		for i, ref := range action.StatementRefs {
			if ref == "" {
				continue
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO statement_refs(user_id,ref_hash,transaction_id) VALUES($1,$2,$3)", userID, ref, ids[i]); err != nil {
				return nil, fmt.Errorf("cannot link statement reference")
			}
		}
	}
	raw, err = json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("cannot serialize receipt")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO mcp_write_receipts(user_id,request_key,fingerprint,result) VALUES($1,$2,$3,$4)", userID, key, fingerprint, raw); err != nil {
		return nil, fmt.Errorf("cannot store receipt")
	}
	return commit(result)
}

func readMCPRecords(d finance.Data, name string, args map[string]any) (any, error) {
	if name == "get_phuong_projection" {
		for _, g := range d.PhuongGroups {
			if g.ID == args["groupId"] {
				round := int(args["round"].(float64))
				if round < 1 || round > 520 || (g.Rounds > 0 && round > g.Rounds) || g.StartDate == "" {
					return nil, fmt.Errorf("unknown round or anchor")
				}
				day, err := phuongDate(g, round, time.FixedZone("ICT", 7*3600))
				if err != nil {
					return nil, err
				}
				return map[string]any{"groupId": g.ID, "round": round, "date": day.Format("2006-01-02"), "status": g.Status, "projection": phuongProjectRound(g, phuongThrough(d.PhuongEntries, time.Now().In(spendZone).Format(time.DateOnly)), round)}, nil
			}
		}
		return nil, fmt.Errorf("phuong group not found")
	}
	if name == "estimate_debt_payoff" {
		today := time.Now().In(spendZone).Format(time.DateOnly)
		for _, debt := range currentDebts(d, today).Debts {
			if debt.ID == args["debtId"] {
				return finance.EstimatePayoff(debt, args), nil
			}
		}
		return nil, fmt.Errorf("debt not found")
	}
	var records any
	needle, _ := args["query"].(string)
	needle = searchText(needle)
	switch args["kind"] {
	case "investment":
		today := time.Now().In(spendZone).Format(time.DateOnly)
		return investmentReport(d, needle, today), nil
	case "card_costs", "loan_costs":
		from, _ := args["fromDate"].(string)
		to, _ := args["toDate"].(string)
		today := time.Now().In(spendZone).Format(time.DateOnly)
		if to == "" || to > today {
			to = today
		}
		if from > to {
			return nil, fmt.Errorf("no recorded future payments")
		}
		rows := financingCosts(d, args["kind"] == "card_costs", needle, from, to)
		return map[string]any{"records": rows, "currency": "VND", "fromDate": from, "toDate": to}, nil
	case "debt":
		asOf := time.Now().In(spendZone)
		d = currentDebts(d, asOf.Format(time.DateOnly))
		type listedDebt struct {
			principalBreakdown
			Progress   *statementView `json:"installmentStatement,omitempty"`
			Reconcile  bool           `json:"requiresReconciliation,omitempty"`
			CanReplace bool           `json:"canReplaceExpiredPlan,omitempty"`
			finance.Debt
			paymentTotals
			*planBalance
			Rate     string `json:"annualRateLabel,omitempty"`
			RateNote string `json:"planRateNote,omitempty"`
			Schedule string `json:"scheduleSummary,omitempty"`
		}
		rows := make([]listedDebt, 0, len(d.Debts))
		paid := paymentsByDebt(d.Payments)
		principal := principalByDebt(d)
		for _, v := range d.Debts {
			if needle != "" && !strings.Contains(searchText(v.Name), needle) && !strings.Contains(searchText(v.Lender), needle) {
				continue
			}
			i := len(rows)
			rows = append(rows, listedDebt{Debt: v, Progress: installmentStatement(v)})
			rows[i].paymentTotals = paid[v.ID]
			rows[i].principalBreakdown = principal[v.ID]
			if !expiredPlan(v, asOf) {
				rows[i].planBalance = remainingPlan(v, paid[v.ID])
				if rows[i].planBalance != nil {
					rows[i].RateNote = planRateNote(v)
				}
			} else if v.Statement == nil && v.Kind != "card" && v.RepaymentType == "installment" && v.InterestExpected == 0 {
				rows[i].CanReplace = true
			}
			rows[i].Reconcile = v.Balance > 0 && (v.StatementEnded(asOf) || v.FixedPlan != nil || len(v.Installments) > 0) && rows[i].planBalance == nil
			rows[i].Rate = debtRate(v)
			if len(v.Installments) > 0 {
				rows[i].Schedule = scheduleTerms(v)
			}
		}
		records = rows
	case "wallet":
		records = d.WalletBalances(time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly))
	case "transfer":
		records = d.Transfers
	case "receivable":
		type listedLoan struct {
			finance.Receivable
			loanTotals
			AsOf string `json:"asOf"`
		}
		today := time.Now().In(spendZone).Format(time.DateOnly)
		rows := make([]listedLoan, 0, len(d.Receivables))
		for _, l := range d.Receivables {
			if needle != "" && !strings.Contains(searchText(l.Borrower), needle) {
				continue
			}
			rows = append(rows, listedLoan{l, loanProgress(l, today), today})
		}
		records = rows
	case "transaction":
		if len(args) > 1 {
			return searchTransactions(d, args)
		}
		records = transactionRows(d.Transactions[max(0, len(d.Transactions)-100):], d)
	case "cash_plan":
		from, _ := args["fromDate"].(string)
		to, _ := args["toDate"].(string)
		query, _ := args["query"].(string)
		query = searchText(query)
		kind, _ := args["direction"].(string)
		direction := map[string]string{"expense": "out", "income": "in"}[kind]
		plans := []finance.CashPlan{}
		for _, p := range d.CashPlans {
			if p.DueDate < from || to != "" && p.DueDate > to ||
				args["amount"] != nil && args["amount"] != p.Amount ||
				direction != "" && direction != p.Direction ||
				query != "" && !strings.Contains(searchText(p.Title), query) {
				continue
			}
			plans = append(plans, p)
		}
		records = plans
	case "phuong_group":
		records = d.PhuongGroups
	case "rollover":
		records = d.Rollovers
	case "payment":
		records = d.Payments
	case "phuong_entry":
		records = d.PhuongEntries
	case "category":
		return map[string]any{"records": categoryCatalog(d), "defaults": defaultGroups, "personal": personalCategories(d)}, nil
	case "preferences":
		records = d.Preferences
	case "budget":
		records = d.Budgets
		if len(d.PeriodBudgets) > 0 {
			records = map[string]any{"monthly": d.Budgets, "dayAndWeek": d.PeriodBudgets}
		}
	}
	return map[string]any{"records": records, "currency": "VND", "note": "Recorded data only; transaction list limited to last 100 stored entries"}, nil
}
