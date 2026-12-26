package main

import (
	"context"
	"time"
)

func spendTool() map[string]any {
	return map[string]any{"name": "query_spending", "description": "Use view=items for the eight expenses per page and refunds by date, optionally filtered by category or branch. For items or budgets, repeat period, category and view with page=card.spendNext when present. Total covers the entire filtered period. For figures only; for advice on overspending use analyze_spending_behavior instead. For category budgets and remaining or overspent amounts use view=budgets with period=day, week or month and optional category. A weekly budget also returns the expected need for the remaining days from earlier weeks and what is left to spend freely. Repeat those figures, never invent them. Never add parent and child budgets. Otherwise read actual expense total and active reminder limit for a period in Vietnam. Filter by a category or any named level of its hierarchy, or a specific branch such as Ăn ngoài > Đồ uống. Use that branch for drinks at a café, not for drinks of unknown location. Omit category for all expenses. Never returns notes.", "annotations": map[string]any{"readOnlyHint": true}, "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"page": map[string]any{"type": "integer", "minimum": 1, "maximum": 100000}, "view": map[string]any{"type": "string", "enum": []string{"budgets", "items"}}, "period": map[string]any{"type": "string", "enum": []string{"day", "yesterday", "week", "last_week", "month", "last_month"}}, "category": map[string]any{"type": "string", "maxLength": 100}}, "required": []string{"period"}, "additionalProperties": false}}
}
func (a *server) querySpending(ctx context.Context, owner string, args map[string]any) any {
	bad := func() any { return mcpToolResult(map[string]any{"error": "Invalid period or category"}, true) }
	cmd, ok := spendingQuery(args)
	if !ok {
		return bad()
	}
	p, key, op := cmd.period, cmd.key, cmd.op
	now := time.Now()
	msg, card, err := a.spendReply(ctx, owner, cmd, now)
	if err != nil {
		return mcpToolResult(map[string]any{"error": "Cannot read spending"}, true)
	}
	start, end := spendRange(now, p)
	if op == "budgets" {
		return cardResult("query_spending", map[string]any{"from": start, "to": end, "category": key, "summary": msg, "card": card, "currency": "VND"}, nil)
	}
	return cardResult("query_spending", map[string]any{"from": start, "to": end, "category": key, "expense": *card.Amount, "currency": "VND", "summary": msg, "card": card}, nil)
}

func spendingQuery(args map[string]any) (spendCommand, bool) {
	p, _ := args["period"].(string)
	if spendPeriod[p] == "" {
		return spendCommand{}, false
	}
	op := "query"
	if v, ok := args["view"]; ok {
		if v != "items" && (v != "budgets" || budgetFrequency[p] == "") {
			return spendCommand{}, false
		}
		op = v.(string)
	}
	var page int
	if raw, exists := args["page"]; exists {
		n, ok := raw.(float64)
		if !ok || op == "query" || n < 1 || n > 100000 || n != float64(int(n)) {
			return spendCommand{}, false
		}
		page = int(n)
	}
	var key string
	for k, v := range args {
		if k == "period" || k == "view" || k == "page" {
			continue
		}
		s, ok := v.(string)
		var valid bool
		key, valid = spendFilterKey(s)
		if k != "category" || !ok || !valid {
			return spendCommand{}, false
		}
	}
	return spendCommand{op: op, period: p, key: key, page: page}, true
}
