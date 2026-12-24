package brain

// A consolidated fact dates from when its statement was first made, not from the
// consolidation run that wrote it down. Skipped unless CORTEXIQ_TEST_DSN is set.

import (
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/reasoner"
	"github.com/pgvector/pgvector-go"
)

func (e *testEnv) episodeAt(t *testing.T, content string, at time.Time) int64 {
	t.Helper()
	vec, _ := fakeEmbedder{}.Embed(e.ctx, content)
	var id int64
	if err := e.b.pool.QueryRow(e.ctx,
		`INSERT INTO episodes (namespace_id, content, embedding, embedding_model, occurred_at)
		 VALUES ($1, $2, $3, 'fake', $4) RETURNING id`,
		e.nsID, content, pgvector.NewVector(vec), at,
	).Scan(&id); err != nil {
		t.Fatalf("insert episode: %v", err)
	}
	return id
}

func (e *testEnv) validFrom(t *testing.T) time.Time {
	t.Helper()
	var at time.Time
	if err := e.b.pool.QueryRow(e.ctx,
		`SELECT valid_from FROM facts WHERE namespace_id = $1`, e.nsID,
	).Scan(&at); err != nil {
		t.Fatalf("read valid_from: %v", err)
	}
	return at.UTC()
}

func TestIntegrationFactValidFromIsEarliestSource(t *testing.T) {
	e := newEnv(t, nil)
	april := time.Date(2026, 4, 20, 18, 0, 0, 0, time.UTC)
	march := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	sf := &reasoner.StructuredFact{Summary: "the dashboard runs on port 8080"}

	first := e.episodeAt(t, "port is 8080", april)
	later := e.episodeAt(t, "port is still 8080", april.AddDate(0, 1, 0))
	if _, err := e.b.storeFact(e.ctx, e.nsID, sf, []int64{later, first}); err != nil {
		t.Fatal(err)
	}
	if got := e.validFrom(t); !got.Equal(april) {
		t.Fatalf("valid_from = %v, want the earliest source %v", got, april)
	}

	// An older conversation processed late moves it back, a newer one does not
	// move it forward.
	for _, at := range []time.Time{march, april.AddDate(0, 2, 0)} {
		res, err := e.b.storeFact(e.ctx, e.nsID, sf, []int64{e.episodeAt(t, "port 8080 "+at.String(), at)})
		if err != nil {
			t.Fatal(err)
		}
		if !res.deduped {
			t.Fatalf("result = %+v, want the fact reinforced", res)
		}
		if got := e.validFrom(t); !got.Equal(march) {
			t.Fatalf("valid_from = %v, want %v", got, march)
		}
	}
}
