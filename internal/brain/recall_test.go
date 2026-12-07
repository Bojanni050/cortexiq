package brain

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/reranker"
	"sort"
	"time"
)

func TestKeywordQuery(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"only stopwords", "the of a", ""},
		{"dutch question", "Welke poort draait cortexiq?", "welke or poort or draait or cortexiq"},
		{"numbers kept", "cortexiq port 8445", "cortexiq or port or 8445"},
		{"deduplicated", "cortexiq  cortexiq CORTEXIQ", "cortexiq"},
		{"punctuation stripped", `Bo's "server" (v1.2)`, "bo or server or v1"},
		{"tsquery syntax neutralised", "x or y; DROP TABLE facts", "drop or table or facts"},
		{"single characters dropped", "a b c", ""},
	}
	for _, tt := range tests {
		if got := keywordQuery(tt.in); got != tt.want {
			t.Errorf("%s: keywordQuery(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestKeywordQueryCapsTerms(t *testing.T) {
	q := "aa bb cc dd ee ff gg hh ii jj kk ll mm nn oo"
	got := keywordQuery(q)
	want := "aa or bb or cc or dd or ee or ff or gg or hh or ii or jj or kk or ll"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func rr(ids ...int64) []RecallResult {
	out := make([]RecallResult, len(ids))
	for i, id := range ids {
		out[i] = RecallResult{ID: id, Score: 0.9 - float32(i)/10}
	}
	return out
}

func ids(rs []RecallResult) []int64 {
	var out []int64
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

func TestFuseNonHybridKeepsVectorOrderAndScore(t *testing.T) {
	got := fuse(rr(3, 1, 2), nil, 2, false, 0)
	if !reflect.DeepEqual(ids(got), []int64{3, 1}) {
		t.Fatalf("ids = %v", ids(got))
	}
	if got[0].Score != 0.9 || got[0].Match != "vector" {
		t.Errorf("score/match = %v/%q", got[0].Score, got[0].Match)
	}
}

func TestFuseHybridRewardsAgreement(t *testing.T) {
	// 5 is top of the vector list only; 7 is 2nd in vector and top in keyword.
	got := fuse(rr(5, 7), rr(7, 9), 10, true, 0)
	if got[0].ID != 7 || got[0].Match != "hybrid" {
		t.Fatalf("expected 7 first as hybrid, got %+v", got[0])
	}
	if got[0].Similarity == 0 {
		t.Error("hybrid vector hit should keep its cosine similarity")
	}
	for _, r := range got {
		if r.Score <= 0 || r.Score > 1 {
			t.Errorf("score %v out of (0,1]", r.Score)
		}
		if r.ID == 9 && (r.Match != "keyword" || r.Similarity != 0) {
			t.Errorf("keyword-only hit: %+v", r)
		}
	}
	if len(got) != 3 {
		t.Errorf("want 3 unique results, got %d", len(got))
	}
}

func TestFuseHybridScaleIndependentOfKeywordHits(t *testing.T) {
	got := fuse(rr(1), nil, 5, true, 0)
	if got[0].Score >= 0.9 || got[0].Match != "vector" {
		t.Errorf("hybrid with no keyword hits should use the fused scale, got %+v", got[0])
	}
}

func TestFuseLimit(t *testing.T) {
	if got := fuse(rr(1, 2, 3), rr(4, 5, 6), 4, true, 0); len(got) != 4 {
		t.Errorf("len = %d, want 4", len(got))
	}
}

func TestRelevantKeepsKeywordConfirmedAndStrongVectorHits(t *testing.T) {
	// rr() gives similarities 0.9, 0.8, 0.7 for ids 1, 2, 3 (vector list) and
	// 0.9, 0.8 for ids 7, 8 (keyword list; their score is a text rank, not cosine).
	got := fuse(rr(1, 2, 3), rr(3, 8), 10, true, 0.75)
	have := map[int64]string{}
	for _, r := range got {
		have[r.ID] = r.Match
	}
	if have[1] != "vector" || have[2] != "vector" {
		t.Errorf("strong vector hits must stay: %v", have)
	}
	if have[3] != "hybrid" {
		t.Errorf("id 3 is below the cutoff but keyword-confirmed, so it must stay as hybrid: %v", have)
	}
	if have[8] != "keyword" {
		t.Errorf("keyword-only hit must stay: %v", have)
	}
}

func TestRelevantDropsWeakVectorOnlyHits(t *testing.T) {
	weak := []RecallResult{{ID: 1, Score: 0.35}, {ID: 2, Score: 0.30}}
	if got := fuse(weak, nil, 10, true, 0.4); len(got) != 0 {
		t.Errorf("weak vector-only hits should be dropped, got %+v", got)
	}
	if got := fuse(weak, nil, 10, false, 0.4); len(got) != 0 {
		t.Errorf("cutoff must also apply without hybrid, got %+v", got)
	}
	if got := fuse(weak, nil, 10, true, 0); len(got) != 2 {
		t.Errorf("cutoff 0 must disable filtering, got %d", len(got))
	}
}

func TestRecencyFactor(t *testing.T) {
	hl := 168 * time.Hour
	if got := recencyFactor(0, 0, hl); got != 1 {
		t.Errorf("weight 0 must not change scores, got %v", got)
	}
	if got := recencyFactor(0, 0.3, hl); math.Abs(got-1) > 1e-9 {
		t.Errorf("brand new result keeps full score, got %v", got)
	}
	// One half-life: half of the 0.3 recency effect is gone.
	if got := recencyFactor(hl, 0.3, hl); math.Abs(got-0.85) > 1e-9 {
		t.Errorf("one half-life: want 0.85, got %v", got)
	}
	// Very old results converge on 1-weight, never below it.
	if got := recencyFactor(100*hl, 0.3, hl); got < 0.7 || got > 0.7001 {
		t.Errorf("very old: want ~0.7, got %v", got)
	}
	if got := recencyFactor(-time.Hour, 0.3, hl); got != 1 {
		t.Errorf("future timestamps count as brand new, got %v", got)
	}
}

func TestApplyBoostsRecencyReordersAndTruncates(t *testing.T) {
	now := time.Now()
	b := &Brain{config: Config{RecencyWeight: 0.5, RecencyHalfLife: 24 * time.Hour}}
	rs := []RecallResult{
		{ID: 1, Score: 0.9, refTime: now.Add(-30 * 24 * time.Hour)},
		{ID: 2, Score: 0.8, refTime: now},
	}
	got := applyBoosts(rs, 1, now, b.config)
	if len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("recent result should overtake a stale one, got %+v", got)
	}

	got = applyBoosts([]RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.95}}, 5, now, Config{})
	if got[0].ID != 1 || got[0].Score != 0.9 {
		t.Errorf("disabled recency must leave order and scores alone, got %+v", got)
	}
}

func TestImportanceFactor(t *testing.T) {
	if got := importanceFactor(0.1, 0); got != 1 {
		t.Errorf("weight 0 must not change scores, got %v", got)
	}
	if got := importanceFactor(1, 0.4); math.Abs(got-1) > 1e-9 {
		t.Errorf("importance 1 keeps the full score, got %v", got)
	}
	if got := importanceFactor(0, 0.4); math.Abs(got-0.6) > 1e-9 {
		t.Errorf("importance 0 keeps 1-weight, got %v", got)
	}
	if got := importanceFactor(0.5, 0.4); math.Abs(got-0.8) > 1e-9 {
		t.Errorf("neutral importance: want 0.8, got %v", got)
	}
	if got := importanceFactor(7, 0.4); got != 1 {
		t.Errorf("out-of-range importance is clamped, got %v", got)
	}
}

func TestApplyBoostsImportanceOvertakes(t *testing.T) {
	b := &Brain{config: Config{ImportanceWeight: 0.5}}
	rs := []RecallResult{
		{ID: 1, Score: 0.9, Importance: 0.1},
		{ID: 2, Score: 0.8, Importance: 1},
	}
	got := applyBoosts(rs, 5, time.Now(), b.config)
	if got[0].ID != 2 {
		t.Fatalf("important result should overtake, got %+v", got)
	}
	if got[0].Score > 1 {
		t.Errorf("scores must stay within 0..1, got %v", got[0].Score)
	}
}

// Fact and episode ids are separate sequences that overlap, so every result must
// say which table its id lives in: DELETE /api/v1/facts/<episode id> would take
// an unrelated fact with it.
func TestTypedIDNamesTheTable(t *testing.T) {
	fact := RecallResult{ID: 7}
	fact.typedID("fact")
	if fact.FactID == nil || *fact.FactID != 7 || fact.EpisodeID != nil {
		t.Fatalf("fact result: %+v", fact)
	}

	episode := RecallResult{ID: 7}
	episode.typedID("episode")
	if episode.EpisodeID == nil || *episode.EpisodeID != 7 || episode.FactID != nil {
		t.Fatalf("episode result: %+v", episode)
	}

	blob, err := json.Marshal(episode)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(blob), `"episode_id":7`) || strings.Contains(string(blob), "fact_id") {
		t.Fatalf("episode json = %s", blob)
	}
	blob, err = json.Marshal(fact)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(blob), `"fact_id":7`) || strings.Contains(string(blob), "episode_id") {
		t.Fatalf("fact json = %s", blob)
	}
}

func TestFuseRecordsEachArmsRank(t *testing.T) {
	vec := rr(1, 2, 3) // ranks 1..3 in the vector arm
	kw := rr(3, 9)     // 3 is the keyword arm's top hit; 9 only the keyword arm found
	byID := map[int64]RecallResult{}
	for _, r := range fuse(vec, kw, 10, true, 0) {
		byID[r.ID] = r
	}
	if r := byID[3]; r.vecRank != 3 || r.kwRank != 1 {
		t.Errorf("id 3: vector rank %d, keyword rank %d, want 3 and 1", r.vecRank, r.kwRank)
	}
	if r := byID[9]; r.vecRank != 0 || r.kwRank != 2 {
		t.Errorf("id 9: vector rank %d, keyword rank %d, want 0 (absent) and 2", r.vecRank, r.kwRank)
	}
	if r := byID[1]; r.kwRank != 0 || r.vecRank != 1 {
		t.Errorf("id 1: vector rank %d, keyword rank %d, want 1 and 0 (absent)", r.vecRank, r.kwRank)
	}

	plain := fuse(rr(5, 6), nil, 10, false, 0)
	if plain[0].vecRank != 1 || plain[1].vecRank != 2 {
		t.Errorf("non-hybrid ranks = %d, %d, want 1, 2", plain[0].vecRank, plain[1].vecRank)
	}
}

func TestApplyBoostsRecordsFactorsForTheTrace(t *testing.T) {
	now := time.Now()
	b := &Brain{config: Config{RecencyWeight: 0.5, RecencyHalfLife: 24 * time.Hour, ImportanceWeight: 0.4}}
	got := applyBoosts([]RecallResult{{ID: 1, Score: 0.8, Importance: 0, refTime: now}}, 5, now, b.config)
	r := got[0]
	if r.fusedScore != 0.8 {
		t.Errorf("fused score = %v, want the score before boosts (0.8)", r.fusedScore)
	}
	if math.Abs(r.importanceF-0.6) > 1e-9 || math.Abs(r.recencyF-1) > 1e-9 {
		t.Errorf("factors = recency %v, importance %v, want 1 and 0.6", r.recencyF, r.importanceF)
	}
	if tr := r.trace(); tr.FusedScore != 0.8 || tr.ImportanceFactor != 0.6 {
		t.Errorf("trace = %+v", tr)
	}

	off := applyBoosts([]RecallResult{{ID: 1, Score: 0.7}}, 5, now, Config{})
	if off[0].recencyF != 1 || off[0].importanceF != 1 || off[0].fusedScore != 0.7 {
		t.Errorf("with weighting off the factors must be 1, got %+v", off[0])
	}
}

func TestRecallOptionsIncludes(t *testing.T) {
	for _, tt := range []struct {
		types           []string
		facts, episodes bool
	}{
		{nil, true, true},
		{[]string{"fact"}, true, false},
		{[]string{"episode"}, false, true},
		{[]string{"fact", "episode"}, true, true},
	} {
		f, e := RecallOptions{Types: tt.types}.includes()
		if f != tt.facts || e != tt.episodes {
			t.Errorf("types %v: facts %v episodes %v, want %v %v", tt.types, f, e, tt.facts, tt.episodes)
		}
	}
}

func TestNilTraceRecordsNothing(t *testing.T) {
	var tr *RecallTrace
	stage := tr.stage(time.Now())
	stage("embed", 1) // must not panic
}

func TestRecallTraceStagesAreRecordedInOrder(t *testing.T) {
	tr := &RecallTrace{}
	stage := tr.stage(time.Now())
	stage("embed", 0)
	stage("facts_vector", 12)
	if len(tr.Stages) != 2 || tr.Stages[0].Name != "embed" || tr.Stages[1].Count != 12 {
		t.Errorf("stages = %+v", tr.Stages)
	}
}

func TestFuseArmsGraphArmAddsRankAndKeepsScaleFixed(t *testing.T) {
	vec := rr(1, 2)
	kw := rr(2)
	graph := rr(7, 1) // 7 is found by the graph arm alone

	got := fuseArms([]rankedArm{{"vector", vec}, {"keyword", kw}, {"graph", graph}}, 3, 10, 0.9)
	byID := map[int64]RecallResult{}
	for _, r := range got {
		byID[r.ID] = r
	}
	if r := byID[7]; r.Match != "graph" || r.graphRank != 1 || r.vecRank != 0 {
		t.Errorf("graph-only result = match %q, graph rank %d, vector rank %d", r.Match, r.graphRank, r.vecRank)
	}
	if byID[7].ID != 7 {
		t.Fatal("a graph-only result must survive the similarity cutoff")
	}
	if r := byID[1]; r.Match != "hybrid" || r.vecRank != 1 || r.graphRank != 2 {
		t.Errorf("id 1 = match %q, vector %d, graph %d, want hybrid, 1, 2", r.Match, r.vecRank, r.graphRank)
	}

	// The scale depends on the configuration, not on what the arms returned: a
	// result ranked first everywhere scores 1, one ranked first by a single arm
	// scores the same whether or not the other arms found anything.
	all := fuseArms([]rankedArm{{"vector", rr(1)}, {"keyword", rr(1)}, {"graph", rr(1)}}, 3, 10, 0)
	if math.Abs(float64(all[0].Score)-1) > 1e-6 {
		t.Errorf("top of all three arms = %v, want 1", all[0].Score)
	}
	alone := fuseArms([]rankedArm{{"vector", rr(1)}, {"keyword", nil}, {"graph", nil}}, 3, 10, 0)
	withEmpty := fuseArms([]rankedArm{{"vector", rr(1)}}, 3, 10, 0)
	if alone[0].Score != withEmpty[0].Score {
		t.Errorf("empty arms changed the scale: %v vs %v", alone[0].Score, withEmpty[0].Score)
	}
}

func TestFuseTwoArmsIsUnchangedByTheGeneralisation(t *testing.T) {
	// fuse delegates to fuseArms with scale 2: the pre-graph behaviour.
	want := fuseArms([]rankedArm{{"vector", rr(1, 2)}, {"keyword", rr(1, 3)}}, 2, 10, 0)
	got := fuse(rr(1, 2), rr(1, 3), 10, true, 0)
	if !reflect.DeepEqual(ids(got), ids(want)) {
		t.Errorf("fuse order %v, want %v", ids(got), ids(want))
	}
	if got[0].Score != 1 {
		t.Errorf("top of both lists = %v, want 1", got[0].Score)
	}
}

func TestLoadGraphCorpusAndQueriesValidate(t *testing.T) {
	good := `{"kind":"fact","id":"f1","entity":"pgvector","content":"a"}
{"kind":"fact","id":"f2","entity":"PostgreSQL","content":"b"}
{"kind":"rel","from":"pgvector","type":"extends","to":"postgresql"}
`
	facts, rels, err := LoadGraphCorpus(strings.NewReader(good))
	if err != nil || len(facts) != 2 || len(rels) != 1 {
		t.Fatalf("good corpus: %v, %d facts, %d rels", err, len(facts), len(rels))
	}
	if rels[0].Confidence != 0.8 {
		t.Errorf("a missing confidence defaults to 0.8, got %v", rels[0].Confidence)
	}

	for name, bad := range map[string]string{
		"unknown kind":        `{"kind":"x","id":"f1"}`,
		"fact without entity": `{"kind":"fact","id":"f1","content":"a"}`,
		"duplicate id":        `{"kind":"fact","id":"f1","entity":"e","content":"a"}` + "\n" + `{"kind":"fact","id":"f1","entity":"e","content":"b"}`,
		"relation to nothing": `{"kind":"fact","id":"f1","entity":"e","content":"a"}` + "\n" + `{"kind":"rel","from":"e","type":"t","to":"ghost"}`,
	} {
		if _, _, err := LoadGraphCorpus(strings.NewReader(bad)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	if _, err := LoadGraphQueries(strings.NewReader(`{"id":"q","kind":"direct","query":"x","expect":["f1"]}`), facts); err != nil {
		t.Errorf("good query: %v", err)
	}
	for name, bad := range map[string]string{
		"unknown fact": `{"id":"q","kind":"direct","query":"x","expect":["f9"]}`,
		"bad kind":     `{"id":"q","kind":"confuser","query":"x","expect":["f1"]}`,
	} {
		if _, err := LoadGraphQueries(strings.NewReader(bad), facts); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestShippedGraphSetLoads(t *testing.T) {
	cf, err := os.Open("../../eval/graph_corpus.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer cf.Close()
	facts, rels, err := LoadGraphCorpus(cf)
	if err != nil {
		t.Fatal(err)
	}
	qf, err := os.Open("../../eval/graph_queries.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer qf.Close()
	qs, err := LoadGraphQueries(qf, facts)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, q := range qs {
		kinds[q.Kind]++
	}
	for _, k := range []string{GraphQueryDirect, GraphQueryNeighbour, GraphQueryControl, GraphQueryDistractor} {
		if kinds[k] == 0 {
			t.Errorf("the shipped question set has no %s question", k)
		}
	}
	if len(rels) == 0 {
		t.Error("the shipped corpus has no relationships")
	}
}

func TestCompareGraphRunsListsOnlyMovedQuestions(t *testing.T) {
	without := RecallEvalReport{Outcomes: []QueryOutcome{{ID: "a", Rank: 0}, {ID: "b", Rank: 1}, {ID: "c", Rank: 3}}}
	with := RecallEvalReport{Outcomes: []QueryOutcome{{ID: "a", Rank: 2}, {ID: "b", Rank: 1}, {ID: "c", Rank: 4}}}
	got := CompareGraphRuns(without, with)
	if len(got) != 2 || got[0].ID != "a" || got[0].RankWith != 2 || got[1].ID != "c" || got[1].RankWithout != 3 {
		t.Errorf("changes = %+v", got)
	}
}

// fakeReranker hands out fixed scores so the rerank plumbing can be tested
// without a cross-encoder endpoint. nil scores mean "did not judge".
type fakeReranker struct {
	scores map[int]float32
	err    error
	calls  int
}

func (f *fakeReranker) Rerank(ctx context.Context, query string, candidates []reranker.Candidate) ([]reranker.Scored, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	var out []reranker.Scored
	for i := range candidates {
		if s, ok := f.scores[i]; ok {
			out = append(out, reranker.Scored{Index: i, Score: s})
		}
	}
	return out, nil
}

func TestRerankWithoutRerankerIsANoop(t *testing.T) {
	b := &Brain{config: Config{}}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}}
	got := b.rerank(context.Background(), "q", rs)
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Errorf("rerank without reranker = %+v, want unchanged", got)
	}
}

// bootstrap wires the reranker as Config{Reranker: reranker.NewHTTP(url, key, model)}
// and leaves the model empty when none is configured. That value must read as "off":
// it used to be a nil *HTTP inside a non-nil interface, so the nil check missed it
// and the first recall with two or more candidates crashed on a nil receiver.
func TestRerankWithTheUnconfiguredConstructorResultIsANoop(t *testing.T) {
	b := &Brain{config: Config{Reranker: reranker.NewHTTP("http://reranker.invalid", "key", "")}}
	if b.config.Reranker != nil {
		t.Fatal("an empty model must leave Config.Reranker truly nil, not a typed nil")
	}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}}
	got := b.rerank(context.Background(), "q", rs)
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 {
		t.Errorf("rerank = %+v, want unchanged", got)
	}
}

func TestRerankReordersByCrossEncoderScore(t *testing.T) {
	f := &fakeReranker{scores: map[int]float32{0: 0.1, 1: 0.9}}
	b := &Brain{config: Config{Reranker: f}}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}}
	got := b.rerank(context.Background(), "q", rs)
	if got[0].ID != 2 || got[1].ID != 1 {
		t.Errorf("rerank = [%d %d], want [2 1]", got[0].ID, got[1].ID)
	}
	if got[0].Score != 0.9 || got[1].Score != 0.1 {
		t.Errorf("scores = [%v %v], want cross-encoder scores", got[0].Score, got[1].Score)
	}
	if f.calls != 1 {
		t.Errorf("calls = %d, want 1", f.calls)
	}
}

func TestRerankUnevaluatedCandidatesKeepOrderBehindRescored(t *testing.T) {
	// The cross-encoder only judged index 1; index 0 and 2 keep their fused
	// order behind the one rescored candidate.
	f := &fakeReranker{scores: map[int]float32{1: 0.5}}
	b := &Brain{config: Config{Reranker: f}}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}, {ID: 3, Score: 0.7}}
	got := b.rerank(context.Background(), "q", rs)
	if got[0].ID != 2 {
		t.Errorf("first = %d, want 2", got[0].ID)
	}
	if got[1].ID != 1 || got[2].ID != 3 {
		t.Errorf("rest = [%d %d], want [1 3]", got[1].ID, got[2].ID)
	}
}

func TestRerankFailureFallsBackToFusedOrder(t *testing.T) {
	f := &fakeReranker{err: errors.New("endpoint down")}
	b := &Brain{config: Config{Reranker: f}}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}}
	got := b.rerank(context.Background(), "q", rs)
	if got[0].ID != 1 || got[1].ID != 2 {
		t.Errorf("rerank on failure = %+v, want fused order", got)
	}
}

func TestRerankCandidatesCapLimitsTheScoredPool(t *testing.T) {
	f := &fakeReranker{scores: map[int]float32{0: 1.0}}
	b := &Brain{config: Config{Reranker: f, RerankCandidates: 2}}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}, {ID: 3, Score: 0.7}}
	got := b.rerank(context.Background(), "q", rs)
	if got[0].ID != 1 {
		t.Errorf("first = %d, want 1 (rescored)", got[0].ID)
	}
	if len(got) != 3 {
		t.Errorf("len = %d, want 3", len(got))
	}
}

// Everything after rerank sorts on Score: applyBoosts, then the merge of facts
// and episodes. An unjudged candidate keeping its fused score would climb back
// above judged ones there, because a fused score is usually the higher number.
func TestRerankUnjudgedStayBehindAfterSortingOnScore(t *testing.T) {
	f := &fakeReranker{scores: map[int]float32{0: 0.30, 1: 0.12}}
	b := &Brain{config: Config{Reranker: f, RerankCandidates: 2}}
	rs := []RecallResult{{ID: 1, Score: 0.9}, {ID: 2, Score: 0.8}, {ID: 3, Score: 0.7}, {ID: 4, Score: 0.6}}
	got := applyBoosts(b.rerank(context.Background(), "q", rs), 4, time.Now(), Config{})
	sort.SliceStable(got, func(i, j int) bool { return got[i].Score > got[j].Score })
	for i, want := range []int64{1, 2, 3, 4} {
		if got[i].ID != want {
			t.Fatalf("position %d = id %d (score %v), want %d", i, got[i].ID, got[i].Score, want)
		}
	}
	if !(got[2].Score < got[1].Score && got[3].Score < got[2].Score) {
		t.Errorf("unjudged scores = %v, %v, want strictly below %v and in fused order",
			got[2].Score, got[3].Score, got[1].Score)
	}
}

func TestRecallOptionsIncludesWork(t *testing.T) {
	for _, tt := range []struct {
		types           []string
		failures, goals bool
	}{
		{nil, false, false}, // never searched by default
		{[]string{"fact", "episode"}, false, false},
		{[]string{"failure"}, true, false},
		{[]string{"goal"}, false, true},
		{[]string{"fact", "failure", "goal"}, true, true},
	} {
		f, g := RecallOptions{Types: tt.types}.includesWork()
		if f != tt.failures || g != tt.goals {
			t.Errorf("types %v: failures %v goals %v, want %v %v", tt.types, f, g, tt.failures, tt.goals)
		}
	}
}

func TestTypedIDNamesTheRightTable(t *testing.T) {
	for kind, get := range map[string]func(RecallResult) *int64{
		"fact":    func(r RecallResult) *int64 { return r.FactID },
		"episode": func(r RecallResult) *int64 { return r.EpisodeID },
		"failure": func(r RecallResult) *int64 { return r.FailureID },
		"goal":    func(r RecallResult) *int64 { return r.GoalID },
	} {
		r := RecallResult{ID: 7}
		r.typedID(kind)
		if p := get(r); p == nil || *p != 7 {
			t.Errorf("%s: typed id not set", kind)
		}
		n := 0
		for _, p := range []*int64{r.FactID, r.EpisodeID, r.FailureID, r.GoalID} {
			if p != nil {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s: %d typed ids set, want exactly 1", kind, n)
		}
	}
}

func TestRouteTypes(t *testing.T) {
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"what did we try that failed with the deploy", []string{"failure"}},
		{"wat hebben we al geprobeerd voor de import", []string{"failure"}},
		{"that didn't work last time", []string{"failure"}},
		{"dat werkte niet", []string{"failure"}},
		{"what is the goal for the migration", []string{"goal"}},
		{"wat zijn de doelen van dit project", []string{"goal"}},
		{"what failed and what is the roadmap", []string{"failure", "goal"}},
		// no cue, or the cue only appears inside a longer word
		{"which port does the mcp server use", nil},
		{"goalkeeper tryout", nil},
		{"CORTEXIQ_RECALL_RECENCY_WEIGHT", nil},
		{"", nil},
	} {
		got := routeTypes(tt.query)
		if strings.Join(got, ",") != strings.Join(tt.want, ",") {
			t.Errorf("routeTypes(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

// Routing may only widen a recall, and the existing recall question set contains
// no cue, so switching it on cannot change those measurements.
func TestRouteTypesLeavesTheRecallEvalAlone(t *testing.T) {
	f, err := os.Open("../../eval/recall_queries.jsonl")
	if err != nil {
		t.Skipf("eval set not found: %v", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var q struct {
			ID    string `json:"id"`
			Query string `json:"query"`
		}
		if err := json.Unmarshal(sc.Bytes(), &q); err != nil || q.Query == "" {
			continue
		}
		if got := routeTypes(q.Query); len(got) > 0 {
			t.Errorf("%s %q is routed to %v; the eval set must stay unaffected", q.ID, q.Query, got)
		}
	}
}
