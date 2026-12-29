package brain

// Integration test: the entity a fact is born with is stored case-folded, so a
// capitalised variant of a name cannot split one entity in two again. Skipped
// unless CORTEXIQ_TEST_DSN is set, same as the rest of the integration suite.

import (
	"testing"
)

func TestIntegrationFactEntityIsCaseFolded(t *testing.T) {
	e := newEnv(t, nil)

	writeFact := func(entity string) (string, bool) {
		t.Helper()
		vec, _ := fakeEmbedder{}.Embed(e.ctx, entity)
		id, err := e.b.insertFact(e.ctx, e.b.pool, factInsert{
			Origin: originImport, NamespaceID: e.nsID, Content: entity + " writes code",
			Embedding: vec, EmbeddingModel: "fake", Confidence: 0.8, Entity: &entity,
		})
		if err != nil {
			t.Fatal(err)
		}
		var got string
		var isNull bool
		if err := e.b.pool.QueryRow(e.ctx,
			`SELECT COALESCE(entity, ''), entity IS NULL FROM facts WHERE id = $1`, id,
		).Scan(&got, &isNull); err != nil {
			t.Fatal(err)
		}
		return got, isNull
	}

	for _, tc := range []struct{ in, want string }{
		{"CortexIQ", "cortexiq"},
		{"  Hermes   Agent ", "hermes agent"},
		{"Bo", "bo"},
		// A note stays part of the name on the fact side, where NormalizeEntity
		// would drop it as a source.
		{"Varnish (white-vision.nl server)", "varnish (white-vision.nl server)"},
	} {
		if got, _ := writeFact(tc.in); got != tc.want {
			t.Errorf("entity %q stored as %q, want %q", tc.in, got, tc.want)
		}
	}

	// An entity that folds to nothing is stored as no entity at all.
	if _, isNull := writeFact("   "); !isNull {
		t.Error("a whitespace-only entity must be stored as NULL")
	}
}
