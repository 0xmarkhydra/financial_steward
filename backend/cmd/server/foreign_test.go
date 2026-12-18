package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"strings"
	"testing"
	"time"
)

func TestSettlement(t *testing.T) {
	const input = "Ăn trưa 25 USD"
	guard := func(messages ...aiMessage) (string, string) {
		call := aiCall{Name: "record_transaction", Arguments: `{"type":"expense","amount":650000,"category":"Ăn trưa"}`}
		issue := settlementGuard(&call, messages, false, "")
		return issue, call.Arguments
	}
	for _, q := range []string{input, "nhận 25 USDT", "mua 0,05 BTC", "mua 25 USD, thực trừ 650k", "thanh toán 2 ETH", "chi 10 đô", "ăn trưa 25 USD, thực nhận 650k", "chi 25 USD và 50 USD, thực trừ 650k", "ăn 25 USD, thực trừ 640k", "ăn 25 USD, chưa trừ 650k", "chi 25 USD, tỷ giá 650k", "ăn 25 USD, thực trừ 650k?"} {
		if issue, _ := guard(aiMessage{"user", q}); issue == "" {
			t.Fatal(q)
		}
	}
	for _, msgs := range [][]aiMessage{
		{{"user", input + ", ngân hàng trừ 650.000 ₫"}},
		{{"user", input}, {"assistant", askSettlement}, {"user", "Thực trừ 650k"}},
		{{"user", input}, {"assistant", askSettlement}, {"user", "650k"}},
	} {
		issue, raw := guard(msgs...)
		if issue != "" {
			t.Fatal(issue, raw)
		}
		var args map[string]any
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			t.Fatal(err)
		}
		args["requestKey"] = "fx-review"
		d := finance.Empty()
		if _, err := applyMCPWrite(&d, "record_transaction", args, "purchase", "2026-12-01"); err != nil {
			t.Fatal(err)
		}
		row := d.Transactions[0]
		if row.OriginalAmount != "25" || row.OriginalCurrency != "USD" || row.Spending() != 650000 || !strings.Contains(row.OriginalLabel(), "26000,00") {
			t.Fatal(row)
		}
	}
}

func TestAssetValue(t *testing.T) {
	now := time.Date(2026, 12, 15, 19, 0, 0, 0, time.UTC)
	for q, want := range map[string]string{"Tính thử 25 USD tỷ giá 26.000 ₫": "650.000", "0,0005 BTC giá 2 tỷ": "1.000.000"} {
		if got := valueQuestion(q, now); !strings.Contains(got, want) || !strings.Contains(got, "16/12/2026") {
			t.Fatal(q, got)
		}
	}
	for _, bad := range []string{"NaN", "-1", "1e5", "1/3", "0", "1.003"} {
		if _, ok := finance.ValueVND("USD", bad, "1000"); ok {
			t.Fatal(bad)
		}
	}
	if n, ok := finance.ValueVND("ETH", "0.0000000000000005", "100000000000000"); !ok || n != 0 {
		t.Fatal(n, ok)
	}
	if n, ok := finance.ValueVND("USD", "0.1", "25005"); !ok || n != 2501 {
		t.Fatal(n, ok)
	}
}
