package main

import (
	"strings"
	"testing"

	"financialsteward/backend/internal/finance"
)

func TestScanSourcesDropsRecipientAsWallet(t *testing.T) {
	items := []scanItem{{Amount: 52000, Counterparty: "COM TAM"}, {Amount: 620000, Counterparty: "DO THI LAN"}}
	call := aiCall{Name: "record_transactions", Arguments: `{"items":[{"amount":52000,"wallet":"Đỗ Thị Lan","sourceImage":1},{"amount":620000,"wallet":"Tiền mặt","sourceImage":2}]}`}
	sources := scanSources(&call, 2, items...)
	if len(sources) != 2 || sources[0] != 1 || sources[1] != 2 {
		t.Fatalf("sources %v", sources)
	}
	if strings.Contains(call.Arguments, "Lan") || !strings.Contains(call.Arguments, "Tiền mặt") {
		t.Fatalf("wallets: %s", call.Arguments)
	}
}

func TestBookedLike(t *testing.T) {
	book := []finance.Transaction{{Date: "2026-12-31", Type: "expense", Amount: 38000, Category: "Ăn uống"}}
	for args, want := range map[string]bool{
		`{"date":"2026-12-31","type":"expense","amount":38000}`:             true,
		`{"items":[{"date":"2026-12-31","type":"expense","amount":38000}]}`: true,
		`{"date":"2026-12-30","type":"expense","amount":38000}`:             false,
		`{"date":"2026-12-31","type":"income","amount":38000}`:              false,
	} {
		name := "record_transaction"
		if strings.Contains(args, "items") {
			name = "record_transactions"
		}
		if got := bookedLike(&aiCall{Name: name, Arguments: args}, book); (got != "") != want {
			t.Errorf("%s: %q", args, got)
		}
	}
}
