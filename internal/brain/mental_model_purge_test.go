// Copyright (c) 2026 Bojan van der Heide
package brain

import (
	"errors"
	"testing"
)

// A purge must not leave the erased memory readable in the summary that was
// written from it.
func TestIntegrationPurgeEmptiesMentalModels(t *testing.T) {
	e := newEnv(t, nil)
	child := e.ns + "/child"
	childID, err := e.b.CreateNamespace(e.ctx, child, "child", "")
	if err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}

	create := func(t *testing.T, sourceType string) int64 {
		t.Helper()
		e.r.chatAnswer = "the secret launch date is in March"
		mm, err := e.b.CreateMentalModel(e.ctx, CreateMentalModelOptions{
			NamespaceID: &e.nsID,
			Name:        "Launch " + t.Name(),
			SourceQuery: "When is the secret launch?",
			Settings:    MentalModelSettingsPatch{SourceTypes: &[]string{sourceType}},
		})
		if err != nil {
			t.Fatalf("CreateMentalModel: %v", err)
		}
		return mm.ID
	}
	assertEmptied := func(t *testing.T, id int64) {
		t.Helper()
		mm, err := e.b.GetMentalModel(e.ctx, id)
		if err != nil {
			t.Fatalf("GetMentalModel: %v", err)
		}
		if mm.Content != "" || !basedOnEmpty(mm.BasedOn) || !mm.IsStale {
			t.Fatalf("model after purge: content=%q based_on=%+v stale=%v", mm.Content, mm.BasedOn, mm.IsStale)
		}
		versions, err := e.b.ListMentalModelVersions(e.ctx, id)
		if err != nil || len(versions) != 0 {
			t.Fatalf("versions after purge = %+v (%v), want none", versions, err)
		}
	}

	t.Run("fact", func(t *testing.T) {
		factID := e.insertFact(t, "the secret launch is planned for March", nil)
		id := create(t, "fact")
		if _, err := e.b.PurgeFact(e.ctx, factID, PurgeOptions{Reason: "test"}); err != nil {
			t.Fatalf("PurgeFact: %v", err)
		}
		assertEmptied(t, id)
	})

	t.Run("episode", func(t *testing.T) {
		episodeID, err := e.b.Remember(e.ctx, e.ns, "we agreed the secret launch happens in March", nil)
		if err != nil {
			t.Fatalf("Remember: %v", err)
		}
		id := create(t, "episode")
		if _, err := e.b.PurgeEpisode(e.ctx, episodeID, PurgeOptions{Reason: "test"}); err != nil {
			t.Fatalf("PurgeEpisode: %v", err)
		}
		assertEmptied(t, id)
	})

	t.Run("during a refresh", func(t *testing.T) {
		factID := e.insertFact(t, "the secret launch venue is Groningen", nil)
		id := create(t, "fact")
		// The purge lands after the refresh has recalled the fact and before it
		// writes: the new text must not bring the erased memory back.
		e.r.chatAnswer = "rewritten with the secret venue"
		e.r.onChat = func() {
			if _, err := e.b.PurgeFact(e.ctx, factID, PurgeOptions{Reason: "test"}); err != nil {
				t.Errorf("PurgeFact: %v", err)
			}
		}
		defer func() { e.r.onChat = nil }()
		if _, err := e.b.RefreshMentalModel(e.ctx, id); !errors.Is(err, ErrMentalModelSourcePurged) {
			t.Fatalf("refresh = %v, want ErrMentalModelSourcePurged", err)
		}
		assertEmptied(t, id)
	})

	t.Run("namespace", func(t *testing.T) {
		factID := e.insertFact(t, "the secret launch budget is fixed", nil)
		if _, err := e.b.pool.Exec(e.ctx, `UPDATE facts SET namespace_id = $2 WHERE id = $1`, factID, childID); err != nil {
			t.Fatalf("move fact: %v", err)
		}
		id := create(t, "fact")
		if _, err := e.b.PurgeNamespace(e.ctx, child, PurgeOptions{Reason: "test"}); err != nil {
			t.Fatalf("PurgeNamespace: %v", err)
		}
		assertEmptied(t, id)
	})
}
