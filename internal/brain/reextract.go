// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"time"

	"github.com/Bojanni050/cortexiq/internal/reasoner"
)

// reextractMinChars keeps short turns out of a re-extraction: an episode this
// small that yielded no fact most likely states none.
const reextractMinChars = 200

// ReextractOptions narrows and arms a re-extraction. With Preview and Apply both
// off it only counts, and no model is called.
type ReextractOptions struct {
	Preview bool      // call the model and report the facts, store nothing
	Apply   bool      // call the model and store the facts
	From    time.Time // only episodes stored at or after this; zero means no bound
	To      time.Time // only episodes stored before this; zero means no bound
	Limit   int       // at most this many episodes; 0 means all
}

// ReextractItem is what one episode gave.
type ReextractItem struct {
	EpisodeID int64    `json:"episode_id"`
	Facts     []string `json:"facts,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// ReextractReport says which consolidated episodes have no fact and, after a
// preview or an apply, what the extractor made of them.
type ReextractReport struct {
	Candidates int             `json:"candidates"`
	Processed  int             `json:"processed"`
	Chatter    int             `json:"chatter"`
	Created    int             `json:"created"`
	Deduped    int             `json:"deduped"`
	Refused    int             `json:"refused"`
	Failed     int             `json:"failed"`
	Applied    bool            `json:"applied"`
	Items      []ReextractItem `json:"items"`
}

// Reextract reads again the episodes a consolidation run passed without getting
// a single fact out of them, such as during a model that answered nothing. Each
// episode gets its own call, so the cap on facts per call cannot crowd one out.
// The checkpoint is not moved and no fact is removed; an old statement cannot
// expire newer news, because contradictions are ordered by when the source
// episodes happened.
func (b *Brain) Reextract(ctx context.Context, namespaceSlug string, opts ReextractOptions) (ReextractReport, error) {
	rep := ReextractReport{Applied: opts.Apply, Items: []ReextractItem{}}
	ids, err := b.resolveNamespaceIDs(ctx, []string{namespaceSlug})
	if err != nil {
		return rep, fmt.Errorf("reextract: %w", err)
	}
	var on []int64
	for _, id := range ids {
		_, enabled, err := b.consolidationEnabled(ctx, id)
		if err != nil {
			return rep, fmt.Errorf("reextract: %w", err)
		}
		if enabled {
			on = append(on, id)
		}
	}

	var from, to *time.Time
	if !opts.From.IsZero() {
		from = &opts.From
	}
	if !opts.To.IsZero() {
		to = &opts.To
	}
	rows, err := b.pool.Query(ctx,
		`SELECT e.id, e.namespace_id, e.content
		   FROM episodes e JOIN consolidation_progress p ON p.namespace_id = e.namespace_id
		  WHERE e.namespace_id = ANY($1) AND e.deleted_at IS NULL AND e.superseded_by IS NULL
		    AND e.id <= p.last_episode_id AND char_length(btrim(e.content)) >= $2
		    AND ($3::timestamptz IS NULL OR e.created_at >= $3)
		    AND ($4::timestamptz IS NULL OR e.created_at < $4)
		    AND NOT EXISTS (SELECT 1 FROM fact_sources s WHERE s.episode_id = e.id)
		  ORDER BY e.id`,
		idsOrEmpty(on), reextractMinChars, from, to)
	if err != nil {
		return rep, fmt.Errorf("reextract: find episodes: %w", err)
	}
	type candidate struct {
		id, ns  int64
		content string
	}
	var found []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.ns, &c.content); err != nil {
			rows.Close()
			return rep, fmt.Errorf("reextract: scan episode: %w", err)
		}
		found = append(found, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return rep, fmt.Errorf("reextract: episodes: %w", err)
	}

	rep.Candidates = len(found)
	if opts.Limit > 0 && len(found) > opts.Limit {
		found = found[:opts.Limit]
	}
	if !opts.Preview && !opts.Apply {
		for _, c := range found {
			rep.Items = append(rep.Items, ReextractItem{EpisodeID: c.id})
		}
		return rep, nil
	}

	for _, c := range found {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		rep.Processed++
		item := ReextractItem{EpisodeID: c.id}
		cfg := b.namespaceRunConfig(ctx, c.ns)
		texts := []string{c.content}

		if b.triage != nil {
			// A triage that fails lets the episode through, as consolidation does.
			if tv, err := b.triage.Triage(ctx, texts); err == nil && tv != nil && tv.Verdict == reasoner.TriageChatter {
				rep.Chatter++
				rep.Items = append(rep.Items, item)
				continue
			}
		}

		facts, err := b.reasoner.ReasonStructured(reasoner.WithMission(ctx, cfg.factMission), texts, b.namespaceSubject(ctx, c.ns))
		if err != nil {
			rep.Failed++
			item.Error = err.Error()
			rep.Items = append(rep.Items, item)
			continue
		}
		for _, sf := range facts {
			item.Facts = append(item.Facts, sf.Summary)
			if !opts.Apply {
				continue
			}
			r, err := b.storeFactWithConfig(ctx, c.ns, sf, []int64{c.id}, cfg)
			if err != nil {
				rep.Failed++
				item.Error = err.Error()
				continue
			}
			if r.created {
				rep.Created++
			}
			if r.deduped {
				rep.Deduped++
			}
			if r.refused {
				rep.Refused++
			}
		}
		rep.Items = append(rep.Items, item)
	}
	return rep, nil
}
