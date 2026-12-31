// Modifications copyright (c) 2026 Bojan van der Heide
package observability

// reasoner_cost_total is a cumulative counter that survives restarts via
// metric_counters. To say what it costs per month or per year, you need the
// change over a known time window — never total cost divided by process uptime,
// which inflates by orders of magnitude right after a deploy. This file stores
// periodic baselines of the counter total and projects from their delta.

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// CostWindow is the trailing window a full monthly estimate covers.
	CostWindow = 30 * 24 * time.Hour
	// MinCostEstimateWindow is the shortest measured window that is
	// extrapolated to a month or year. Below it a single consolidation burst
	// would dominate the projection and swing it by orders of magnitude.
	MinCostEstimateWindow = time.Hour
	// daysPerMonth is an average month in a 365-day year, so Monthly*12 and
	// Yearly (daily*365) always agree.
	daysPerMonth = 365.0 / 12.0
	// counterResetTolerance (USD) absorbs float64 summation-order noise between
	// summing metric_counters in SQL and summing live samples in Go (~1e-15 at
	// $10). A real counter reset drops by cents or dollars, never 1e-15.
	counterResetTolerance = 1e-9
)

// CostBaseline is one past observation of the cumulative reasoner cost total.
type CostBaseline struct {
	RecordedAt time.Time
	CostTotal  float64
}

// CostEstimate is the monthly and yearly LLM cost projection on the Metrics
// tab, in USD (the unit of reasoner_cost_total). WindowCost and WindowDays
// describe the measured interval behind it; Extrapolated is true when that
// interval is shorter than CostWindow. When Ready is false, Reason says why and
// WindowCost/WindowDays still report what has been measured so far.
type CostEstimate struct {
	Ready        bool    `json:"ready"`
	Monthly      float64 `json:"monthly"`
	Yearly       float64 `json:"yearly"`
	WindowCost   float64 `json:"window_cost"`
	WindowDays   float64 `json:"window_days"`
	Extrapolated bool    `json:"extrapolated"`
	Reason       string  `json:"reason,omitempty"`
}

// EstimateCost projects monthly and yearly spend from the change between
// currentTotal (the live sum of reasoner_cost_total) and a stored baseline.
func EstimateCost(now time.Time, currentTotal float64, baseline CostBaseline, found bool) CostEstimate {
	if currentTotal < 0 || math.IsNaN(currentTotal) || math.IsInf(currentTotal, 0) {
		return CostEstimate{Reason: "current cost counter is invalid"}
	}
	if !found {
		return CostEstimate{Reason: "waiting for the first cost snapshot (saved every minute)"}
	}

	elapsed := now.Sub(baseline.RecordedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	elapsedDays := elapsed.Hours() / 24
	if baseline.CostTotal-currentTotal > counterResetTolerance {
		return CostEstimate{
			WindowDays: elapsedDays,
			Reason:     "cost counter was reset since the baseline; waiting for new snapshots",
		}
	}

	windowCost := currentTotal - baseline.CostTotal
	if windowCost < 0 {
		windowCost = 0
	}
	est := CostEstimate{
		WindowCost: windowCost,
		WindowDays: elapsedDays,
	}
	if elapsed < MinCostEstimateWindow {
		est.Reason = "collecting baseline: projections start after 1 hour of recorded spend"
		return est
	}

	daily := est.WindowCost / elapsedDays
	est.Monthly = daily * daysPerMonth
	est.Yearly = daily * 365
	est.Extrapolated = elapsed < CostWindow
	est.Ready = true
	return est
}

// recordCostSnapshot writes the persisted sum of reasoner_cost_total into
// llm_cost_snapshots (at most one row per minute) and prunes snapshots older
// than 32 days, keeping a small margin beyond CostWindow. It reads
// metric_counters rather than live memory so the snapshot is exactly the total
// that was just persisted with GREATEST.
func recordCostSnapshot(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		WITH pruned AS (
			DELETE FROM llm_cost_snapshots WHERE recorded_at < now() - interval '32 days'
		), totals AS (
			SELECT coalesce(sum(value), 0)::float8 AS cost
			FROM metric_counters
			WHERE name = 'reasoner_cost_total' AND value >= 0 AND value <= 1e308
		)
		INSERT INTO llm_cost_snapshots (recorded_at, cost_total)
		SELECT date_trunc('minute', now()), cost FROM totals
		ON CONFLICT (recorded_at) DO UPDATE
		    SET cost_total = GREATEST(llm_cost_snapshots.cost_total, EXCLUDED.cost_total)`)
	return err
}

// LoadCostBaseline picks the snapshot to compare current spend against: the
// latest snapshot at or before target, or — while history is younger than
// target — the oldest snapshot there is. found is false on an empty table.
func LoadCostBaseline(ctx context.Context, pool *pgxpool.Pool, target time.Time) (baseline CostBaseline, found bool, err error) {
	err = pool.QueryRow(ctx, `
		SELECT recorded_at, cost_total FROM llm_cost_snapshots
		WHERE recorded_at <= $1
		ORDER BY recorded_at DESC LIMIT 1`, target).Scan(&baseline.RecordedAt, &baseline.CostTotal)
	if err == nil {
		return baseline, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CostBaseline{}, false, err
	}

	err = pool.QueryRow(ctx, `
		SELECT recorded_at, cost_total FROM llm_cost_snapshots
		ORDER BY recorded_at ASC LIMIT 1`).Scan(&baseline.RecordedAt, &baseline.CostTotal)
	if errors.Is(err, pgx.ErrNoRows) {
		return CostBaseline{}, false, nil
	}
	if err != nil {
		return CostBaseline{}, false, err
	}
	return baseline, true, nil
}
