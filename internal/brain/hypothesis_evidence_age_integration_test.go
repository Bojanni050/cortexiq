package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import (
	"slices"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

func (e *testEnv) judge(t *testing.T, cp *models.ConsolidationProgress) int {
	t.Helper()
	e.r.evidenceSeen = nil
	_, _, _, calls, errs := e.b.consolidateHypothesisEvidence(e.ctx, e.nsID, cp)
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	return calls
}

// A belief is derived from facts that already exist, so those facts agree with
// it by construction. Only what comes in afterwards is evidence.
func TestIntegrationHypothesisIsOnlyJudgedOnLaterFacts(t *testing.T) {
	e := newEnv(t, nil)
	e.insertFact(t, "the staging database was rebuilt last friday", nil)
	id := e.hypothesis(t, "the staging database rebuild happens every friday")
	e.r.evidence = []*reasoner.HypothesisEvidenceResult{
		{HypothesisID: id, Verdict: "supports", Confidence: 0.99, NewConfidence: 0.99},
	}

	cp := &models.ConsolidationProgress{}
	if calls := e.judge(t, cp); calls != 0 {
		t.Fatalf("%d model calls with only facts from before the hypothesis", calls)
	}
	if got := e.status(t, id); got != "proposed" {
		t.Fatalf("status = %s after older facts only, want proposed", got)
	}

	later := e.insertFact(t, "the staging database was rebuilt again this friday", nil)
	e.judge(t, cp)
	if seen := e.r.evidenceSeen[id]; !slices.Equal(seen, []int64{later}) {
		t.Fatalf("judged against facts %v, want [%d]", seen, later)
	}
	if got := e.status(t, id); got != "testing" {
		t.Fatalf("status = %s after later support, want testing", got)
	}
}

// One batch can be evidence for an old belief and history for a new one.
func TestIntegrationHypothesesInOneBatchEachSeeTheirOwnFacts(t *testing.T) {
	e := newEnv(t, nil)
	older := e.hypothesis(t, "the staging database rebuild happens every friday")
	between := e.insertFact(t, "the staging database was rebuilt this friday", nil)
	newer := e.hypothesis(t, "deploys are slower on mondays")
	last := e.insertFact(t, "monday's deploy took twenty minutes", nil)

	e.judge(t, &models.ConsolidationProgress{})
	seenOlder := e.r.evidenceSeen[older]
	if !slices.Contains(seenOlder, between) || !slices.Contains(seenOlder, last) {
		t.Fatalf("older hypothesis judged against %v, want both %d and %d", seenOlder, between, last)
	}
	if seen := e.r.evidenceSeen[newer]; !slices.Equal(seen, []int64{last}) {
		t.Fatalf("newer hypothesis judged against %v, want [%d]", seen, last)
	}
}

// Without this a namespace's first hypothesis would have to crawl through its
// whole history, 30 facts per run, before it saw anything that counts.
func TestIntegrationEvidenceCursorPassesHistoryWithoutHypotheses(t *testing.T) {
	e := newEnv(t, nil)
	var last int64
	for range 35 {
		last = e.insertFact(t, "an observation from before any hypothesis", nil)
	}
	cp := &models.ConsolidationProgress{}
	e.judge(t, cp)
	if cp.LastHypothesisFactID != last {
		t.Fatalf("cursor = %d with no hypotheses, want %d", cp.LastHypothesisFactID, last)
	}

	id := e.hypothesis(t, "the staging database rebuild happens every friday")
	later := e.insertFact(t, "the staging database was rebuilt this friday", nil)
	e.judge(t, &models.ConsolidationProgress{})
	if seen := e.r.evidenceSeen[id]; !slices.Equal(seen, []int64{later}) {
		t.Fatalf("judged against %v from a cursor at zero, want [%d] in the first run", seen, later)
	}
}
