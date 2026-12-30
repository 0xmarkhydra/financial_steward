package main

import (
	"financialsteward/backend/internal/finance"
	"testing"
)

func TestInvestmentRecoveryReturnsPrincipalThenProfit(t *testing.T) {
	d := finance.Empty()
	day := "2026-12-28"
	if _, err := changeInvestment(&d, finance.Investment{ID: "i", Name: "Crypto", Operation: "invest", Date: day, Wallet: "cash", Amount: 9500000}, map[string]any{}, day); err != nil {
		t.Fatal(err)
	}
	e, err := changeInvestment(&d, finance.Investment{ID: "r", Name: "Crypto", Operation: "recover", Date: day, Wallet: "cash", Amount: 9721588}, map[string]any{}, day)
	if err != nil {
		t.Fatal(err)
	}
	p := d.Positions(day)["Crypto"]
	if p.Remaining != 0 || p.Profit != 221588 || e.(finance.Investment).Amount != 9721588 {
		t.Fatalf("position=%+v entry=%+v", p, e)
	}
}

func TestInvestmentCashAndUndo(t *testing.T) {
	d := finance.Empty()
	day := "2026-12-28"
	d.CashOpening = &finance.CashOpening{Date: day, Amount: 12000000}
	d.Preferences.DefaultWallet = "VCB"
	write := func(op string, n float64, more map[string]any) finance.Position {
		t.Helper()
		args := map[string]any{"requestKey": "investment-test", "operation": op, "name": "Crypto"}
		if n >= 0 {
			args["amount"] = n
		}
		for k, v := range more {
			args[k] = v
		}
		key, err := id()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := applyMCPWrite(&d, "manage_investment", args, key, day); err != nil {
			t.Fatal(err)
		}
		if !reconciles(d, postings(d)) {
			t.Fatal("ledger mismatch", op)
		}
		return d.Positions(day)["Crypto"]
	}
	write("invest", 9500000, nil)
	p := write("recover", 3000000, nil)
	if p.Remaining != 6500000 || p.Profit != 0 || *finance.CurrentCash(d, day) != 5500000 || len(d.SpendingTransactions()) != 0 || d.Investments[1].Wallet != "VCB" {
		t.Fatal(p)
	}
	p = write("close", 6721588, nil)
	if !p.Closed || p.Profit != 221588 || *finance.CurrentCash(d, day) != 12221588 {
		t.Fatal(p)
	}
	write("undo", -1, nil)
	write("recover", 200000, map[string]any{"interest": float64(200000)})
	write("fee", 10000, nil)
	p = write("close", 6000000, nil)
	if p.Profit != -310000 || *finance.CurrentCash(d, day) != 11690000 {
		t.Fatal(p)
	}
	d = finance.Empty()
	d.Transactions = []finance.Transaction{{ID: "old", Type: "expense", Category: "Crypto", Date: day, Amount: 9500000}}
	write("invest", -1, map[string]any{"transactionId": "old"})
	if len(d.Transactions) != 0 || finance.CashMovement(d, day, day).Net != -9500000 {
		t.Fatal(d)
	}
	write("undo", -1, nil)
	if len(d.Transactions) != 1 || len(d.Investments) != 0 {
		t.Fatal(d)
	}
	if write("recover", 9721588, nil).Known {
		t.Fatal("invented capital")
	}
	if write("opening", 9500000, nil).Profit != 221588 || finance.CashMovement(d, day, day).Net != 221588 {
		t.Fatal(d)
	}
}
