package webui

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/observability"
)

// The dashboard process in the split deployment never records consolidation or
// reasoner counters. With a source configured it must show the samples of the
// process that does, and authenticate against that endpoint.
func TestMetricsReadsConfiguredSource(t *testing.T) {
	var gotAuth string
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(`# HELP consolidation_facts_created_total Facts created.
# TYPE consolidation_facts_created_total counter
consolidation_facts_created_total{namespace="/projects/cortexiq"} 7
# TYPE reasoner_cost_total counter
reasoner_cost_total{stage="structured"} 0.5
`))
	}))
	defer src.Close()

	h := &Handler{MetricsSource: src.URL, MetricsToken: "tok"}
	samples, source, err := h.gatherMetrics(context.Background())
	if err != nil {
		t.Fatalf("gatherMetrics: %v", err)
	}
	if source != "mcp" {
		t.Fatalf("source = %q, want mcp", source)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("Authorization = %q, want Bearer tok", gotAuth)
	}
	cost, ok := sampleValue(samples, "reasoner_cost_total", "stage", "structured")
	if !ok || cost != 0.5 {
		t.Fatalf("reasoner_cost_total = %v (found %v), want 0.5", cost, ok)
	}
	if _, ok := sampleValue(samples, "consolidation_facts_created_total", "namespace", "/projects/cortexiq"); !ok {
		t.Fatalf("consolidation_facts_created_total missing from %v", samples)
	}
}

// A broken peer must not take the page down: the dashboard falls back to its
// own registry and says so.
func TestMetricsFallsBackToLocalRegistry(t *testing.T) {
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	defer src.Close()

	h := &Handler{MetricsSource: src.URL}
	samples, source, err := h.gatherMetrics(context.Background())
	if err != nil {
		t.Fatalf("gatherMetrics: %v", err)
	}
	if source != "local" {
		t.Fatalf("source = %q, want local", source)
	}
	if _, ok := sampleValue(samples, "go_goroutines", "", ""); !ok {
		t.Fatalf("expected local runtime samples, got %d", len(samples))
	}
}

// The endpoint reports where the numbers came from, so the page can say it.
func TestMetricsEndpointReportsSource(t *testing.T) {
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("# TYPE reasoner_requests_total counter\nreasoner_requests_total{stage=\"structured\",status=\"ok\"} 3\n"))
	}))
	defer src.Close()

	mux := http.NewServeMux()
	(&Handler{MetricsSource: src.URL}).Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/metrics = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); !strings.Contains(got, `"source":"mcp"`) {
		t.Fatalf("response does not report the source: %s", got)
	}
}

func TestMetricsCostEstimateFromBaseline(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	samples := []metricSampleJSON{
		{Name: "reasoner_cost_total", Labels: map[string]string{"stage": "structured", "model": "a"}, Value: 5},
		{Name: "reasoner_cost_total", Labels: map[string]string{"stage": "patterns", "model": "b"}, Value: 9},
		{Name: "other_total", Value: 100},
	}
	var gotTarget time.Time
	h := &Handler{
		MetricsSource: "http://mcp.internal/metrics",
		CostBaseline: func(_ context.Context, target time.Time) (observability.CostBaseline, bool, error) {
			gotTarget = target
			return observability.CostBaseline{RecordedAt: now.Add(-30 * 24 * time.Hour), CostTotal: 4}, true, nil
		},
	}

	est := h.costEstimate(context.Background(), now, samples, "mcp")
	if est == nil || !est.Ready || est.Extrapolated {
		t.Fatalf("costEstimate = %+v, want ready full-window estimate", est)
	}
	// Live total is 14, baseline was 4 -> $10 over 30 days = $1/3 per day.
	if math.Abs(est.WindowCost-10) > 1e-9 {
		t.Fatalf("WindowCost = %v, want 10", est.WindowCost)
	}
	if math.Abs(est.Yearly-365.0/3.0) > 1e-9 {
		t.Fatalf("Yearly = %v, want %v", est.Yearly, 365.0/3.0)
	}
	if want := now.Add(-observability.CostWindow); !gotTarget.Equal(want) {
		t.Fatalf("baseline target = %v, want %v", gotTarget, want)
	}
}

func TestMetricsCostEstimateDegradesWithoutBreakingMetrics(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

	t.Run("local fallback does not mix counters", func(t *testing.T) {
		called := false
		h := &Handler{
			MetricsSource: "http://mcp.internal/metrics",
			CostBaseline: func(context.Context, time.Time) (observability.CostBaseline, bool, error) {
				called = true
				return observability.CostBaseline{RecordedAt: now.Add(-30 * 24 * time.Hour), CostTotal: 50}, true, nil
			},
		}
		// Local dashboard registry has 0 reasoner_cost_total while MCP baseline has 50.
		est := h.costEstimate(context.Background(), now, nil, "local")
		if est == nil || est.Ready || est.Reason == "" || called {
			t.Fatalf("local fallback should report unavailable without loading baseline: %+v (called=%v)", est, called)
		}
	})

	t.Run("baseline query error is not fatal", func(t *testing.T) {
		h := &Handler{
			CostBaseline: func(context.Context, time.Time) (observability.CostBaseline, bool, error) {
				return observability.CostBaseline{}, false, errors.New("database down")
			},
		}
		mux := http.NewServeMux()
		src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("# TYPE reasoner_cost_total counter\nreasoner_cost_total{stage=\"s\"} 1\n"))
		}))
		defer src.Close()
		h.MetricsSource = src.URL
		h.Register(mux)

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/metrics = %d, want 200", rec.Code)
		}
		var body struct {
			CostEstimate *observability.CostEstimate `json:"cost_estimate"`
			Metrics      []metricSampleJSON          `json:"metrics"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.CostEstimate == nil || body.CostEstimate.Ready || body.CostEstimate.Reason == "" {
			t.Fatalf("cost_estimate = %+v, want not-ready with reason", body.CostEstimate)
		}
		if len(body.Metrics) == 0 {
			t.Fatal("metrics samples must still be returned when cost_estimate fails")
		}
	})

	t.Run("nil loader returns null cost_estimate", func(t *testing.T) {
		mux := http.NewServeMux()
		(&Handler{}).Register(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/metrics", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/v1/metrics = %d, want 200", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `"cost_estimate":null`) {
			t.Fatalf("response should carry null cost_estimate: %s", rec.Body.String())
		}
	})
}

func sampleValue(samples []metricSampleJSON, name, label, want string) (float64, bool) {
	for _, sample := range samples {
		if sample.Name != name {
			continue
		}
		if label != "" && sample.Labels[label] != want {
			continue
		}
		return sample.Value, true
	}
	return 0, false
}
