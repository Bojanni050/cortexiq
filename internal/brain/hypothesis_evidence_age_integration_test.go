package brain

// Skipped unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration
// suite.

import (
	"math"
	"slices"
	"testing"
	"time"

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

// A batch is what the model was shown, not what spoke for the belief.
func TestIntegrationOnlyNamedFactsCountAsSupport(t *testing.T) {
	e := newEnv(t, nil)
	id := e.hypothesis(t, "the staging database rebuild happens every friday")
	named := e.insertFact(t, "the staging database was rebuilt this friday", nil)
	other := e.insertFact(t, "monday's deploy took twenty minutes", nil)

	// Support naming nothing, or only a fact that was never shown, moves nothing.
	for _, ids := range [][]int64{{}, {other + 1000000}} {
		e.r.evidence = []*reasoner.HypothesisEvidenceResult{
			{HypothesisID: id, Verdict: "supports", Confidence: 0.99, NewConfidence: 0.99, FactIDs: ids},
		}
		e.judge(t, &models.ConsolidationProgress{})
		if got := e.status(t, id); got != "proposed" {
			t.Fatalf("status = %s after support naming %v, want proposed", got, ids)
		}
	}

	e.r.evidence = []*reasoner.HypothesisEvidenceResult{
		{HypothesisID: id, Verdict: "supports", Confidence: 0.5, NewConfidence: 0.8, FactIDs: []int64{named}},
	}
	e.judge(t, &models.ConsolidationProgress{})
	h, err := e.b.GetHypothesis(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.SupportedBy, []int64{named}) {
		t.Fatalf("supported_by = %v, want [%d] and not %d", h.SupportedBy, named, other)
	}
}

// What a belief was built from is not support for it.
func TestIntegrationSourceFactsAreNotSupport(t *testing.T) {
	e := newEnv(t, nil)
	fact := e.insertFact(t, "the staging database is rebuilt every friday night", nil)
	h, err := e.b.CreateHypothesis(e.ctx, e.nsID, "staging is rebuilt weekly", "check the cron log", 0.7, []int64{fact})
	if err != nil {
		t.Fatal(err)
	}
	stored, err := e.b.GetHypothesis(e.ctx, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range []*models.Hypothesis{h, stored} {
		if len(got.SupportedBy) != 0 || !slices.Equal(got.SourceFactIDs, []int64{fact}) {
			t.Fatalf("supported_by = %v, source_fact_ids = %v, want none and [%d]", got.SupportedBy, got.SourceFactIDs, fact)
		}
	}
}

// An old conversation consolidated today is stored after the belief, but what it
// says was said before it.
func TestIntegrationImportedHistoryIsNotEvidence(t *testing.T) {
	e := newEnv(t, nil)
	id := e.hypothesis(t, "the staging database rebuild happens every friday")

	sourced := func(content string, occurred time.Time) int64 {
		ep := e.rememberEpisode(t, content)
		fact := e.insertFact(t, content, nil)
		if _, err := e.b.pool.Exec(e.ctx,
			`UPDATE episodes SET occurred_at = $2 WHERE id = $1`, ep, occurred); err != nil {
			t.Fatal(err)
		}
		if _, err := e.b.pool.Exec(e.ctx,
			`INSERT INTO fact_sources (fact_id, episode_id) VALUES ($1, $2)`, fact, ep); err != nil {
			t.Fatal(err)
		}
		return fact
	}
	sourced("the staging database was rebuilt on a friday in april", time.Now().AddDate(0, -8, 0))
	fresh := sourced("the staging database was rebuilt again this friday", time.Now().Add(time.Minute))

	e.judge(t, &models.ConsolidationProgress{})
	if seen := e.r.evidenceSeen[id]; !slices.Equal(seen, []int64{fresh}) {
		t.Fatalf("judged against %v, want only [%d]", seen, fresh)
	}
}

// A verdict above the threshold becomes a status change instead of an evidence
// event. Without the confidence on that event, the log only ever shows the
// verdicts that fell short.
func TestIntegrationPromotionsLogTheVerdict(t *testing.T) {
	e := newEnv(t, nil)
	id := e.hypothesis(t, "the staging database rebuild happens every friday")

	cp := &models.ConsolidationProgress{}
	for _, step := range []struct {
		to         string
		confidence float64
	}{{"testing", 0.93}, {"corroborated", 0.97}} {
		fact := e.insertFact(t, "the staging database was rebuilt this friday", nil)
		e.r.evidence = []*reasoner.HypothesisEvidenceResult{
			{HypothesisID: id, Verdict: "supports", Confidence: float32(step.confidence), NewConfidence: 0.8},
		}
		e.judge(t, cp)

		var verdict string
		var confidence float64
		var considered int
		var factIDs []int64
		if err := e.b.pool.QueryRow(e.ctx,
			`SELECT COALESCE(detail->>'verdict', ''), COALESCE((detail->>'llm_confidence')::float8, 0),
			        COALESCE((detail->>'facts_considered')::int, 0),
			        ARRAY(SELECT jsonb_array_elements_text(detail->'fact_ids')::bigint)
			   FROM hypothesis_events WHERE hypothesis_id = $1 AND event = $2`,
			id, step.to).Scan(&verdict, &confidence, &considered, &factIDs); err != nil {
			t.Fatalf("%s: %v", step.to, err)
		}
		if verdict != "supports" || math.Abs(confidence-step.confidence) > 0.001 ||
			considered != 1 || !slices.Equal(factIDs, []int64{fact}) {
			t.Errorf("%s logged verdict %q, confidence %v, %d facts %v; want supports, %v, 1 fact [%d]",
				step.to, verdict, confidence, considered, factIDs, step.confidence, fact)
		}
	}
}

// A person moving a hypothesis to testing reached no verdict, so none is logged.
func TestIntegrationManualTestingLogsNoVerdict(t *testing.T) {
	e := newEnv(t, nil)
	id := e.hypothesis(t, "the staging database rebuild happens every friday")
	if _, err := e.b.UpdateHypothesisStatus(e.ctx, id, "testing"); err != nil {
		t.Fatal(err)
	}
	var empty bool
	if err := e.b.pool.QueryRow(e.ctx,
		`SELECT NOT COALESCE(detail ? 'llm_confidence', false)
		   FROM hypothesis_events WHERE hypothesis_id = $1 AND event = 'testing'`,
		id).Scan(&empty); err != nil {
		t.Fatal(err)
	}
	if !empty {
		t.Fatal("a manual transition was logged with a model confidence")
	}
}
