package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

func TestDebtMemorySeparatesCashFromReconciledPrincipal(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Kind: "bank", Original: 30000000, Balance: 29001270, CreatedAt: "2026-11-01"}}
	d.DebtReconciliations = []finance.DebtReconciliation{{DebtID: "loan", AsOf: "2026-12-23", Before: 30000000, After: 29501270}}
	d.Payments = []finance.Payment{{DebtID: "loan", Date: "2027-01-01", Principal: 500000, Interest: 200000, Fee: 50000}}
	for _, tc := range []struct {
		day                   string
		paid, reduction, cost float64
	}{
		{"2026-12-22", 0, 0, 0},
		{"2026-12-23", 0, 498730, 0},
		{"2027-01-01", 500000, 498730, 250000},
	} {
		now, _ := time.Parse(time.DateOnly, tc.day)
		var memory struct{ VerifiedDebts []map[string]any }
		if err := json.Unmarshal([]byte(verifiedDebtMemory(d, now)), &memory); err != nil || len(memory.VerifiedDebts) != 1 {
			t.Fatal(err, memory)
		}
		row := memory.VerifiedDebts[0]
		if row["principalPaidRecorded"] != tc.paid || row["nonCashPrincipalReduction"] != tc.reduction || row["financingCostPaid"] != tc.cost || row["balance"] != 30000000-tc.paid-tc.reduction {
			t.Fatal(tc, row)
		}
	}
}

func TestDebtMemoryUsesDueDayEffectiveAtDate(t *testing.T) {
	d := finance.Empty()
	d.Debts = []finance.Debt{{ID: "loan", Name: "Loan", Kind: "bank", Original: 30000000, Balance: 30000000, DueDay: 1, CreatedAt: "2026-11-01", RepaymentType: "installment", DueDayHistory: []finance.DueDayChange{{FromMonth: "2026-11", Day: 21}, {FromMonth: "2027-01", Day: 1}}}}
	for _, tc := range []struct {
		date string
		day  float64
	}{{"2026-12-23", 21}, {"2027-01-02", 1}} {
		date, _ := time.Parse(time.DateOnly, tc.date)
		var memory struct {
			Debts []map[string]any `json:"verifiedDebts"`
		}
		if err := json.Unmarshal([]byte(verifiedDebtMemory(d, date)), &memory); err != nil || len(memory.Debts) != 1 {
			t.Fatalf("invalid memory: %+v %v", memory, err)
		}
		if memory.Debts[0]["dueDay"] != tc.day {
			t.Errorf("%s: got due day %v, want %v", tc.date, memory.Debts[0]["dueDay"], tc.day)
		}
	}
}
