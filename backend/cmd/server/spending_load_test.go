package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"financialsteward/backend/internal/finance"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
)

// Runs only on a disposable local PostgreSQL cluster, never DATABASE_URL.
func TestSpendingLoad(t *testing.T) {
	if os.Getenv("SPENDING_LOAD") != "1" {
		t.Skip("set SPENDING_LOAD=1 and REMINDER_TEST_LOCAL_POSTGRES=1")
	}
	_, url := reminderTestServer(t)
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := server{db: db}
	ctx := context.Background()
	now := time.Now().In(spendZone)
	today := now.Format(time.DateOnly)
	const samples = 20
	for _, size := range []int{100, 10000, 100000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			owner, err := id()
			if err != nil {
				t.Fatal(err)
			}
			d := finance.Empty()
			want := 0.
			for i := range size - samples - 1 {
				cat := "Ăn nhà > Cacao"
				if i%2 == 0 {
					cat = "Ăn ngoài > Ca cao"
					want += 40000
				}
				d.Transactions = append(d.Transactions, finance.Transaction{ID: strconv.Itoa(i), Category: cat, Amount: 40000, Date: today, Type: "expense"})
			}
			raw, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec("INSERT INTO users(id,email,password_hash) VALUES($1,$2,'test')", owner, owner+"@example.invalid"); err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec("INSERT INTO financial_states(user_id,revision,data) VALUES($1,0,$2)", owner, raw); err != nil {
				t.Fatal(err)
			}
			read := func() {
				_, card, err := a.spendReply(ctx, owner, spendCommand{"query", "month", "ăn ngoài > đồ uống", 0}, now)
				if err != nil || card == nil || card.Amount == nil || *card.Amount != want {
					t.Fatal(want, card, err)
				}
			}
			var reads, writes []time.Duration
			for i := 0; i <= samples; i++ {
				start := time.Now()
				read()
				elapsed := time.Since(start)
				start = time.Now()
				_, err := a.writeMCP(ctx, owner, "record_transaction", map[string]any{"requestKey": fmt.Sprintf("load-%06d", i), "category": "Ăn ngoài > Cacao", "amount": float64(1000), "date": today, "type": "expense"}, nil)
				if err != nil {
					t.Fatal(err)
				}
				written := time.Since(start)
				want += 1000
				if i == 0 {
					t.Logf("cold read=%v write=%v", elapsed, written)
					continue
				}
				reads = append(reads, elapsed)
				writes = append(writes, written)
			}
			read()
			if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Pairs != size {
				t.Fatal(report, err)
			}
			var count int
			if err := db.QueryRow("SELECT count(*) FROM financial_journal WHERE user_id=$1 AND action='created'", owner).Scan(&count); err != nil || count != samples+1 {
				t.Fatal(count, err)
			}
			slices.Sort(reads)
			slices.Sort(writes)
			t.Logf("warm n=%d p95 read=%v write=%v", samples, reads[samples*95/100-1], writes[samples*95/100-1])
		})
	}
}
