package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import (
	"errors"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

// However strongly the evidence stage supports a belief, and whoever proposed
// it, it ends up corroborated and no fact is made. Confirming is a separate,
// explicit call.
func TestIntegrationConsolidatorCorroboratesButNeverConfirms(t *testing.T) {
	for _, method := range []string{"asserted", MethodInferred, MethodCounter} {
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
			// A caller cannot declare it; only the evidence check can.
			if _, err := e.b.UpdateHypothesisStatus(e.ctx, h.ID, "corroborated"); err == nil {
				t.Fatal("a caller set corroborated by hand")
			}

			e.insertFact(t, "the staging database was rebuilt again this friday", nil)
			e.r.evidence = []*reasoner.HypothesisEvidenceResult{
				{HypothesisID: h.ID, Verdict: "supports", Confidence: 0.99, NewConfidence: 0.99},
			}
			// Twice: a second round of support must not push it any further.
			for range 2 {
				_, _, _, _, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, &models.ConsolidationProgress{})
				if len(errs) > 0 {
					t.Fatalf("errors: %v", errs)
				}
				got, err := e.b.GetHypothesis(e.ctx, h.ID)
				if err != nil {
					t.Fatal(err)
				}
				if got.Status != "corroborated" || got.ConfirmedFactID != nil {
					t.Fatalf("status = %q fact = %v, want corroborated without a fact", got.Status, got.ConfirmedFactID)
				}
			}

			// Nor can the status change confirm it: that would make no fact.
			if _, err := e.b.UpdateHypothesisStatus(e.ctx, h.ID, "confirmed"); !errors.Is(err, ErrInvalidHypothesisTransition) {
				t.Fatalf("confirmed through the status change: %v", err)
			}

			confirmed, _, err := e.b.ConfirmHypothesis(e.ctx, h.ID)
			if err != nil {
				t.Fatalf("ConfirmHypothesis: %v", err)
			}
			if confirmed.Status != "confirmed" || confirmed.ConfirmedFactID == nil {
				t.Fatalf("after confirming: %+v", confirmed)
			}
		})
	}
}

// A contradiction takes a corroborated belief back under test, never straight to
// rejected. A further one against the belief under test may reject it, and a
// person can reopen that with a reason.
func TestIntegrationContradictionDemotesThenRejectsThenReopens(t *testing.T) {
	e := newEnv(t, nil)
	fact := e.insertFact(t, "the staging database is rebuilt every friday night", nil)
	h, err := e.b.CreateHypothesis(e.ctx, e.nsID, "staging is rebuilt weekly", "check the cron log", 0.7, []int64{fact})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.b.pool.Exec(e.ctx,
		`UPDATE hypotheses SET status = 'corroborated' WHERE id = $1`, h.ID); err != nil {
		t.Fatal(err)
	}
	e.insertFact(t, "the staging database rebuild was switched off", nil)
	e.r.evidence = []*reasoner.HypothesisEvidenceResult{
		{HypothesisID: h.ID, Verdict: "contradicts", Confidence: 0.99, Reasoning: "rebuilds stopped"},
	}
	cp := &models.ConsolidationProgress{}
	_, rejected, updated, _, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, cp)
	if len(errs) > 0 || rejected != 0 || updated != 1 {
		t.Fatalf("rejected = %d, updated = %d, errors = %v", rejected, updated, errs)
	}
	if got := e.status(t, h.ID); got != "testing" {
		t.Fatalf("status = %q, want testing", got)
	}

	// Only a rejection can be reopened.
	if _, err := e.b.ReopenHypothesis(e.ctx, h.ID, "not yet rejected"); err == nil {
		t.Fatal("reopened a hypothesis that was not rejected")
	}

	e.insertFact(t, "the staging database rebuild job was deleted", nil)
	_, rejected, _, _, errs = e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, cp)
	if len(errs) > 0 || rejected != 1 {
		t.Fatalf("rejected = %d, errors = %v", rejected, errs)
	}

	if _, err := e.b.UpdateHypothesisStatus(e.ctx, h.ID, "testing"); err == nil {
		t.Fatal("left rejected through the status change")
	}
	if _, err := e.b.ReopenHypothesis(e.ctx, h.ID, "  "); !errors.Is(err, ErrReopenReasonRequired) {
		t.Fatalf("reopen without a reason: %v", err)
	}
	got, err := e.b.ReopenHypothesis(e.ctx, h.ID, "the job was moved, not removed")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "testing" || got.RejectedAt != nil || got.RejectionReason != nil {
		t.Fatalf("after reopening: %+v", got)
	}

	events, err := e.b.ListHypothesisEvents(e.ctx, []string{e.ns}, h.ID, Pagination{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, ev := range events {
		seen[ev.Event]++
	}
	if seen[HypothesisEventDemoted] != 1 || seen[HypothesisEventReopened] != 1 {
		t.Fatalf("events = %v", seen)
	}
}

// A verdict that moves nothing still has to be visible, except a neutral one.
func TestIntegrationUnactedEvidenceIsLogged(t *testing.T) {
	for verdict, want := range map[string]int{"contradicts": 1, "neutral": 0} {
		t.Run(verdict, func(t *testing.T) {
			e := newEnv(t, nil)
			fact := e.insertFact(t, "the staging database is rebuilt every friday night", nil)
			h, err := e.b.CreateHypothesis(e.ctx, e.nsID, "staging is rebuilt weekly", "check the cron log", 0.7, []int64{fact})
			if err != nil {
				t.Fatal(err)
			}
			e.insertFact(t, "the staging database rebuild skipped this friday", nil)
			e.r.evidence = []*reasoner.HypothesisEvidenceResult{
				{HypothesisID: h.ID, Verdict: verdict, Confidence: 0.5, NewConfidence: 0.4},
			}
			_, _, _, _, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, &models.ConsolidationProgress{})
			if len(errs) > 0 {
				t.Fatalf("errors: %v", errs)
			}

			events, err := e.b.ListHypothesisEvents(e.ctx, []string{e.ns}, h.ID, Pagination{Limit: 20})
			if err != nil {
				t.Fatal(err)
			}
			logged := 0
			for _, ev := range events {
				if ev.Event == HypothesisEventEvidence {
					logged++
				}
			}
			if logged != want {
				t.Fatalf("%d evidence events, want %d", logged, want)
			}
			got, err := e.b.GetHypothesis(e.ctx, h.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != "proposed" || got.Confidence != h.Confidence {
				t.Fatalf("hypothesis moved: %s %.2f", got.Status, got.Confidence)
			}
		})
	}
}
