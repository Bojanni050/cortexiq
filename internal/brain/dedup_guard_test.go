package brain

import "testing"

func TestMergeWouldLose(t *testing.T) {
	cases := []struct {
		name, existing, incoming string
		want                     bool
	}{
		{"changed number", "the threshold is 0.85", "the threshold is 0.90", true},
		{"changed version", "v0.1.153 is on production", "v0.1.154 is on production", true},
		{"old and new value", "the threshold is 0.85", "the threshold went from 0.85 to 0.90", true},
		{"added negation", "the backup is enabled", "the backup is not enabled", true},
		{"dropped negation", "de back-up staat niet aan", "de back-up staat aan", true},
		{"contraction", "the hook runs", "the hook doesn't run", true},
		{"decimal comma", "the threshold is 0.9", "de drempel is 0,90", false},
		{"both negated", "there is no migration", "er is geen migratie", false},
		{"leading zero", "released on 2026-12-04", "released on 4 December 2026", false},
		{"incoming says less", "v0.1.153 released on 2026-12-24", "v0.1.153 is released", false},
		{"rewording", "the server listens on port 8080", "port 8080 is where the server listens", false},
		{"not as part of a word", "a note about another notion", "a remark", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mergeWouldLose(c.existing, c.incoming); got != c.want {
				t.Errorf("mergeWouldLose(%q, %q) = %v, want %v", c.existing, c.incoming, got, c.want)
			}
		})
	}
}

func TestPickDedupTargetSkipsLossyDuplicate(t *testing.T) {
	ask := func(nearestFact) (bool, error) {
		t.Fatal("a lossy clear duplicate must not reach review")
		return false, nil
	}
	_, merged, _, err := pickDedupTarget([]nearestFact{{ID: 1, Score: 0.97, Lossy: true}}, 0.85, 0.80, ask)
	if err != nil || merged {
		t.Fatalf("merged=%v err=%v, want the fact stored as new", merged, err)
	}
	// The twin with the same values further down is still found.
	id, merged, _, err := pickDedupTarget(
		[]nearestFact{{ID: 1, Score: 0.97, Lossy: true}, {ID: 2, Score: 0.93}}, 0.85, 0.80, ask)
	if err != nil || !merged || id != 2 {
		t.Fatalf("id=%d merged=%v err=%v, want 2", id, merged, err)
	}
}

// The route the bug took: consolidation must keep the newer statement.
func TestIntegrationConsolidationKeepsChangedValue(t *testing.T) {
	for _, c := range []struct{ name, before, after string }{
		{"number", "the dedup threshold of the cortexiq server is 0.85", "the dedup threshold of the cortexiq server is 0.90"},
		{"negation", "the nightly backup of the production database is enabled", "the nightly backup of the production database is not enabled"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t, nil)
			for _, text := range []string{c.before, c.after} {
				if _, err := e.b.Remember(e.ctx, e.ns, text, nil); err != nil {
					t.Fatal(err)
				}
				if _, err := e.b.ConsolidateByID(e.ctx, e.nsID); err != nil {
					t.Fatal(err)
				}
			}
			var n int
			if err := e.b.pool.QueryRow(e.ctx,
				"SELECT count(*) FROM facts WHERE namespace_id = $1 AND deleted_at IS NULL AND content = $2",
				e.nsID, c.after).Scan(&n); err != nil || n != 1 {
				t.Fatalf("facts with the newer statement = %d (err %v), want 1", n, err)
			}
		})
	}
}

// A fact without a number must not bridge two facts that disagree.
func TestIntegrationDedupeFactsKeepsDifferentValuesApart(t *testing.T) {
	e := newEnv(t, nil)
	e.insertFact(t, "the cortexiq server listens on port 8080 for requests", nil)
	e.insertFact(t, "the cortexiq server listens on port for requests", nil)
	e.insertFact(t, "the cortexiq server listens on port 9090 for requests", nil)

	res, err := e.b.DedupeFacts(e.ctx, DedupeOptions{Namespaces: []string{e.ns}, Threshold: 0.85})
	if err != nil {
		t.Fatal(err)
	}
	if res.FactsMerged != 0 {
		t.Fatalf("result = %+v, want nothing merged: each pair loses a number", res)
	}
}

func TestUnionLosslessRefusesBridge(t *testing.T) {
	contents := map[int64]string{1: "port 8080", 2: "the port", 3: "port 9090"}
	u := newUnionFind()
	// As if review accepted both pairs that run through the fact without a number.
	unionLossless(u, contents, 1, 2)
	unionLossless(u, contents, 2, 3)
	if u.find(1) == u.find(3) {
		t.Fatal("facts with different ports ended up in one group")
	}
}
