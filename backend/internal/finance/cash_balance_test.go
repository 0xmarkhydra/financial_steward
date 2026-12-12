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
