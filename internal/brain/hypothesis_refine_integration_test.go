package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import "testing"

// Regression: refining passed the method value time.Now().UTC to the database
// instead of a timestamp, so every refine failed.
func TestIntegrationRefineHypothesisResetsToProposed(t *testing.T) {
	e := newEnv(t, nil)
	evidence := e.insertFact(t, "the staging database is rebuilt every friday night", nil)

	h, err := e.b.CreateHypothesis(e.ctx, e.nsID, "staging is rebuilt weekly", "check the cron log", 0.7, []int64{evidence})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.b.UpdateHypothesisStatus(e.ctx, h.ID, "testing"); err != nil {
		t.Fatal(err)
	}

	got, err := e.b.RefineHypothesis(e.ctx, h.ID, "staging is rebuilt every friday", "", 0.8)
	if err != nil {
		t.Fatalf("RefineHypothesis: %v", err)
	}
	if got.Status != "proposed" || got.TestedAt != nil {
		t.Fatalf("status = %q tested_at = %v; want proposed with no test date", got.Status, got.TestedAt)
	}
	if got.Content != "staging is rebuilt every friday" || got.VerificationPlan != "check the cron log" || got.Confidence != 0.8 {
		t.Fatalf("refined hypothesis = %+v; want new content and confidence, old plan", got)
	}
}
