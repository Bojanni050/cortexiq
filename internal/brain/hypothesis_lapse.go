// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"time"

	"github.com/Bojanni050/cortexiq/internal/models"
)

// A hypothesis that makes no progress is set aside rather than decided:
// "lapsed" says neither true nor false, and new evidence brings it back. See
// docs/design-lapse.md.

const (
	// maxRevivalCandidates bounds how many lapsed beliefs one evidence run may
	// take back into the prompt.
	maxRevivalCandidates = 5
	// revivalScan bounds the lapsed beliefs a run compares against its facts.
	revivalScan = 200
	// revivalSharedTerms is how many distinctive words one new fact must share
	// with a lapsed belief before it is judged again.
	revivalSharedTerms = 3
	// maxAutoRevivals is how often new facts may bring the same belief back.
	// After that it keeps lapsing without ever being settled, and only a person
	// revives it.
	maxAutoRevivals = 2
)

// LapseHypotheses sets aside every open hypothesis that has made no progress for
// Config.HypothesisLapseDays days, and returns how many. The clock restarts on a
// change of state (proposed, testing, refined, revived). It does not restart on
// evidence: evidence strong enough to move the belief writes its own status
// event, and the rest would keep the belief open forever. Nor on a counter being
// proposed against it. corroborated ones wait for a person, not for evidence,
// and are left alone, as are namespaces with consolidation switched off.
func (b *Brain) LapseHypotheses(ctx context.Context, namespaceSlugs []string) (int, error) {
	days := b.config.HypothesisLapseDays
	if days <= 0 {
		return 0, nil
	}
	ctx = WithActor(ctx, ActorConsolidator)
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return 0, err
	}

	rows, err := b.pool.Query(ctx,
		`SELECT h.id, h.namespace_id, h.status, h.counter_of, COALESCE(max(e.created_at), h.created_at)
		   FROM hypotheses h
		   LEFT JOIN hypothesis_events e ON e.hypothesis_id = h.id AND e.event NOT IN ($3, $4)
		  WHERE h.namespace_id = ANY($1) AND h.deleted_at IS NULL AND h.status IN ('proposed', 'testing')
		  GROUP BY h.id
		 HAVING COALESCE(max(e.created_at), h.created_at) < now() - make_interval(days => $2)`,
		nsIDs, days, HypothesisEventCounter, HypothesisEventEvidence,
	)
	if err != nil {
		return 0, fmt.Errorf("find silent hypotheses: %w", err)
	}
	type silent struct {
		id, nsID  int64
		status    string
		counterOf *int64
		heard     time.Time
	}
	var found []silent
	for rows.Next() {
		var s silent
		if err := rows.Scan(&s.id, &s.nsID, &s.status, &s.counterOf, &s.heard); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan silent hypothesis: %w", err)
		}
		found = append(found, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	enabled := make(map[int64]bool)
	lapsed := 0
	for _, s := range found {
		on, known := enabled[s.nsID]
		if !known {
			_, on, err = b.consolidationEnabled(ctx, s.nsID)
			if err != nil {
				return lapsed, err
			}
			enabled[s.nsID] = on
		}
		if !on {
			continue
		}

		reason := fmt.Sprintf("no progress for %d days (last: %s)", days, s.heard.UTC().Format("2006-01-02"))
		var detail any
		if s.counterOf != nil {
			detail = map[string]any{"counter_of": *s.counterOf}
		}
		moved, err := b.moveHypothesis(ctx, s.id, s.nsID, s.status, "lapsed", HypothesisEventLapsed, reason, detail)
		if err != nil {
			return lapsed, err
		}
		if moved {
			lapsed++
		}
	}
	return lapsed, nil
}

// ReviveHypothesis puts a lapsed hypothesis back to proposed.
func (b *Brain) ReviveHypothesis(ctx context.Context, id int64, reason string) (*models.Hypothesis, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	return b.revive(ctx, id, reason, nil)
}

func (b *Brain) revive(ctx context.Context, id int64, reason string, detail any) (*models.Hypothesis, error) {
	h, err := b.GetHypothesis(ctx, id)
	if err != nil {
		return nil, err
	}
	moved, err := b.moveHypothesis(ctx, id, h.NamespaceID, "lapsed", "proposed", HypothesisEventRevived, reason, detail)
	if err != nil {
		return nil, err
	}
	if !moved {
		return nil, fmt.Errorf("%w: only a lapsed hypothesis can be revived, current: %s", ErrInvalidHypothesisTransition, h.Status)
	}
	return b.GetHypothesis(ctx, id)
}

// markManualRevivalOnly flags the lapsed hypotheses new evidence can no longer
// bring back, so a reader can tell them from the ones that may still return.
func (b *Brain) markManualRevivalOnly(ctx context.Context, hyps []models.Hypothesis) error {
	var ids []int64
	for _, h := range hyps {
		if h.Status == "lapsed" {
			ids = append(ids, h.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := b.pool.Query(ctx,
		`SELECT hypothesis_id FROM hypothesis_events
		  WHERE hypothesis_id = ANY($1) AND event = $2 AND actor = $3
		  GROUP BY hypothesis_id HAVING count(*) >= $4`,
		ids, HypothesisEventRevived, ActorConsolidator, maxAutoRevivals,
	)
	if err != nil {
		return fmt.Errorf("count revivals: %w", err)
	}
	defer rows.Close()
	spent := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("scan revival count: %w", err)
		}
		spent[id] = true
	}
	for i := range hyps {
		hyps[i].ManualRevivalOnly = spent[hyps[i].ID]
	}
	return rows.Err()
}

// moveHypothesis changes the status and writes the log entry in one
// transaction. It reports false when the hypothesis is no longer in `from`.
func (b *Brain) moveHypothesis(ctx context.Context, id, nsID int64, from, to, event, reason string, detail any) (bool, error) {
	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin %s: %w", event, err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`UPDATE hypotheses SET status = $3, updated_at = now()
		  WHERE id = $1 AND status = $2 AND deleted_at IS NULL`,
		id, from, to,
	)
	if err != nil {
		return false, fmt.Errorf("mark hypothesis %d %s: %w", id, event, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if err := recordHypothesisEvent(ctx, tx, hypothesisEvent{
		HypothesisID: id,
		NamespaceID:  nsID,
		Event:        event,
		StatusFrom:   strPtr(from),
		StatusTo:     to,
		Reason:       strPtr(reason),
		Detail:       detail,
	}); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit %s: %w", event, err)
	}
	return true, nil
}

// revivalCandidates picks the lapsed beliefs the new facts seem to be about,
// and says per belief which facts made it a candidate. Word overlap is crude and misses evidence phrased differently; it is the
// price of not spending a model call on every belief that was set aside.
func revivalCandidates(lapsed []models.Hypothesis, facts []models.Fact, recorded map[int64]time.Time) ([]models.Hypothesis, map[int64][]int64) {
	if len(lapsed) == 0 {
		return nil, nil
	}
	triggers := make(map[int64][]int64)
	factTerms := make([]map[string]struct{}, len(facts))
	for i, f := range facts {
		factTerms[i] = matchTerms(f.Content)
	}
	var out []models.Hypothesis
	for _, h := range lapsed {
		terms := matchTerms(h.Content)
		for i, ft := range factTerms {
			if len(evidenceFor(h, facts[i:i+1], recorded)) == 0 {
				continue
			}
			shared := 0
			for term := range terms {
				if _, ok := ft[term]; ok {
					shared++
				}
			}
			if shared >= revivalSharedTerms {
				triggers[h.ID] = append(triggers[h.ID], facts[i].ID)
			}
		}
		if len(triggers[h.ID]) > 0 {
			out = append(out, h)
		}
		if len(out) == maxRevivalCandidates {
			break
		}
	}
	return out, triggers
}
