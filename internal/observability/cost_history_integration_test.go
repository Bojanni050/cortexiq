package observability

import (
	"context"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/db"
)

// Verifies migration 00077 plus the real PostgreSQL write/read path used for
// monthly and yearly LLM cost estimates: Save snapshots metric_counters totals,
// prunes expired snapshots, and LoadCostBaseline picks the right reference row.
// Skipped unless CORTEXIQ_TEST_DSN is set (dedicated test database).
func TestIntegrationCostSnapshots(t *testing.T) {
	dsn := os.Getenv("CORTEXIQ_TEST_DSN")
	if dsn == "" {
		t.Skip("CORTEXIQ_TEST_DSN not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, dsn, "fake", 32)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, `TRUNCATE llm_cost_snapshots`); err != nil {
		t.Fatalf("truncate llm_cost_snapshots (migration 00077 applied?): %v", err)
	}
	labels := map[string]string{"stage": "structured", "model": fmt.Sprintf("cost-snap-test-%d", time.Now().UnixNano())}
	labelsJSON, err := encodeLabels(labels)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM metric_counters WHERE name = 'reasoner_cost_total' AND labels = $1`, labelsJSON)
		_, _ = pool.Exec(context.Background(), `TRUNCATE llm_cost_snapshots`)
	})

	now := time.Now().UTC()
	baseline, found, err := LoadCostBaseline(ctx, pool, now)
	if err != nil || found {
		t.Fatalf("empty table: baseline=%+v found=%v err=%v, want found=false, err=nil", baseline, found, err)
	}

	// Baseline selection: latest at/before target, or oldest when target is older than all history.
	oldestAt := now.Add(-40 * 24 * time.Hour)
	midAt := now.Add(-20 * 24 * time.Hour)
	recentAt := now.Add(-2 * 24 * time.Hour)
	if _, err := pool.Exec(ctx, `
		INSERT INTO llm_cost_snapshots (recorded_at, cost_total) VALUES
		($1, 1.5), ($2, 4.5), ($3, 7.25)`, oldestAt, midAt, recentAt); err != nil {
		t.Fatalf("insert baselines: %v", err)
	}

	got, found, err := LoadCostBaseline(ctx, pool, now.Add(-30*24*time.Hour))
	if err != nil || !found || got.CostTotal != 1.5 || got.RecordedAt.Sub(oldestAt).Abs() > time.Second {
		t.Fatalf("target at -30d = (%+v, %v, %v), want oldest baseline (cost 1.5)", got, found, err)
	}
	got, found, err = LoadCostBaseline(ctx, pool, now)
	if err != nil || !found || got.CostTotal != 7.25 || got.RecordedAt.Sub(recentAt).Abs() > time.Second {
		t.Fatalf("target now = (%+v, %v, %v), want recent baseline (cost 7.25)", got, found, err)
	}
	got, found, err = LoadCostBaseline(ctx, pool, now.Add(-60*24*time.Hour))
	if err != nil || !found || got.CostTotal != 1.5 {
		t.Fatalf("target before all history = (%+v, %v, %v), want oldest fallback (cost 1.5)", got, found, err)
	}

	// Save writes a minute snapshot from metric_counters and prunes rows older than 32 days.
	var preexisting float64
	if err := pool.QueryRow(ctx, `SELECT coalesce(sum(value), 0) FROM metric_counters WHERE name = 'reasoner_cost_total'`).Scan(&preexisting); err != nil {
		t.Fatal(err)
	}
	oldPruneAt := now.Add(-33 * 24 * time.Hour)
	if _, err := pool.Exec(ctx, `INSERT INTO llm_cost_snapshots (recorded_at, cost_total) VALUES ($1, 0.5)`, oldPruneAt); err != nil {
		t.Fatalf("insert expired snapshot: %v", err)
	}

	store := PGStore{Pool: pool}
	cv := CounterValue{Name: "reasoner_cost_total", Labels: labels, Value: 4.5}
	if err := store.Save(ctx, []CounterValue{cv}); err != nil {
		t.Fatalf("Save counters: %v", err)
	}

	var snapCost float64
	if err := pool.QueryRow(ctx, `
		SELECT cost_total FROM llm_cost_snapshots
		WHERE recorded_at = date_trunc('minute', now())`).Scan(&snapCost); err != nil {
		t.Fatalf("read today's snapshot: %v", err)
	}
	if math.Abs(snapCost-(preexisting+4.5)) > 1e-9 {
		t.Fatalf("snapshot cost_total = %v, want %v", snapCost, preexisting+4.5)
	}

	var expiredCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM llm_cost_snapshots WHERE recorded_at = $1`, oldPruneAt).Scan(&expiredCount); err != nil {
		t.Fatal(err)
	}
	if expiredCount != 0 {
		t.Fatalf("33-day-old snapshot was not pruned (%d rows)", expiredCount)
	}

	// A second Save within the same minute upserts instead of conflicting.
	cv.Value = 5.25
	if err := store.Save(ctx, []CounterValue{cv}); err != nil {
		t.Fatalf("second Save in same minute: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT cost_total FROM llm_cost_snapshots
		WHERE recorded_at = date_trunc('minute', now())`).Scan(&snapCost); err != nil {
		t.Fatal(err)
	}
	if math.Abs(snapCost-(preexisting+5.25)) > 1e-9 {
		t.Fatalf("upserted snapshot cost_total = %v, want %v", snapCost, preexisting+5.25)
	}
}
