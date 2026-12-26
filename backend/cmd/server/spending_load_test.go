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
	db.SetMaxOpenConns(15)
	for _, size := range []int{100, 10000, 100000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			t.Run("prepared", func(t *testing.T) {
				owner, want := seedSpending(t, db, size, today, 40000)
				if _, err := db.Exec("UPDATE financial_states SET revision=1 WHERE user_id=$1", owner); err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				a.backfillBooks(ctx)
				prep := time.Since(start)
				var ready bool
				if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM ledger_checkpoint l JOIN spend_index i USING(user_id) WHERE l.user_id=$1 AND l.revision=1 AND i.revision=1 AND i.path_version=4)", owner).Scan(&ready); err != nil || !ready {
					t.Fatal("missing checkpoints", err)
				}
				start = time.Now()
				_, card, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "month", key: "ăn ngoài > đồ uống"}, now)
				read := time.Since(start)
				if err != nil || card == nil || card.Amount == nil || *card.Amount != want {
					t.Fatal(card, err)
				}
				start = time.Now()
				if _, err := a.writeMCP(ctx, owner, "record_transaction", map[string]any{"requestKey": "prepared-1", "category": "Ăn ngoài > Cacao", "amount": float64(1000), "date": today, "type": "expense"}, nil); err != nil {
					t.Fatal(err)
				}
				t.Logf("background=%v first read=%v first write=%v", prep, read, time.Since(start))
				if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Revision != 2 || report.Pairs != size-samples {
					t.Fatal(report, err)
				}
			})
			t.Run("mixed", func(t *testing.T) { mixedSpending(t, &a, size, now) })
			owner, want := seedSpending(t, db, size, today, 40000)
			read := func() {
				_, card, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "month", key: "ăn ngoài > đồ uống"}, now)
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
			if size == finance.MaxRecords {
				_, err := a.writeMCP(ctx, owner, "record_transaction", map[string]any{"requestKey": "over-capacity", "type": "expense", "category": "Taxi", "amount": float64(50000)}, nil)
				if err == nil {
					t.Fatal("accepted transaction beyond book limit")
				}
				var receipts int
				if err := db.QueryRow("SELECT count(*) FROM mcp_write_receipts WHERE user_id=$1", owner).Scan(&receipts); err != nil || receipts != samples+1 {
					t.Fatal("rejected transaction produced receipt", receipts, err)
				}
			}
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

// Measure the public MCP read path, including database fetch and decoding.
func TestHistoryLoad(t *testing.T) {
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
	today := time.Now().In(spendZone).Format(time.DateOnly)
	for _, size := range []int{100, 10000, 100000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			owner, want := seedSpending(t, db, size+samples+1, today, 40000)
			args := map[string]any{"kind": "transaction", "query": "an ngoai", "limit": float64(10)}
			var times []time.Duration
			seen := map[string]bool{}
			for range samples {
				start := time.Now()
				result, err := a.mcpExtra(context.Background(), owner, "list_financial_records", args)
				if err != nil {
					t.Fatal(err)
				}
				times = append(times, time.Since(start))
				out := result.(map[string]any)
				if out["matchCount"] != size/2 || out["expenseVND"] != strconv.Itoa(int(want)) {
					t.Fatal(out)
				}
				rows := out["records"].([]foundTransaction)
				if len(rows) != 10 {
					t.Fatal("incomplete page", len(rows))
				}
				for _, row := range rows {
					if seen[row.ID] || row.Category != "Ăn ngoài > Ca cao" {
						t.Fatal(row)
					}
					seen[row.ID] = true
				}
				if next, ok := out["nextAfterId"]; ok {
					args["afterId"] = next
				} else {
					if len(seen) != size/2 {
						t.Fatal("missing transactions")
					}
					clear(seen)
					delete(args, "afterId")
				}
			}
			slices.Sort(times)
			t.Logf("history n=%d p95=%v", samples, times[samples*95/100-1])
		})
	}
}

const samples = 20

func seedSpending(t *testing.T, db *sql.DB, size int, today string, unit float64) (string, float64) {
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
			want += unit
		}
		d.Transactions = append(d.Transactions, finance.Transaction{ID: strconv.Itoa(i), Category: cat, Amount: unit, Date: today, Type: "expense"})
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

	return owner, want
}

func mixedSpending(t *testing.T, a *server, size int, now time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	today := now.Format(time.DateOnly)
	type sample struct {
		op      string
		elapsed time.Duration
		err     error
	}
	results := make(chan sample, 6*samples)
	start := make(chan struct{})
	owners := map[string]float64{}
	for _, unit := range []float64{40000, 61000} {
		owner, base := seedSpending(t, a.db, size, today, unit)
		read := func() (float64, error) {
			_, card, err := a.spendReply(ctx, owner, spendCommand{op: "query", period: "month", key: "ăn ngoài > đồ uống"}, now)
			if err != nil {
				return 0, err
			}
			if card == nil || card.Amount == nil {
				return 0, fmt.Errorf("missing total")
			}
			return *card.Amount, nil
		}
		write := func(i int) error {
			_, err := a.writeMCP(ctx, owner, "record_transaction", map[string]any{"requestKey": fmt.Sprintf("mixed-%06d", i), "category": "Ăn ngoài > Cacao", "amount": unit, "date": today, "type": "expense"}, nil)
			return err
		}
		if n, err := read(); err != nil || n != base {
			t.Fatal(n, base, err)
		}
		if err := write(0); err != nil {
			t.Fatal(err)
		}
		base += unit
		target := base + unit*samples
		owners[owner] = target
		for _, op := range []string{"read", "write", "retry"} {
			go func() {
				<-start
				for i := 1; i <= samples; i++ {
					before := time.Now()
					var err error
					if op == "read" {
						var n float64
						n, err = read()
						if err == nil && (n < base || n > target || int64(n-base)%int64(unit) != 0) {
							err = fmt.Errorf("inconsistent total %v", n)
						}
						base = n
					} else {
						err = write(i)
					}
					results <- sample{op, time.Since(before), err}
				}
			}()
		}
	}
	close(start)
	latency := map[string][]time.Duration{}
	for range 6 * samples {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
		}
		latency[r.op] = append(latency[r.op], r.elapsed)
	}
	for op, times := range latency {
		slices.Sort(times)
		t.Logf("mixed %s n=%d p95=%v", op, len(times), times[len(times)*95/100-1])
	}
	for owner, want := range owners {
		var rev, count, sum int64
		if err := a.db.QueryRowContext(ctx, `SELECT revision,(SELECT count(*) FROM mcp_write_receipts WHERE user_id=$1),(SELECT sum(amount) FROM spend_items WHERE user_id=$1 AND group_key='ăn uống' AND 'ăn ngoài'=ANY(path)) FROM financial_states WHERE user_id=$1`, owner).Scan(&rev, &count, &sum); err != nil || rev != samples+1 || count != rev || sum != int64(want) {
			t.Fatal(rev, count, sum, want, err)
		}
		if report, err := a.checkLedger(ctx, owner); err != nil || !report.Matched || report.Pairs != size {
			t.Fatal(report, err)
		}
	}
}
