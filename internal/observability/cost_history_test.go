package observability

import (
	"math"
	"testing"
	"time"
)

func TestEstimateCostFullWindow(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	// $6.00 over 30 days = $0.20/day -> $6.08333... per average month, $73/year.
	baseline := CostBaseline{RecordedAt: now.Add(-CostWindow), CostTotal: 10}
	est := EstimateCost(now, 16, baseline, true)

	if !est.Ready {
		t.Fatalf("expected ready estimate, got %+v", est)
	}
	if est.Extrapolated {
		t.Error("a full 30-day window must not be marked extrapolated")
	}
	if est.WindowCost != 6 {
		t.Errorf("WindowCost = %v, want 6", est.WindowCost)
	}
	if math.Abs(est.WindowDays-30) > 1e-9 {
		t.Errorf("WindowDays = %v, want 30", est.WindowDays)
	}
	if math.Abs(est.Monthly-6.083333333333333) > 1e-9 {
		t.Errorf("Monthly = %v, want ~6.083333", est.Monthly)
	}
	if math.Abs(est.Yearly-73) > 1e-9 {
		t.Errorf("Yearly = %v, want 73", est.Yearly)
	}
	if math.Abs(est.Monthly*12-est.Yearly) > 1e-9 {
		t.Errorf("Monthly*12 (%v) must equal Yearly (%v)", est.Monthly*12, est.Yearly)
	}
}

func TestEstimateCostShortWindowExtrapolates(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	// $2.00 over 12 hours = $4/day -> $121.67/month, $1460/year.
	baseline := CostBaseline{RecordedAt: now.Add(-12 * time.Hour), CostTotal: 1}
	est := EstimateCost(now, 3, baseline, true)

	if !est.Ready || !est.Extrapolated {
		t.Fatalf("12h window should be ready and extrapolated: %+v", est)
	}
	if math.Abs(est.Monthly-121.66666666666667) > 1e-9 {
		t.Errorf("Monthly = %v, want ~121.6667", est.Monthly)
	}
	if math.Abs(est.Yearly-1460) > 1e-9 {
		t.Errorf("Yearly = %v, want 1460", est.Yearly)
	}
}

func TestEstimateCostNotReady(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	t.Run("no baseline", func(t *testing.T) {
		est := EstimateCost(now, 5, CostBaseline{}, false)
		if est.Ready || est.Reason == "" {
			t.Fatalf("want not-ready with reason, got %+v", est)
		}
	})
	t.Run("younger than minimum window", func(t *testing.T) {
		est := EstimateCost(now, 5, CostBaseline{RecordedAt: now.Add(-30 * time.Minute), CostTotal: 4}, true)
		if est.Ready || est.Reason == "" {
			t.Fatalf("30-minute window must not project a month: %+v", est)
		}
		if math.Abs(est.WindowCost-1) > 1e-9 {
			t.Errorf("WindowCost = %v, want 1 (still reported while warming up)", est.WindowCost)
		}
	})
	t.Run("float summation noise is not a reset", func(t *testing.T) {
		// Seen on production: SQL sum(metric_counters) and Go sum over live
		// samples differed by 2e-15 from summing 82 tiny floats in another order.
		est := EstimateCost(now, 10.842658554000001, CostBaseline{RecordedAt: now.Add(-2 * time.Hour), CostTotal: 10.842658554000003}, true)
		if !est.Ready || est.WindowCost != 0 {
			t.Fatalf("2e-15 float difference must clamp to 0, not report a reset: %+v", est)
		}
	})
	t.Run("counter went backwards", func(t *testing.T) {
		est := EstimateCost(now, 1, CostBaseline{RecordedAt: now.Add(-10 * 24 * time.Hour), CostTotal: 5}, true)
		if est.Ready || est.WindowCost != 0 {
			t.Fatalf("counter reset must not produce negative spend: %+v", est)
		}
	})
	t.Run("invalid current total", func(t *testing.T) {
		for _, bad := range []float64{-1, math.NaN(), math.Inf(1)} {
			est := EstimateCost(now, bad, CostBaseline{RecordedAt: now.Add(-10 * 24 * time.Hour)}, true)
			if est.Ready {
				t.Fatalf("currentTotal %v must not be ready", bad)
			}
		}
	})
}
