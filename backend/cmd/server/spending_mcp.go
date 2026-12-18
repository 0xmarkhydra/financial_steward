package main

import (
	"context"
	"time"
)

func spendTool() map[string]any {
	return map[string]any{"name": "query_spending", "description": "Read actual expense total and active reminder limit for a period in Vietnam. Filter by a category or any named level of its hierarchy, or a specific branch such as Ăn ngoài > Đồ uống. Use that branch for drinks at a café, not for drinks of unknown location. Omit category for all expenses. Never returns notes.", "annotations": map[string]any{"readOnlyHint": true}, "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"period": map[string]any{"type": "string", "enum": []string{"day", "yesterday", "week", "month", "last_month"}}, "category": map[string]any{"type": "string", "maxLength": 100}}, "required": []string{"period"}, "additionalProperties": false}}
}
func (a *server) querySpending(ctx context.Context, owner string, args map[string]any) any {
	bad := func() any { return mcpToolResult(map[string]any{"error": "Invalid period or category"}, true) }
	p, _ := args["period"].(string)
	if spendPeriod[p] == "" {
		return bad()
	}
	var key string
	for k, v := range args {
		if k == "period" {
			continue
		}
		s, ok := v.(string)
		var valid bool
		key, valid = spendFilterKey(s)
		if k != "category" || !ok || !valid {
			return bad()
		}
	}
	now := time.Now()
	msg, card, err := a.spendReply(ctx, owner, spendCommand{"query", p, key, 0}, now)
	if err != nil {
		return mcpToolResult(map[string]any{"error": "Cannot read spending"}, true)
	}
	start, end := spendRange(now, p)
	return cardResult("query_spending", map[string]any{"from": start, "to": end, "category": key, "expense": *card.Amount, "currency": "VND", "summary": msg, "card": card}, nil)
}
