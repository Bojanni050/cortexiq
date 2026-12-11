package brain

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// A zoom must return the neighbours of an episode in time order, never the hit
// itself, and must treat a namespace the caller did not name exactly like an id
// that does not exist.
func TestIntegrationZoomEpisodeNeighboursAndNamespace(t *testing.T) {
	e := newEnv(t, nil)
	base := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)

	var ids []int64
	for i := 0; i < 7; i++ {
		at := base.Add(time.Duration(i) * time.Minute)
		id, err := e.b.RememberWith(e.ctx, e.ns, fmt.Sprintf("Zoomprobe note %d on the invoicing cron of the ledgerx service.", i), RememberOptions{OccurredAt: &at})
		if err != nil {
			t.Fatalf("remember %d: %v", i, err)
		}
		ids = append(ids, id)
	}

	res, err := e.b.ZoomEpisode(e.ctx, []string{e.ns}, ids[3], 2)
	if err != nil {
		t.Fatalf("ZoomEpisode: %v", err)
	}
	if res.Hit.ID != ids[3] || res.Hit.Truncated {
		t.Fatalf("hit = %+v, want episode %d in full", res.Hit, ids[3])
	}
	want := func(side string, got []ZoomItem, wantIDs ...int64) {
		t.Helper()
		if len(got) != len(wantIDs) {
			t.Fatalf("%s has %d items, want %d", side, len(got), len(wantIDs))
		}
		for i, id := range wantIDs {
			if got[i].ID != id {
				t.Fatalf("%s[%d] = %d, want %d (oldest first)", side, i, got[i].ID, id)
			}
		}
	}
	want("before", res.Before, ids[1], ids[2])
	want("after", res.After, ids[4], ids[5])

	// At the edge there is simply less to return.
	edge, err := e.b.ZoomEpisode(e.ctx, []string{e.ns}, ids[0], 3)
	if err != nil {
		t.Fatalf("ZoomEpisode edge: %v", err)
	}
	if len(edge.Before) != 0 || len(edge.After) != 3 {
		t.Fatalf("edge before/after = %d/%d, want 0/3", len(edge.Before), len(edge.After))
	}

	// Another namespace, same memoryspace: not found, not "forbidden", so the
	// answer does not reveal that the id exists.
	other := fmt.Sprintf("%s-other", e.ns)
	if _, err := e.b.CreateNamespace(e.ctx, other, other, ""); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	if _, err := e.b.ZoomEpisode(e.ctx, []string{other}, ids[3], 2); !errors.Is(err, ErrEpisodeNotFound) {
		t.Fatalf("zoom through a foreign namespace = %v, want ErrEpisodeNotFound", err)
	}
	if _, err := e.b.ZoomEpisode(e.ctx, []string{e.ns}, 999999999, 2); !errors.Is(err, ErrEpisodeNotFound) {
		t.Fatalf("zoom of a missing id = %v, want ErrEpisodeNotFound", err)
	}
}

// A fact lists the episodes it rests on; an episode lists the live facts that
// cite it; a deleted episode disappears from both.
func TestIntegrationZoomFactSourcesAndDeleted(t *testing.T) {
	e := newEnv(t, nil)
	at1 := time.Now().Add(-2 * time.Hour).UTC()
	at2 := time.Now().Add(-time.Hour).UTC()
	ep1, err := e.b.RememberWith(e.ctx, e.ns, "Zoomprobe decided to move the ledgerx store from sqlite to postgres.", RememberOptions{OccurredAt: &at1})
	if err != nil {
		t.Fatal(err)
	}
	ep2, err := e.b.RememberWith(e.ctx, e.ns, "Zoomprobe finished the ledgerx move and switched sqlite off.", RememberOptions{OccurredAt: &at2})
	if err != nil {
		t.Fatal(err)
	}
	fact := e.insertFact(t, "the ledgerx store is postgres", nil)
	for _, ep := range []int64{ep2, ep1} {
		if _, err := e.b.pool.Exec(e.ctx, `INSERT INTO fact_sources (fact_id, episode_id) VALUES ($1, $2)`, fact, ep); err != nil {
			t.Fatalf("link: %v", err)
		}
	}

	f, err := e.b.ZoomFact(e.ctx, []string{e.ns}, fact)
	if err != nil {
		t.Fatalf("ZoomFact: %v", err)
	}
	if len(f.Sources) != 2 || f.Sources[0].ID != ep1 || f.Sources[1].ID != ep2 {
		t.Fatalf("sources = %+v, want episodes %d then %d (oldest first)", f.Sources, ep1, ep2)
	}

	r, err := e.b.ZoomEpisode(e.ctx, []string{e.ns}, ep1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Facts) != 1 || r.Facts[0].ID != fact {
		t.Fatalf("facts citing the episode = %+v, want fact %d", r.Facts, fact)
	}

	if _, err := e.b.pool.Exec(e.ctx, `UPDATE episodes SET deleted_at = now() WHERE id = $1`, ep1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.b.ZoomEpisode(e.ctx, []string{e.ns}, ep1, 1); !errors.Is(err, ErrEpisodeNotFound) {
		t.Fatalf("zoom of a deleted episode = %v, want ErrEpisodeNotFound", err)
	}
	f, err = e.b.ZoomFact(e.ctx, []string{e.ns}, fact)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Sources) != 1 || f.Sources[0].ID != ep2 {
		t.Fatalf("sources after delete = %+v, want only episode %d", f.Sources, ep2)
	}
}
