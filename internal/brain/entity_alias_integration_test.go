package brain

// Integration test: an alias, added by hand or left behind by a merge or rename, is
// applied to what gets written afterwards. Skipped unless CORTEXIQ_TEST_DSN is set,
// same as the rest of the integration suite.

import (
	"testing"

	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

func TestIntegrationEntityAliasAppliesToNewWrites(t *testing.T) {
	e := newEnv(t, nil)
	if err := e.b.AddEntityAlias(e.ctx, e.ns, "Bojan", "Bo"); err != nil {
		t.Fatal(err)
	}
	childNS := e.ns + "/child"
	child, err := e.b.CreateNamespace(e.ctx, childNS, childNS, "")
	if err != nil {
		t.Fatal(err)
	}

	writeFact := func(nsID int64, entity string) string {
		t.Helper()
		vec, _ := fakeEmbedder{}.Embed(e.ctx, entity)
		id, err := e.b.insertFact(e.ctx, e.b.pool, factInsert{
			Origin: originImport, NamespaceID: nsID, Content: entity + " writes code",
			Embedding: vec, EmbeddingModel: "fake", Confidence: 0.8, Entity: &entity,
		})
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := e.b.pool.QueryRow(e.ctx, `SELECT entity FROM facts WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	// The alias target is stored case-folded: "Bo" lands on "bo", the same
	// canonical form relationships and the sweep use, so the alias cannot
	// split one entity into a capitalised and a lowercase spelling.
	if got := writeFact(e.nsID, "bojan"); got != "bo" {
		t.Errorf("fact entity = %q, want bo", got)
	}
	if got := writeFact(child, "Bojan"); got != "bo" {
		t.Errorf("fact entity in a child namespace = %q, want bo", got)
	}
	if got := writeFact(e.nsID, "BOJAN"); got != "bo" {
		t.Errorf("fact entity = %q, want bo (alias lookup is case-insensitive)", got)
	}
	if got := writeFact(e.nsID, "bojana"); got != "bojana" {
		t.Errorf("fact entity = %q, an unrelated name must stay", got)
	}

	factID := e.insertFact(t, "bojan uses go", nil)
	store := func(from, to string) bool {
		t.Helper()
		ok, err := e.b.storeRelationship(e.ctx, e.nsID, factID, &reasoner.StructuredRelationship{
			FromEntity: from, RelationType: "uses", ToEntity: to, Confidence: 0.8,
		})
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !store("Bojan", "go") {
		t.Error("relation was not stored")
	}
	if store("Bo", "go") {
		t.Error("the same relation under the target name was stored twice")
	}
	if store("Bojan", "Bo") {
		t.Error("a relation between two names of one thing was stored")
	}

	if err := e.b.RemoveEntityAlias(e.ctx, e.ns, "bojan"); err != nil {
		t.Fatal(err)
	}
	if got := writeFact(e.nsID, "bojan"); got != "bojan" {
		t.Errorf("fact entity after removal = %q, want bojan", got)
	}
}

func TestIntegrationRenameLeavesAnAlias(t *testing.T) {
	e := newEnv(t, nil)
	vec, _ := fakeEmbedder{}.Embed(e.ctx, "x")
	name := "alpha"
	if _, err := e.b.insertFact(e.ctx, e.b.pool, factInsert{
		Origin: originImport, NamespaceID: e.nsID, Content: "alpha runs",
		Embedding: vec, EmbeddingModel: "fake", Confidence: 0.8, Entity: &name,
	}); err != nil {
		t.Fatal(err)
	}

	resolve := func(n string) string {
		t.Helper()
		got, err := resolveEntityAlias(e.ctx, e.b.pool, e.nsID, n)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	if _, err := e.b.RenameEntity(e.ctx, []string{e.ns}, "alpha", "beta", true); err != nil {
		t.Fatal(err)
	}
	if got := resolve("alpha"); got != "alpha" {
		t.Errorf("a dry run left an alias: %q", got)
	}
	for _, step := range [][2]string{{"alpha", "beta"}, {"beta", "gamma"}} {
		if _, err := e.b.RenameEntity(e.ctx, []string{e.ns}, step[0], step[1], false); err != nil {
			t.Fatal(err)
		}
	}
	if got := resolve("alpha"); got != "gamma" {
		t.Errorf("alpha resolves to %q, want gamma", got)
	}
	// Renaming back must not leave a loop.
	if _, err := e.b.MergeEntities(e.ctx, []string{e.ns}, "alpha", []string{"gamma"}, false); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"gamma", "beta", "alpha"} {
		if got := resolve(n); got != "alpha" {
			t.Errorf("%s resolves to %q, want alpha", n, got)
		}
	}
}
