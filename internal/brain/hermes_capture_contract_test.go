package brain

import (
	"reflect"
	"testing"
)

// The Hermes plugin (integrations/hermes) writes every captured turn with a
// key, session refs and capture tags (docs/design-hooks.md, "Data contract").
// This pins what the server does with exactly that shape: a replay of the same
// turn is a no-op, the session's turns are findable by ref, and a changed turn
// under the same key is refused rather than silently rewritten.
func TestIntegrationHermesCaptureContract(t *testing.T) {
	e := newEnv(t, nil)

	const key = "hermes:sess-9:0123456789abcdef01234567"
	opts := RememberOptions{
		Tags:         []string{"capture", "hermes"},
		ExternalKey:  key,
		ExternalRefs: []string{"session:sess-9", "agent:hermes"},
	}
	const turn = "user: Hermesprobe asks for the ledgerx cron schedule"

	first, err := e.b.RememberWithOutcome(e.ctx, e.ns, turn, opts)
	if err != nil {
		t.Fatalf("first write: %v", err)
	}
	if first.Unchanged {
		t.Fatal("the first write must create the episode")
	}

	again, err := e.b.RememberWithOutcome(e.ctx, e.ns, turn, opts)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if !again.Unchanged || again.ID != first.ID {
		t.Errorf("replay = unchanged %v id %d, want unchanged id %d", again.Unchanged, again.ID, first.ID)
	}

	eps, total, err := e.b.ListEpisodesByRef(e.ctx, []string{e.ns}, "session:sess-9", Pagination{Limit: 10})
	if err != nil {
		t.Fatalf("list by ref: %v", err)
	}
	if total != 1 || len(eps) != 1 {
		t.Fatalf("episodes for the session = %d (total %d), want exactly 1 after a replay", len(eps), total)
	}
	if !reflect.DeepEqual(eps[0].Tags, []string{"capture", "hermes"}) {
		t.Errorf("tags = %v, want [capture hermes]", eps[0].Tags)
	}

	_, err = e.b.RememberWithOutcome(e.ctx, e.ns, turn+" and a changed ending", opts)
	if err != ErrExternalKeyExists {
		t.Errorf("changed content under the same key: err = %v, want ErrExternalKeyExists", err)
	}
}
