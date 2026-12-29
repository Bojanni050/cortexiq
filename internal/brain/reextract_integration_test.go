// Modifications copyright (c) 2026 Bojan van der Heide
package brain

// Integration test: a re-extraction picks up only consolidated episodes without
// a fact. Skipped unless CORTEXIQ_TEST_DSN is set.

import (
	"strings"
	"testing"
)

func TestIntegrationReextractOnlyFactlessEpisodes(t *testing.T) {
	e := newEnv(t, nil)
	long := "CortexIQ keeps this statement " + strings.Repeat("with enough words ", 12)
	episode := func(content string) int64 {
		t.Helper()
		id, err := e.b.Remember(e.ctx, e.ns, content, nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	lost := episode(long)
	covered := episode("Gaia stores a different thing " + strings.Repeat("in another place ", 14))
	short := episode("too short")
	factID := e.insertFact(t, "covered already", nil)
	if _, err := e.b.pool.Exec(e.ctx, `INSERT INTO fact_sources (fact_id, episode_id) VALUES ($1, $2)`, factID, covered); err != nil {
		t.Fatal(err)
	}

	count := func(opts ReextractOptions) ReextractReport {
		t.Helper()
		rep, err := e.b.Reextract(e.ctx, e.ns, opts)
		if err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if rep := count(ReextractOptions{}); rep.Candidates != 0 {
		t.Fatalf("before the checkpoint passed them: candidates = %d, want 0", rep.Candidates)
	}
	if _, err := e.b.pool.Exec(e.ctx,
		`INSERT INTO consolidation_progress (namespace_id, last_episode_id) VALUES ($1, $2)
		 ON CONFLICT (namespace_id) DO UPDATE SET last_episode_id = $2`, e.nsID, short); err != nil {
		t.Fatal(err)
	}

	rep := count(ReextractOptions{Preview: true})
	if rep.Candidates != 1 || len(rep.Items) != 1 || rep.Items[0].EpisodeID != lost || len(rep.Items[0].Facts) != 1 || rep.Created != 0 {
		t.Fatalf("preview = %+v, want one fact for episode %d and nothing stored", rep, lost)
	}
	if rep := count(ReextractOptions{Apply: true}); rep.Created != 1 {
		t.Fatalf("apply = %+v, want one fact stored", rep)
	}
	if rep := count(ReextractOptions{}); rep.Candidates != 0 {
		t.Errorf("after apply: candidates = %d, want 0", rep.Candidates)
	}
}
