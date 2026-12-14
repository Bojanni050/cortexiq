package brain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

const lmeSample = `[
 {"question_id":"a","question_type":"multi-session","question":"q?","answer":3,
  "answer_session_ids":["s1","s2"],"haystack_session_ids":["s1","s2"],
  "haystack_dates":["2023/04/10 (Mon) 17:50","2023/04/11 (Tue) 09:00"],
  "haystack_sessions":[[{"role":"user","content":"one","has_answer":true}],[{"role":"assistant","content":"two"}]]},
 {"question_id":"b_abs","question_type":"multi-session","question":"q?","answer":"unknown",
  "answer_session_ids":["s1"],"haystack_session_ids":["s1"],"haystack_dates":["x"],"haystack_sessions":[[]]},
 {"question_id":"c","question_type":"single-session-user","question":"q?","answer":"x",
  "answer_session_ids":["s1"],"haystack_session_ids":["s1"],"haystack_dates":["x"],"haystack_sessions":[[]]}
]`

func TestReadLongMemEval(t *testing.T) {
	all, err := ReadLongMemEval(strings.NewReader(lmeSample), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].QuestionID != "a" || all[1].QuestionID != "c" {
		t.Fatalf("abstention not skipped: %+v", all)
	}
	multi, err := ReadLongMemEval(strings.NewReader(lmeSample), []string{"multi-session"}, 0)
	if err != nil || len(multi) != 1 {
		t.Fatalf("type filter: %d items, %v", len(multi), err)
	}
	one, err := ReadLongMemEval(strings.NewReader(lmeSample), nil, 1)
	if err != nil || len(one) != 1 {
		t.Fatalf("max: %d items, %v", len(one), err)
	}
	if _, err := ReadLongMemEval(strings.NewReader(`{"items":[]}`), nil, 0); err == nil {
		t.Fatal("an object must be refused")
	}
	if _, err := ReadLongMemEval(strings.NewReader(lmeSample), []string{"nope"}, 0); err == nil {
		t.Fatal("an empty selection must be an error")
	}
}

func TestLMEChunks(t *testing.T) {
	turns := []LongMemEvalTurn{
		{Role: "user", Content: strings.Repeat("a", 60)},
		{Role: "assistant", Content: strings.Repeat("é", 150)},
		{Role: "user", Content: "end"},
	}
	chunks := lmeChunks("2023/04/10", turns, 120)
	var joined strings.Builder
	for _, c := range chunks {
		if len(c) > 120 {
			t.Errorf("chunk of %d bytes", len(c))
		}
		if !utf8.ValidString(c) || !strings.HasPrefix(c, "[Conversation on 2023/04/10]\n") {
			t.Errorf("bad chunk %q", c)
		}
		joined.WriteString(c)
	}
	s := joined.String()
	if strings.Count(s, "é") != 150 || strings.Count(s, "a") < 60 || !strings.Contains(s, "user: end") {
		t.Errorf("content lost: %q", s)
	}
	if got := lmeChunks("d", nil, 120); len(got) != 0 {
		t.Errorf("empty session gave %v", got)
	}
}

func TestScoreLongMemEval(t *testing.T) {
	hits := func(a, b int) []LongMemEvalHit {
		return []LongMemEvalHit{{Limit: 10, Found: a}, {Limit: 30, Found: b}}
	}
	rep := ScoreLongMemEval([]LongMemEvalOutcome{
		{ID: "1", Type: "multi-session", Evidence: 2, Hits: hits(1, 2)},
		{ID: "2", Type: "multi-session", Evidence: 2, Hits: hits(0, 0)},
		{ID: "3", Type: "temporal-reasoning", Evidence: 1, Hits: hits(1, 0)},
		{ID: "4", Type: "temporal-reasoning", Evidence: 1, Error: "boom"},
	}, []int{10, 30})

	if rep.Failed != 1 || rep.Overall.Items != 3 || rep.Overall.Gained != 1 || rep.Overall.Lost != 1 {
		t.Fatalf("overall: %+v failed %d", rep.Overall, rep.Failed)
	}
	m := rep.Types["multi-session"]
	if m.Stats[0].Any != 0.5 || m.Stats[0].All != 0 || m.Stats[1].All != 0.5 {
		t.Fatalf("multi-session: %+v", m.Stats)
	}
}

func TestIntegrationEvalLongMemEval(t *testing.T) {
	e := newEnv(t, nil)
	items := []LongMemEvalItem{{
		QuestionID: "q1", QuestionType: "multi-session", Question: "embedding_cache",
		AnswerSessionIDs:   []string{"s2"},
		HaystackSessionIDs: []string{"s1", "s2"},
		HaystackDates:      []string{"2023/04/10 (Mon) 17:50", "2023/04/11 (Tue) 09:00"},
		HaystackSessions: [][]LongMemEvalTurn{
			{{Role: "user", Content: "Backups are written daily to the backups directory."}},
			{{Role: "user", Content: "The embedding_cache table stores vectors per text and model."}},
		},
	}}

	count := func() int {
		var n int
		if err := e.b.pool.QueryRow(e.ctx, "SELECT count(*) FROM namespaces WHERE slug LIKE '/eval/lme-%'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()

	rep, err := e.b.EvalLongMemEval(e.ctx, items, LongMemEvalOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Both sessions fit in either limit, so both limits must find the evidence
	// although it is dated years before it was stored.
	if rep.Failed != 0 || len(rep.Overall.Stats) != 2 || rep.Overall.Stats[0].All != 1 || rep.Overall.Stats[1].All != 1 {
		t.Errorf("report = %+v, outcomes = %+v", rep.Overall, rep.Outcomes)
	}
	if after := count(); after != before {
		t.Errorf("temporary namespaces: %d before, %d after; the run must clean up", before, after)
	}
}
