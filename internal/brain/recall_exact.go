package brain

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/queries"
)

// minExactRunes is the shortest literal lookup. One character matches nearly
// every row, which is a scan that answers nothing.
const minExactRunes = 2

// ErrExactTypes means an exact lookup was asked to search failures or goals,
// which have no literal arm.
var ErrExactTypes = errors.New("brain: exact lookup searches facts and episodes only")

// validateRecallWindows rejects time arguments that contradict each other. It is
// shared by the semantic and the exact recall so both refuse the same input.
func validateRecallWindows(opts RecallOptions) error {
	if opts.From != nil && opts.To != nil && !opts.From.Before(*opts.To) {
		return fmt.Errorf("invalid time window: from must be before to")
	}
	if opts.KnownFrom != nil && opts.KnownTo != nil && !opts.KnownFrom.Before(*opts.KnownTo) {
		return fmt.Errorf("invalid knowledge window: known_from must be before known_to")
	}
	if opts.AsOf != nil && (opts.KnownFrom != nil || opts.KnownTo != nil) {
		return fmt.Errorf("as_of cannot be combined with known_from/known_to: as_of is the point form of the same axis")
	}
	return nil
}

// recallExact answers an identifier lookup: every live fact and episode in the
// namespaces whose text contains the query as one case-insensitive substring,
// newest first. It skips what makes semantic recall fuzzy on purpose: no
// embedding (so no embedder call), no keyword tokenising, no fusion, rerank,
// MMR or boosts, and the query text is not read for time phrases, because it is
// an identifier and not a question. Time and tag arguments still apply.
func (b *Brain) recallExact(ctx context.Context, namespaces []string, query string, limit int, opts RecallOptions, tr *RecallTrace) ([]RecallResult, error) {
	if err := validateRecallWindows(opts); err != nil {
		return nil, err
	}
	if failures, goals := opts.includesWork(); failures || goals {
		return nil, ErrExactTypes
	}
	query = strings.TrimSpace(query)
	if err := validateContent(query); err != nil {
		return nil, err
	}
	if n := len([]rune(query)); n < minExactRunes {
		return nil, fmt.Errorf("exact lookup needs at least %d characters", minExactRunes)
	}
	tagAll, err := NormalizeTags(opts.Tags)
	if err != nil {
		return nil, err
	}
	tagAny, err := NormalizeTags(opts.TagsAny)
	if err != nil {
		return nil, err
	}
	tags := queries.TagFilter{All: tagAll, Any: tagAny}
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaces)
	if err != nil {
		return nil, err
	}

	started := time.Now()
	stage := tr.stage(started)
	if tr != nil {
		tr.Query, tr.Limit, tr.Candidates = query, limit, limit
		tr.Namespaces, tr.NamespaceIDs = namespaces, len(nsIDs)
		tr.Tags, tr.TagsAny = tagAll, tagAny
	}
	known := queries.Known{From: opts.KnownFrom, To: opts.KnownTo}
	historical := opts.AsOf != nil || known.From != nil || known.To != nil

	facts, episodes := opts.includes()
	var results []RecallResult
	if facts {
		sql, args, err := b.queries.RecallFactsExact(nsIDs, query, limit, opts.AsOf, opts.From, opts.To, known, tags)
		if err != nil {
			return nil, fmt.Errorf("build exact fact query: %w", err)
		}
		rs, err := b.runRecall(ctx, sql, args, "fact")
		if err != nil {
			return nil, fmt.Errorf("exact query facts: %w", err)
		}
		stage("facts_exact", len(rs))
		results = append(results, rs...)
	}
	if episodes {
		sql, args, err := b.queries.RecallEpisodesExact(nsIDs, query, limit, opts.AsOf, opts.From, opts.To, known, tags)
		if err != nil {
			return nil, fmt.Errorf("build exact episode query: %w", err)
		}
		rs, err := b.runRecall(ctx, sql, args, "episode")
		if err != nil {
			return nil, fmt.Errorf("exact query episodes: %w", err)
		}
		stage("episodes_exact", len(rs))
		results = append(results, rs...)
	}
	for i := range results {
		results[i].Match = "exact"
	}

	// One timeline across both kinds: an episode by when it happened, a fact by
	// when it was recorded. Equal times fall back to id, newest first.
	sort.SliceStable(results, func(i, j int) bool {
		if !results[i].refTime.Equal(results[j].refTime) {
			return results[i].refTime.After(results[j].refTime)
		}
		return results[i].ID > results[j].ID
	})
	if len(results) > limit {
		results = results[:limit]
	}
	b.attachProvenance(ctx, results)

	// Like any recall, a live lookup counts as use of the facts it returns; a
	// historical or traced one is an inspection and does not.
	if !historical && tr == nil {
		b.touchRecalledFacts(ctx, results)
	}
	if tr != nil {
		for i := range results {
			results[i].Trace = results[i].trace()
		}
		tr.TotalMillis = float64(time.Since(started).Microseconds()) / 1000
	}
	return results, nil
}
