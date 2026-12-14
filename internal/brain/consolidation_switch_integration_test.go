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

// A switched-off namespace keeps its old checkpoint while episodes pile up behind
// it. That is neither a stall nor a reason for the scheduler to retry.
func TestIntegrationConsolidationOffIsNotStalled(t *testing.T) {
	e := newEnv(t, nil)
	if _, err := e.b.Remember(e.ctx, e.ns, "the deploy takes a verified database backup first", nil); err != nil {
		t.Fatalf("Remember: %v", err)
	}
	if _, err := e.b.GetOrCreateConsolidationProgress(e.ctx, e.nsID); err != nil {
		t.Fatalf("GetOrCreateConsolidationProgress: %v", err)
	}
	if _, err := e.b.pool.Exec(e.ctx,
		`UPDATE consolidation_progress SET last_run = now() - interval '6 hours' WHERE namespace_id = $1`, e.nsID,
	); err != nil {
		t.Fatalf("backdate last run: %v", err)
	}
	seen := func() (stalled, retried bool) {
		t.Helper()
		stalls, err := e.b.ConsolidationStageStalls(e.ctx, []string{e.ns})
		if err != nil {
			t.Fatalf("ConsolidationStageStalls: %v", err)
		}
		for _, s := range stalls {
			stalled = stalled || s.Stalled
		}
		ids, err := e.b.NamespacesWithPendingWork(e.ctx)
		if err != nil {
			t.Fatalf("NamespacesWithPendingWork: %v", err)
		}
		for _, id := range ids {
			retried = retried || id == e.nsID
		}
		return stalled, retried
	}

	if stalled, retried := seen(); !stalled || !retried {
		t.Fatalf("on: stalled %v, retried %v, want both", stalled, retried)
	}
	if err := e.b.SetNamespaceConfig(e.ctx, e.ns, map[string]any{KeyConsolidationEnabled: false}); err != nil {
		t.Fatalf("SetNamespaceConfig: %v", err)
	}
	if stalled, retried := seen(); stalled || retried {
		t.Errorf("off: stalled %v, retried %v, want neither", stalled, retried)
	}
}
