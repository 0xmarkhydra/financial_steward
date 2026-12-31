package main

import (
	"strings"
	"testing"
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
