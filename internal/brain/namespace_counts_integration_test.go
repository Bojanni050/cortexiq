package brain

import "testing"

// A namespace counts what is in it and everything under it, and not what is in
// a sibling that merely shares the start of its name.
func TestIntegrationNamespaceCountsFollowTheTree(t *testing.T) {
	e := newEnv(t, nil)
	create := func(slug string) int64 {
		t.Helper()
		id, err := e.b.CreateNamespace(e.ctx, slug, slug, "")
		if err != nil {
			t.Fatalf("CreateNamespace(%q): %v", slug, err)
		}
		return id
	}
	childID := create(e.ns + "/child")
	siblingID := create(e.ns + "-sibling")

	e.insertFact(t, "parent fact", nil)
	e.insertFactIn(t, childID, "child fact one")
	e.insertFactIn(t, childID, "child fact two")
	deleted := e.insertFactIn(t, childID, "deleted child fact")
	if _, err := e.b.pool.Exec(e.ctx, "UPDATE facts SET deleted_at = now() WHERE id = $1", deleted); err != nil {
		t.Fatal(err)
	}
	e.insertFactIn(t, siblingID, "sibling fact")

	counts, err := e.b.NamespaceCounts(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		id   int64
		want int
	}{{"parent", e.nsID, 3}, {"child", childID, 2}, {"sibling", siblingID, 1}} {
		if got := counts[c.id].Facts; got != c.want {
			t.Errorf("%s facts = %d, want %d", c.name, got, c.want)
		}
	}
	listed, err := e.b.CountFacts(e.ctx, []string{e.ns}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if listed != counts[e.nsID].Facts {
		t.Errorf("facts list says %d, namespace counts say %d", listed, counts[e.nsID].Facts)
	}
}
