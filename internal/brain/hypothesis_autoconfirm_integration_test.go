package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import (
	"testing"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

// A belief a model came up with waits for a human or an agent, however strongly
// the evidence stage supports it. An asserted one is the control: the same
// verdict does confirm it, so the test cannot pass by confirming nothing.
func TestIntegrationModelMadeHypothesesAreNotAutoConfirmed(t *testing.T) {
	for method, want := range map[string]string{
		"asserted":     "confirmed",
		MethodInferred: "testing",
		MethodCounter:  "testing",
	} {
		t.Run(method, func(t *testing.T) {
			e := newEnv(t, nil)
			ep := e.rememberEpisode(t, "the staging database is rebuilt every friday night")
			fact := e.insertFact(t, "the staging database is rebuilt every friday night", nil)
			if _, err := e.b.pool.Exec(e.ctx,
				`INSERT INTO fact_sources (fact_id, episode_id) VALUES ($1, $2)`, fact, ep); err != nil {
				t.Fatal(err)
			}
			h, err := e.b.CreateHypothesis(e.ctx, e.nsID, "staging is rebuilt weekly", "check the cron log", 0.7, []int64{fact})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.b.pool.Exec(e.ctx,
				`UPDATE hypotheses SET method = $2 WHERE id = $1`, h.ID, method); err != nil {
				t.Fatal(err)
			}
			if _, err := e.b.UpdateHypothesisStatus(e.ctx, h.ID, "testing"); err != nil {
				t.Fatal(err)
			}
			e.r.evidence = []*reasoner.HypothesisEvidenceResult{
				{HypothesisID: h.ID, Verdict: "supports", Confidence: 0.99, NewConfidence: 0.99},
			}

			_, _, _, _, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, &models.ConsolidationProgress{})
			if len(errs) > 0 {
				t.Fatalf("errors: %v", errs)
			}
			got, err := e.b.GetHypothesis(e.ctx, h.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != want {
				t.Fatalf("status = %q, want %q", got.Status, want)
			}
		})
	}
}
