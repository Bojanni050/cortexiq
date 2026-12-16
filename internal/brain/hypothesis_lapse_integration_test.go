package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import (
	"fmt"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

func (e *testEnv) hypothesis(t *testing.T, content string) int64 {
	t.Helper()
	fact := e.insertFact(t, "an unrelated observation", nil)
	h, err := e.b.CreateHypothesis(e.ctx, e.nsID, content, "check the cron log", 0.7, []int64{fact})
	if err != nil {
		t.Fatal(err)
	}
	return h.ID
}

// age moves everything logged about a hypothesis into the past.
func (e *testEnv) age(t *testing.T, id int64) {
	t.Helper()
	for _, q := range []string{
		`UPDATE hypotheses SET created_at = now() - interval '40 days' WHERE id = $1`,
		`UPDATE hypothesis_events SET created_at = now() - interval '40 days' WHERE hypothesis_id = $1`,
	} {
		if _, err := e.b.pool.Exec(e.ctx, q, id); err != nil {
			t.Fatal(err)
		}
	}
}

func (e *testEnv) status(t *testing.T, id int64) string {
	t.Helper()
	h, err := e.b.GetHypothesis(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return h.Status
}

func TestIntegrationSilentHypothesesLapse(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.HypothesisLapseDays = 30 })
	silent := e.hypothesis(t, "staging is rebuilt weekly")
	fresh := e.hypothesis(t, "deploys are slower on mondays")
	waiting := e.hypothesis(t, "backups run before the rebuild")
	e.age(t, silent)
	e.age(t, waiting)
	if _, err := e.b.pool.Exec(e.ctx,
		`UPDATE hypotheses SET status = 'corroborated' WHERE id = $1`, waiting); err != nil {
		t.Fatal(err)
	}

	n, err := e.b.LapseHypotheses(e.ctx, []string{e.ns})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("lapsed %d, want 1", n)
	}
	for id, want := range map[int64]string{silent: "lapsed", fresh: "proposed", waiting: "corroborated"} {
		if got := e.status(t, id); got != want {
			t.Errorf("hypothesis %d = %s, want %s", id, got, want)
		}
	}

	// Reviving restarts the clock.
	if _, err := e.b.ReviveHypothesis(e.ctx, silent, "still relevant"); err != nil {
		t.Fatal(err)
	}
	if n, err := e.b.LapseHypotheses(e.ctx, []string{e.ns}); err != nil || n != 0 {
		t.Fatalf("lapsed %d (err %v) right after reviving", n, err)
	}
}

// Evidence that leaves the status where it was is not progress: it is logged,
// but it must not keep a belief open forever.
func TestIntegrationEvidenceBelowThresholdDoesNotResetTheLapseClock(t *testing.T) {
	for name, tc := range map[string]struct {
		verdict    string
		confidence float32
	}{
		"support just short": {"supports", 0.89},
		"weakens":            {"weakens", 0.6},
		"weak contradiction": {"contradicts", 0.6},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, func(c *Config) {
				c.HypothesisLapseDays = 30
				c.HypothesisAutoConfirmThreshold = 0.9
				c.HypothesisAutoRejectThreshold = 0.9
			})
			id := e.hypothesis(t, "the staging database rebuild happens every friday")
			if _, err := e.b.UpdateHypothesisStatus(e.ctx, id, "testing"); err != nil {
				t.Fatal(err)
			}
			e.age(t, id)

			cp := &models.ConsolidationProgress{LastHypothesisFactID: e.insertFact(t, "marker", nil)}
			e.insertFact(t, "the staging database rebuild ran on friday", nil)
			e.r.evidence = []*reasoner.HypothesisEvidenceResult{
				{HypothesisID: id, Verdict: tc.verdict, Confidence: tc.confidence, NewConfidence: 0.7},
			}
			if _, _, _, _, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, cp); len(errs) > 0 {
				t.Fatalf("errors: %v", errs)
			}
			if got := e.status(t, id); got != "testing" {
				t.Fatalf("setup: status = %s, want testing", got)
			}
			var fresh int
			if err := e.b.pool.QueryRow(e.ctx,
				`SELECT count(*) FROM hypothesis_events
				  WHERE hypothesis_id = $1 AND event = 'evidence' AND created_at > now() - interval '1 day'`,
				id).Scan(&fresh); err != nil {
				t.Fatal(err)
			}
			if fresh != 1 {
				t.Fatalf("setup: %d fresh evidence events, want 1", fresh)
			}

			if n, err := e.b.LapseHypotheses(e.ctx, []string{e.ns}); err != nil || n != 1 {
				t.Fatalf("lapsed %d (err %v), want 1", n, err)
			}
			if got := e.status(t, id); got != "lapsed" {
				t.Fatalf("status = %s, want lapsed", got)
			}
		})
	}
}

func TestIntegrationLapseIsOffByDefault(t *testing.T) {
	e := newEnv(t, nil)
	id := e.hypothesis(t, "staging is rebuilt weekly")
	e.age(t, id)
	if n, err := e.b.LapseHypotheses(e.ctx, []string{e.ns}); err != nil || n != 0 {
		t.Fatalf("lapsed %d (err %v) with the setting off", n, err)
	}
}

func TestIntegrationNewEvidenceRevivesALapsedHypothesis(t *testing.T) {
	for name, tc := range map[string]struct{ fact, verdict, want string }{
		"relevant":  {"the staging database rebuild skipped friday", "weakens", "proposed"},
		"neutral":   {"the staging database rebuild skipped friday", "neutral", "lapsed"},
		"unrelated": {"the office coffee machine was replaced", "weakens", "lapsed"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, func(c *Config) { c.HypothesisLapseDays = 30 })
			id := e.hypothesis(t, "the staging database rebuild happens every friday")
			e.age(t, id)
			if n, err := e.b.LapseHypotheses(e.ctx, []string{e.ns}); err != nil || n != 1 {
				t.Fatalf("setup: lapsed %d, err %v", n, err)
			}
			// Skip past the fact the hypothesis was built from.
			after := e.insertFact(t, "marker", nil)
			trigger := e.insertFact(t, tc.fact, nil)
			e.r.evidence = []*reasoner.HypothesisEvidenceResult{
				{HypothesisID: id, Verdict: tc.verdict, Confidence: 0.6, NewConfidence: 0.5},
			}
			if name == "unrelated" {
				e.r.evidence = nil
			}
			cp := &models.ConsolidationProgress{LastHypothesisFactID: after}
			_, _, _, calls, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, cp)
			if len(errs) > 0 {
				t.Fatalf("errors: %v", errs)
			}
			if got := e.status(t, id); got != tc.want {
				t.Fatalf("status = %s, want %s", got, tc.want)
			}
			if name == "unrelated" && calls != 0 {
				t.Fatalf("%d model calls for facts that match nothing", calls)
			}
			if cp.LastHypothesisFactID <= after {
				t.Fatal("the cursor did not move")
			}
			if tc.want == "proposed" {
				var logged []int64
				if err := e.b.pool.QueryRow(e.ctx,
					`SELECT ARRAY(SELECT jsonb_array_elements_text(detail->'trigger_fact_ids')::bigint)
					   FROM hypothesis_events WHERE hypothesis_id = $1 AND event = 'revived'`,
					id).Scan(&logged); err != nil {
					t.Fatal(err)
				}
				if len(logged) != 1 || logged[0] != trigger {
					t.Fatalf("trigger facts = %v, want [%d]", logged, trigger)
				}
			}
		})
	}
}

// The third time round, new facts no longer bring it back; a person still can.
func TestIntegrationAutomaticRevivalStopsAfterTwo(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.HypothesisLapseDays = 30 })
	id := e.hypothesis(t, "the staging database rebuild happens every friday")
	cp := &models.ConsolidationProgress{LastHypothesisFactID: e.insertFact(t, "marker", nil)}
	for round, want := range []string{"proposed", "proposed", "lapsed"} {
		e.age(t, id)
		if n, err := e.b.LapseHypotheses(e.ctx, []string{e.ns}); err != nil || n != 1 {
			t.Fatalf("round %d: lapsed %d, err %v", round, n, err)
		}
		e.insertFact(t, fmt.Sprintf("the staging database rebuild skipped friday %d", round), nil)
		e.r.evidence = []*reasoner.HypothesisEvidenceResult{
			{HypothesisID: id, Verdict: "weakens", Confidence: 0.6, NewConfidence: 0.5},
		}
		if _, _, _, _, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, cp); len(errs) > 0 {
			t.Fatalf("round %d: %v", round, errs)
		}
		if got := e.status(t, id); got != want {
			t.Fatalf("round %d: status = %s, want %s", round, got, want)
		}
	}
	listed, err := e.b.ListHypotheses(e.ctx, []string{e.ns}, "lapsed", Pagination{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || !listed[0].ManualRevivalOnly {
		t.Fatalf("the spent hypothesis is not marked manual only: %+v", listed)
	}
	if _, err := e.b.ReviveHypothesis(e.ctx, id, "still relevant"); err != nil {
		t.Fatal(err)
	}
}
