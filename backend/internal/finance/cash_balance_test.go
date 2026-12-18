package finance
import "testing"
func TestOpeningCashAndDebtOrigin(t *testing.T) {
 d:=Empty()
 if CurrentCash(d,"2026-12-12")!=nil {t.Fatal("unknown must stay null")}
 d.CashOpening=&CashOpening{Date:"2026-12-12",Amount:1000000}
 d.Debts=[]Debt{{Origin:"opening_spent",Balance:50000000,CreatedAt:"2026-12-12"},{Origin:"opening_remaining",Balance:50000000,CreatedAt:"2026-12-12"},{Origin:"non_cash",Balance:50000000,CreatedAt:"2026-12-12"},{Origin:"new_cash",CashReceived:40000000,CreatedAt:"2026-12-12"}}
 d.Payments=[]Payment{{Date:"2026-12-12",Interest:1500000}}
 d.Transactions=[]Transaction{{Type:"income",Amount:9000000,Date:"2026-12-11"},{Type:"expense",Amount:8000000,Date:"2026-12-13"}}
 if got:=CurrentCash(d,"2026-12-12"); got==nil||*got!=39500000 {t.Fatalf("wrong cash: %v",got)}
 if d.Debts[0].Balance!=50000000 {t.Fatal("interest must not change principal")}
}

func TestCashReconciliationAcrossDays(t *testing.T) {
	const first, second = "2026-12-31", "2027-01-01"
	d := Empty()
	d.CashOpening = &CashOpening{Date: first, Amount: 5000000}
	d.Transactions = []Transaction{
		{ID: "salary", Date: first, Type: "income", Amount: 10000000},
		{ID: "rent", Date: second, Type: "expense", Amount: 4000000},
	}
	d.CashPlans = []CashPlan{
		{DueDate: second, Status: "completed", Direction: "out", Amount: 4000000, LinkedTransactionID: "rent"},
		{DueDate: second, Status: "planned", Direction: "in", Amount: 8000000},
	}
	d.Debts = []Debt{{ID: "bank", CreatedAt: first, Origin: "new_cash", Original: 3000000, CashReceived: 2900000, Balance: 2000000}}
	d.Payments = []Payment{{DebtID: "bank", Date: second, Principal: 1000000, Interest: 50000, Fee: 10000}}
	d.Receivables = []Receivable{{Date: first, Amount: 3000000, Receipts: []LoanReceipt{
		{Date: second, Amount: 1000000, Interest: 50000},
	}}}
	d.PhuongEntries = []PhuongEntry{
		{Date: first, Kind: "contribution", Amount: 500000},
		{Date: second, Kind: "payout", Amount: 4500000, WithheldContribution: 500000},
		{Date: second, Kind: "fee", Amount: 20000},
	}
	for day, want := range map[string]float64{first: 14400000, second: 14870000} {
		if got := CurrentCash(d, day); got == nil || *got != want {
			t.Errorf("%s: want %v, movements %+v", day, want, CashMovement(d, first, day))
		}
	}
}
