package main

import (
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"testing"
	"time"
)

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
