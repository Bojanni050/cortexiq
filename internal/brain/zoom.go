package brain

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	// DefaultZoomWindow is how many neighbouring episodes a zoom returns on each
	// side of the hit when the caller names no window.
	DefaultZoomWindow = 3
	// MaxZoomWindow caps the window. Neighbours are cut short (see
	// zoomNeighbourRunes), but ten on each side is already a large read.
	MaxZoomWindow = 10
	// zoomLinkedLimit caps the facts that cite an episode and the episodes a
	// fact rests on.
	zoomLinkedLimit = 10
	// zoomNeighbourRunes cuts a neighbour's text. The hit itself is never cut:
	// reading it in full is what zoom is for.
	zoomNeighbourRunes = 1500
)

// ZoomBasis says how "around" is defined. Episodes carry no session or sequence
// column, so neighbours are the live episodes of the same namespace next to the
// hit in time. Two writers in one namespace interleave; a caller should read
// this field before it trusts the neighbours as one conversation.
const ZoomBasis = "same namespace, ordered by occurred_at then id; not a session"

// ZoomItem is one fact or episode as zoom returns it. It is deliberately not
// models.Fact or models.Episode: those carry the embedding vector, which is
// useless to a reader and large.
type ZoomItem struct {
	Type         string     `json:"type"`
	ID           int64      `json:"id"`
	Namespace    string     `json:"namespace"`
	Content      string     `json:"content"`
	Truncated    bool       `json:"truncated,omitempty"`
	OccurredAt   *time.Time `json:"occurred_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	ValidFrom    *time.Time `json:"valid_from,omitempty"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
	Confidence   float32    `json:"confidence,omitempty"`
	Tags         []string   `json:"tags,omitempty"`
	ExternalRefs []string   `json:"external_refs,omitempty"`
}

// ZoomResult is a hit with its surroundings. For an episode, Before and After
// are its neighbours (oldest first inside each) and Facts are the live facts
// that cite it. For a fact, Sources are the episodes it rests on, oldest first.
type ZoomResult struct {
	Hit     ZoomItem   `json:"hit"`
	Before  []ZoomItem `json:"before,omitempty"`
	After   []ZoomItem `json:"after,omitempty"`
	Facts   []ZoomItem `json:"facts,omitempty"`
	Sources []ZoomItem `json:"sources,omitempty"`
	Basis   string     `json:"basis,omitempty"`
}

// ZoomEpisode returns an episode in full with the episodes around it and the
// facts that cite it. The episode must live in one of namespaceSlugs (each
// matches itself and its descendants); otherwise it is reported as not found,
// the same answer as for an id that does not exist, so zoom cannot be used to
// probe another namespace.
func (b *Brain) ZoomEpisode(ctx context.Context, namespaceSlugs []string, episodeID int64, window int) (*ZoomResult, error) {
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}
	window = clampZoomWindow(window)

	hit, nsID, err := b.zoomEpisodeRow(ctx, nsIDs, episodeID, false)
	if err != nil {
		return nil, err
	}
	res := &ZoomResult{Hit: hit, Basis: ZoomBasis}
	occurred := *hit.OccurredAt

	if res.Before, err = b.zoomNeighbours(ctx, nsID, occurred, episodeID, window, true); err != nil {
		return nil, err
	}
	if res.After, err = b.zoomNeighbours(ctx, nsID, occurred, episodeID, window, false); err != nil {
		return nil, err
	}

	rows, err := b.pool.Query(ctx,
		`SELECT f.id, n.slug, f.content, f.created_at, f.valid_from, f.valid_until, f.confidence, f.tags
		 FROM fact_sources fs
		 JOIN facts f ON f.id = fs.fact_id
		 JOIN namespaces n ON n.id = f.namespace_id
		 WHERE fs.episode_id = $1 AND f.deleted_at IS NULL AND f.namespace_id = ANY($2)
		 ORDER BY f.created_at, f.id LIMIT $3`,
		episodeID, nsIDs, zoomLinkedLimit)
	if err != nil {
		return nil, fmt.Errorf("zoom facts of episode: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		it := ZoomItem{Type: "fact"}
		if err := rows.Scan(&it.ID, &it.Namespace, &it.Content, &it.CreatedAt, &it.ValidFrom, &it.ValidUntil, &it.Confidence, &it.Tags); err != nil {
			return nil, fmt.Errorf("scan zoom fact: %w", err)
		}
		res.Facts = append(res.Facts, it)
	}
	return res, rows.Err()
}

// ZoomFact returns a fact in full with the episodes it rests on (from
// fact_sources). A fact that was superseded is still returned, with its
// valid_until, because a recall hit may point at one. A fact consolidated
// without sources has an empty Sources list.
func (b *Brain) ZoomFact(ctx context.Context, namespaceSlugs []string, factID int64) (*ZoomResult, error) {
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}
	hit := ZoomItem{Type: "fact", ID: factID}
	err = b.pool.QueryRow(ctx,
		`SELECT n.slug, f.content, f.created_at, f.valid_from, f.valid_until, f.confidence, f.tags
		 FROM facts f JOIN namespaces n ON n.id = f.namespace_id
		 WHERE f.id = $1 AND f.deleted_at IS NULL AND f.namespace_id = ANY($2)`,
		factID, nsIDs,
	).Scan(&hit.Namespace, &hit.Content, &hit.CreatedAt, &hit.ValidFrom, &hit.ValidUntil, &hit.Confidence, &hit.Tags)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrFactNotFound
		}
		return nil, fmt.Errorf("zoom fact: %w", err)
	}

	res := &ZoomResult{Hit: hit}
	rows, err := b.pool.Query(ctx,
		`SELECT e.id FROM fact_sources fs JOIN episodes e ON e.id = fs.episode_id
		 WHERE fs.fact_id = $1 AND e.deleted_at IS NULL AND e.namespace_id = ANY($2)
		 ORDER BY e.occurred_at, e.id LIMIT $3`,
		factID, nsIDs, zoomLinkedLimit)
	if err != nil {
		return nil, fmt.Errorf("zoom sources of fact: %w", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan zoom source: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		it, _, err := b.zoomEpisodeRow(ctx, nsIDs, id, true)
		if err != nil {
			return nil, err
		}
		res.Sources = append(res.Sources, it)
	}
	return res, nil
}

// zoomEpisodeRow loads one live episode inside nsIDs. cut shortens its text,
// for neighbours and sources; the hit of a zoom is read in full.
func (b *Brain) zoomEpisodeRow(ctx context.Context, nsIDs []int64, id int64, cut bool) (ZoomItem, int64, error) {
	it := ZoomItem{Type: "episode", ID: id}
	var nsID int64
	var occurred time.Time
	err := b.pool.QueryRow(ctx,
		`SELECT e.namespace_id, n.slug, e.content, e.occurred_at, e.created_at, e.tags, e.external_refs
		 FROM episodes e JOIN namespaces n ON n.id = e.namespace_id
		 WHERE e.id = $1 AND e.deleted_at IS NULL AND e.namespace_id = ANY($2)`,
		id, nsIDs,
	).Scan(&nsID, &it.Namespace, &it.Content, &occurred, &it.CreatedAt, &it.Tags, &it.ExternalRefs)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return it, 0, ErrEpisodeNotFound
		}
		return it, 0, fmt.Errorf("zoom episode: %w", err)
	}
	it.OccurredAt = &occurred
	if cut {
		it.Content, it.Truncated = cutRunes(it.Content, zoomNeighbourRunes)
	}
	return it, nsID, nil
}

// zoomNeighbours returns up to n live episodes of one namespace next to the hit
// at (occurred, id): the ones before it when before is true, else the ones after.
// Each side is returned oldest first. The hit's own id breaks ties between
// episodes with the same timestamp, so the hit is never its own neighbour and no
// neighbour is listed twice.
func (b *Brain) zoomNeighbours(ctx context.Context, nsID int64, occurred time.Time, id int64, n int, before bool) ([]ZoomItem, error) {
	cmp, order := ">", "ASC"
	if before {
		cmp, order = "<", "DESC"
	}
	rows, err := b.pool.Query(ctx,
		`SELECT e.id, n.slug, e.content, e.occurred_at, e.created_at, e.tags
		 FROM episodes e JOIN namespaces n ON n.id = e.namespace_id
		 WHERE e.namespace_id = $1 AND e.deleted_at IS NULL AND (e.occurred_at, e.id) `+cmp+` ($2, $3)
		 ORDER BY e.occurred_at `+order+`, e.id `+order+` LIMIT $4`,
		nsID, occurred, id, n)
	if err != nil {
		return nil, fmt.Errorf("zoom neighbours: %w", err)
	}
	defer rows.Close()
	var out []ZoomItem
	for rows.Next() {
		it := ZoomItem{Type: "episode"}
		var at time.Time
		if err := rows.Scan(&it.ID, &it.Namespace, &it.Content, &at, &it.CreatedAt, &it.Tags); err != nil {
			return nil, fmt.Errorf("scan zoom neighbour: %w", err)
		}
		it.OccurredAt = &at
		it.Content, it.Truncated = cutRunes(it.Content, zoomNeighbourRunes)
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if before {
		// Fetched newest first to take the n nearest; hand them back oldest first.
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, nil
}

// clampZoomWindow turns a requested window into one in 1..MaxZoomWindow; zero
// or a negative number means the default.
func clampZoomWindow(w int) int {
	switch {
	case w <= 0:
		return DefaultZoomWindow
	case w > MaxZoomWindow:
		return MaxZoomWindow
	default:
		return w
	}
}

// cutRunes shortens s to at most max runes and says whether it did.
func cutRunes(s string, max int) (string, bool) {
	r := []rune(s)
	if len(r) <= max {
		return s, false
	}
	return string(r[:max]), true
}
