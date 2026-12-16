package brain

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func clustersFoundCounter(t *testing.T, namespace string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather metrics: %v", err)
	}
	for _, f := range families {
		if f.GetName() != "consolidation_clusters_found_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "namespace" && l.GetValue() == namespace {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

// The counter existed and was exported, but no run ever filled it in, so it
// read 0 however much was consolidated.
func TestIntegrationConsolidationCountsClusters(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.b.Remember(e.ctx, e.ns, "alpha beta gamma delta epsilon", nil); err != nil {
		t.Fatal(err)
	}
	before := clustersFoundCounter(t, e.ns)

	res, err := e.b.ConsolidateByID(e.ctx, e.nsID)
	if err != nil {
		t.Fatal(err)
	}
	if res.ClustersFound != 1 {
		t.Fatalf("ClustersFound = %d, want 1 (%+v)", res.ClustersFound, res)
	}
	if got := clustersFoundCounter(t, e.ns) - before; got != 1 {
		t.Fatalf("counter rose by %v, want 1", got)
	}

	// Nothing new to read: no clusters, and the counter stays where it is.
	if _, err := e.b.ConsolidateByID(e.ctx, e.nsID); err != nil {
		t.Fatal(err)
	}
	if got := clustersFoundCounter(t, e.ns) - before; got != 1 {
		t.Fatalf("counter rose by %v after an empty run, want 1", got)
	}
}
