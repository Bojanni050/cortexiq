// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/jackc/pgx/v5"
)

// refreshStaleMentalModels refreshes the models a consolidation run can reach:
// the ones filed in this namespace plus the global ones. It runs at the end of a
// consolidation, so a new fact reaches the summaries without an agent having to
// remember to refresh them.
//
// Automatic refresh skips a model whose last refresh failed: retrying the same
// prompt on every consolidation only spends the same money to fail the same way.
// An explicit RefreshMentalModel call is never paused and clears the mark on
// success. It also rate-limits itself to one synthesis per model per hour: a
// global model sees every namespace, and without the floor every consolidation
// run would buy it again.
func (b *Brain) refreshStaleMentalModels(ctx context.Context, nsID int64) (MentalModelRefreshSummary, error) {
	items, err := b.listMentalModelsForSweep(ctx, nsID)
	if err != nil {
		return MentalModelRefreshSummary{}, err
	}

	// Oldest first, never-refreshed first: a backlog drains in the order that
	// leaves the least stale knowledge behind.
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].LastRefreshedAt, items[j].LastRefreshedAt
		if a == nil {
			return b != nil
		}
		if b == nil {
			return false
		}
		return a.Before(*b)
	})

	now := time.Now()
	var out MentalModelRefreshSummary
	for i := range items {
		m := &items[i]
		if !m.AutoRefresh || !m.IsStale || mentalModelAutoRefreshPaused(*m) || !automaticRefreshDue(*m, now) {
			out.Skipped++
			continue
		}
		if out.Refreshed >= maxMentalModelRefreshesPerConsolidation {
			out.Skipped++
			continue
		}
		if _, err := b.RefreshMentalModel(ctx, m.ID); err != nil {
			if errors.Is(err, ErrMentalModelRefreshInFlight) {
				out.Skipped++
				continue
			}
			out.Failed++
			out.Errors = append(out.Errors, fmt.Sprintf("refresh mental model %d (%s): %v", m.ID, m.Name, err))
			continue
		}
		out.Refreshed++
	}
	return out, nil
}

// mentalModelAutoRefreshPaused reports whether the last refresh failed after the
// last successful one. A failure older than the stored content is history, not
// a reason to stay paused.
func mentalModelAutoRefreshPaused(m models.MentalModel) bool {
	if m.LastRefreshFailedAt == nil {
		return false
	}
	return m.LastRefreshedAt == nil || m.LastRefreshFailedAt.After(*m.LastRefreshedAt)
}

// automaticRefreshDue reports whether enough time has passed for the sweep to
// refresh this model again. Explicit refreshes do not consult it.
func automaticRefreshDue(m models.MentalModel, now time.Time) bool {
	floor := minAutomaticMentalModelRefresh
	if m.MinRefreshIntervalSeconds != nil {
		floor = time.Duration(*m.MinRefreshIntervalSeconds) * time.Second
	}
	return m.LastRefreshedAt == nil || now.Sub(*m.LastRefreshedAt) >= floor
}

// listMentalModelsForSweep returns the models a namespace's consolidation is
// responsible for: the ones filed there, plus every global model. Global models
// are considered by every namespace, but automaticRefreshDue keeps that from
// buying the same synthesis several times per run.
func (b *Brain) listMentalModelsForSweep(ctx context.Context, nsID int64) ([]models.MentalModel, error) {
	rows, err := b.pool.Query(ctx, `
		SELECT `+mentalModelColumns+` FROM mental_models
		WHERE deleted_at IS NULL AND (namespace_id = $1 OR namespace_id IS NULL)
		ORDER BY last_refreshed_at NULLS FIRST, id
		LIMIT $2`, nsID, MaxLimit)
	if err != nil {
		return nil, fmt.Errorf("list mental models for sweep: %w", err)
	}
	defer rows.Close()

	var result []models.MentalModel
	for rows.Next() {
		var m models.MentalModel
		if err := scanMentalModel(&m, rows); err != nil {
			return nil, fmt.Errorf("scan mental model: %w", err)
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := b.annotateMentalModels(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

// namespaceSlug resolves a namespace ID to its slug.
func (b *Brain) namespaceSlug(ctx context.Context, nsID int64) (string, error) {
	var slug string
	err := b.pool.QueryRow(ctx, `SELECT slug FROM namespaces WHERE id = $1`, nsID).Scan(&slug)
	if err == pgx.ErrNoRows {
		return "", ErrNamespaceNotFound
	}
	if err != nil {
		return "", fmt.Errorf("resolve namespace slug: %w", err)
	}
	return slug, nil
}

// mentalModelScopeIDs returns the namespace a model lives in plus all of its
// descendants: the same scope reflect reads when it synthesizes the model, so a
// fact in a child namespace makes the parent's summary stale.
func (b *Brain) mentalModelScopeIDs(ctx context.Context, nsID int64) ([]int64, error) {
	slug, err := b.namespaceSlug(ctx, nsID)
	if err != nil {
		if errors.Is(err, ErrNamespaceNotFound) {
			return []int64{nsID}, nil
		}
		return nil, err
	}
	return b.resolveNamespaceIDs(ctx, []string{slug})
}

// latestMemoryTimes returns the newest memory timestamp per namespace, counting
// a fact's last edit and an episode's creation. Episodes have no updated_at, and
// treating them as immutable is correct: their text is never rewritten.
func (b *Brain) latestMemoryTimes(ctx context.Context, nsIDs []int64) (map[int64]time.Time, error) {
	if len(nsIDs) == 0 {
		return nil, nil
	}
	rows, err := b.pool.Query(ctx, `
		SELECT namespace_id, MAX(ts) FROM (
			SELECT namespace_id, MAX(updated_at) AS ts FROM facts
			 WHERE namespace_id = ANY($1) AND deleted_at IS NULL GROUP BY namespace_id
			UNION ALL
			SELECT namespace_id, MAX(created_at) AS ts FROM episodes
			 WHERE namespace_id = ANY($1) AND deleted_at IS NULL GROUP BY namespace_id
		) u GROUP BY namespace_id`, nsIDs)
	if err != nil {
		return nil, fmt.Errorf("latest memory times: %w", err)
	}
	defer rows.Close()

	out := make(map[int64]time.Time)
	for rows.Next() {
		var (
			nsID int64
			ts   time.Time
		)
		if err := rows.Scan(&nsID, &ts); err != nil {
			return nil, fmt.Errorf("scan latest memory time: %w", err)
		}
		out[nsID] = ts
	}
	return out, rows.Err()
}

// liveIDs returns which of the given ids still exist in table. table is a
// constant chosen by this package, never caller input.
func (b *Brain) liveIDs(ctx context.Context, table string, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := b.pool.Query(ctx,
		`SELECT id FROM `+table+` WHERE id = ANY($1) AND deleted_at IS NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("check %s ids: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan %s id: %w", table, err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// retractedGrounding reports, per model id, whether the stored content cites a
// memory that no longer exists. That is the one staleness signal no watermark
// can raise: a deleted row writes nothing.
func (b *Brain) retractedGrounding(ctx context.Context, states []mentalModelState) (map[int64]bool, error) {
	var (
		factIDs, episodeIDs, failureIDs, goalIDs []int64
	)
	for _, s := range states {
		factIDs = append(factIDs, s.BasedOn.Facts...)
		episodeIDs = append(episodeIDs, s.BasedOn.Episodes...)
		failureIDs = append(failureIDs, s.BasedOn.Failures...)
		goalIDs = append(goalIDs, s.BasedOn.Goals...)
	}
	live := make(map[string]map[int64]bool, 4)
	for _, tbl := range []struct {
		name string
		ids  []int64
	}{
		{"facts", factIDs},
		{"episodes", episodeIDs},
		{"failures", failureIDs},
		{"goals", goalIDs},
	} {
		ids, err := b.liveIDs(ctx, tbl.name, sortedUniqueIDs(tbl.ids))
		if err != nil {
			return nil, err
		}
		live[tbl.name] = ids
	}

	missing := func(table string, ids []int64) bool {
		for _, id := range ids {
			if !live[table][id] {
				return true
			}
		}
		return false
	}

	out := make(map[int64]bool, len(states))
	for _, s := range states {
		out[s.ID] = missing("facts", s.BasedOn.Facts) ||
			missing("episodes", s.BasedOn.Episodes) ||
			missing("failures", s.BasedOn.Failures) ||
			missing("goals", s.BasedOn.Goals)
	}
	return out, nil
}

// mentalModelState is the input to the freshness calculation, shared by the
// stored model and the search result so both answer staleness the same way.
type mentalModelState struct {
	ID int64
	// NamespaceID is nil for a global model, which reads every namespace.
	NamespaceID              *int64
	SourceQuery              string
	LastRefreshedSourceQuery string
	LastRefreshedAt          *time.Time
	LastMemorySeenAt         *time.Time
	BasedOn                  models.BasedOn
}

type mentalModelFreshness struct {
	IsStale        bool
	Reason         string
	LatestMemoryAt *time.Time
}

// mentalModelStaleReason explains why a model is out of date, or returns "".
// Split out from the queries so the rule is testable without a database.
func mentalModelStaleReason(lastRefreshed, watermark *time.Time, newest time.Time, newestSeen, retracted, grounded, sourceChanged bool) string {
	switch {
	case lastRefreshed == nil:
		return "never_refreshed"
	case watermark == nil:
		return "no_watermark"
	case sourceChanged:
		// The model was edited to a different question: the stored document
		// answers the old one.
		return "source_changed"
	case !grounded:
		// Models created before based_on existed have content nobody can
		// account for, and the old create path stored "no information is
		// available" when recall found nothing. Treat them as stale so the next
		// consolidation either re-grounds them or records that it could not.
		return "no_grounding"
	case newestSeen && newest.After(*watermark):
		return "new_memories"
	case retracted:
		return "retracted_grounding"
	default:
		return ""
	}
}

// basedOnEmpty reports whether a model has no recorded grounding. Only models
// from before the watermark column can be in that state.
func basedOnEmpty(b models.BasedOn) bool {
	return len(b.Facts) == 0 && len(b.Episodes) == 0 && len(b.Failures) == 0 && len(b.Goals) == 0
}

// computeFreshness answers "is this model behind its memories?" for a batch.
// Scopes are resolved once per distinct namespace (and once for all namespaces,
// for global models) and the two expensive checks (newest memory, retracted
// grounding) are one round-trip each for the whole batch, so a reflect call does
// not pay a query per model.
func (b *Brain) computeFreshness(ctx context.Context, states []mentalModelState) ([]mentalModelFreshness, error) {
	out := make([]mentalModelFreshness, len(states))
	if len(states) == 0 {
		return out, nil
	}

	scopes := make([][]int64, len(states))
	scoped := make(map[int64][]int64, len(states))
	var (
		allIDs   []int64
		scopeIDs []int64
	)
	for i, s := range states {
		if s.NamespaceID == nil {
			if allIDs == nil {
				ids, err := b.ResolveNamespaceIDs(ctx, []string{"/"})
				if err != nil {
					return nil, err
				}
				allIDs = ids
			}
			scopes[i] = allIDs
			scopeIDs = append(scopeIDs, allIDs...)
			continue
		}
		ids, ok := scoped[*s.NamespaceID]
		if !ok {
			var err error
			ids, err = b.mentalModelScopeIDs(ctx, *s.NamespaceID)
			if err != nil {
				return nil, err
			}
			scoped[*s.NamespaceID] = ids
		}
		scopes[i] = ids
		scopeIDs = append(scopeIDs, ids...)
	}

	latest, err := b.latestMemoryTimes(ctx, sortedUniqueIDs(scopeIDs))
	if err != nil {
		return nil, err
	}
	retracted, err := b.retractedGrounding(ctx, states)
	if err != nil {
		return nil, err
	}

	for i, s := range states {
		var (
			newest     time.Time
			newestSeen bool
		)
		for _, nsID := range scopes[i] {
			if ts, ok := latest[nsID]; ok && (!newestSeen || ts.After(newest)) {
				newest, newestSeen = ts, true
			}
		}
		sourceChanged := s.SourceQuery != s.LastRefreshedSourceQuery
		reason := mentalModelStaleReason(s.LastRefreshedAt, s.LastMemorySeenAt, newest, newestSeen, retracted[s.ID], !basedOnEmpty(s.BasedOn), sourceChanged)
		out[i] = mentalModelFreshness{IsStale: reason != "", Reason: reason}
		if newestSeen {
			ts := newest
			out[i].LatestMemoryAt = &ts
		}
	}
	return out, nil
}

func (b *Brain) annotateMentalModels(ctx context.Context, items []models.MentalModel) error {
	states := make([]mentalModelState, len(items))
	for i := range items {
		states[i] = mentalModelState{
			ID:                       items[i].ID,
			NamespaceID:              items[i].NamespaceID,
			SourceQuery:              items[i].SourceQuery,
			LastRefreshedSourceQuery: items[i].LastRefreshedSourceQuery,
			LastRefreshedAt:          items[i].LastRefreshedAt,
			LastMemorySeenAt:         items[i].LastMemorySeenAt,
			BasedOn:                  items[i].BasedOn,
		}
	}
	freshness, err := b.computeFreshness(ctx, states)
	if err != nil {
		return err
	}
	for i := range items {
		items[i].IsStale = freshness[i].IsStale
		items[i].StaleReason = freshness[i].Reason
		items[i].LatestMemoryAt = freshness[i].LatestMemoryAt
	}
	return nil
}

func (b *Brain) annotateMentalModelSearch(ctx context.Context, results []MentalModelSearchResult) error {
	states := make([]mentalModelState, len(results))
	for i := range results {
		states[i] = mentalModelState{
			ID:                       results[i].ID,
			NamespaceID:              results[i].NamespaceID,
			SourceQuery:              results[i].SourceQuery,
			LastRefreshedSourceQuery: results[i].LastRefreshedSourceQuery,
			LastRefreshedAt:          results[i].LastRefreshedAt,
			LastMemorySeenAt:         results[i].LastMemorySeenAt,
			BasedOn:                  results[i].BasedOn,
		}
	}
	freshness, err := b.computeFreshness(ctx, states)
	if err != nil {
		return err
	}
	for i := range results {
		results[i].IsStale = freshness[i].IsStale
		results[i].StaleReason = freshness[i].Reason
	}
	return nil
}
