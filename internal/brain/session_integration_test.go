package brain

import (
	"testing"
	"time"
)

// A conversation written as separate turns under one ref reads back whole:
// oldest first, other refs and retired turns left out.
func TestIntegrationListEpisodesByRef(t *testing.T) {
	e := newEnv(t, nil)
	ref := "session:" + e.ns
	start := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	put := func(content, ref string, minute int) int64 {
		t.Helper()
		at := start.Add(time.Duration(minute) * time.Minute)
		id, err := e.b.RememberWith(e.ctx, e.ns, content, RememberOptions{
			OccurredAt: &at, Importance: DefaultImportance, ExternalRefs: []string{ref},
		})
		if err != nil {
			t.Fatalf("RememberWith: %v", err)
		}
		return id
	}
	second := put("the deploy uses a verified database backup", ref, 2)
	first := put("which backup does the deploy take first", ref, 1)
	put("an unrelated turn from another conversation", ref+"-other", 3)
	gone := put("a turn that gets retracted afterwards", ref, 4)
	if _, err := e.b.RetractEpisodeByID(e.ctx, gone, "test", "test"); err != nil {
		t.Fatalf("RetractEpisodeByID: %v", err)
	}

	got, n, err := e.b.ListEpisodesByRef(e.ctx, []string{e.ns}, ref, Pagination{})
	if err != nil {
		t.Fatalf("ListEpisodesByRef: %v", err)
	}
	if n != 2 || len(got) != 2 || got[0].ID != first || got[1].ID != second {
		t.Fatalf("got %d (total %d) %v, want [%d %d]", len(got), n, got, first, second)
	}
	one, err := e.b.GetEpisode(e.ctx, first)
	if err != nil || len(one.ExternalRefs) != 1 || one.ExternalRefs[0] != ref {
		t.Fatalf("GetEpisode refs = %v, err %v", one, err)
	}
}
