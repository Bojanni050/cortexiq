package brain

import "testing"

// Switched off, a namespace and its children are neither read nor counted as
// backlog; switched on again, the same episodes are picked up.
func TestIntegrationConsolidationSwitch(t *testing.T) {
	e := newEnv(t, nil)
	child := e.ns + "/child"
	if _, err := e.b.CreateNamespace(e.ctx, child, child, ""); err != nil {
		t.Fatalf("CreateNamespace: %v", err)
	}
	if err := e.b.SetNamespaceConfig(e.ctx, e.ns, map[string]any{KeyConsolidationEnabled: false}); err != nil {
		t.Fatalf("SetNamespaceConfig: %v", err)
	}
	if _, err := e.b.Remember(e.ctx, child, "the deploy takes a verified database backup first", nil); err != nil {
		t.Fatalf("Remember: %v", err)
	}
	pending := func() int {
		t.Helper()
		s, err := e.b.ConsolidationStatus(e.ctx, []string{child})
		if err != nil {
			t.Fatalf("ConsolidationStatus: %v", err)
		}
		return s.PendingEpisodes
	}

	res, err := e.b.Consolidate(e.ctx, child)
	if err != nil || !res.Disabled || res.EpisodesRead != 0 || pending() != 0 {
		t.Fatalf("off: result %+v, pending %d, err %v", res, pending(), err)
	}

	if err := e.b.SetNamespaceConfig(e.ctx, child, map[string]any{KeyConsolidationEnabled: true}); err != nil {
		t.Fatalf("SetNamespaceConfig: %v", err)
	}
	if got := pending(); got != 1 {
		t.Fatalf("on again: pending %d, want 1", got)
	}
	res, err = e.b.Consolidate(e.ctx, child)
	if err != nil || res.Disabled || res.EpisodesRead != 1 {
		t.Fatalf("on again: result %+v, err %v", res, err)
	}
}
