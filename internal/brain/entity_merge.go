package brain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrMergeInvalid means a merge request names no spelling to keep or no spelling
// to fold into it.
var ErrMergeInvalid = errors.New("brain: merge needs a spelling to keep and at least one other")

// ErrMergeNote means a merge would fold a spelling that carries a note — an instance
// ("Varnish (white-vision.nl server)"), an address ("Nextcloud (bcnd.nl)"), a file or a
// path, or a list of examples — into one that carries another note or none. That text
// is what tells two rows apart, so a merge never drops or rewrites it.
var ErrMergeNote = errors.New("brain: merge cannot change the note in a name")

const maxEntityNameLen = 200

// mergeCrossNote reports whether folding variant into keep would move it across a note
// that must survive. Every note survives: an instance, an address, a file, a list of
// examples — the text is the only thing that tells two rows apart.
func mergeCrossNote(keep, variant string) error {
	if kn, vn := nameNote(keep), nameNote(variant); kn != vn {
		return fmt.Errorf("%w: %q and %q carry different notes", ErrMergeNote, variant, keep)
	}
	return nil
}

// MergeReport says what a merge changed, or in a dry run what it would change.
type MergeReport struct {
	Keep       string   `json:"keep"`
	Variants   []string `json:"variants"`
	Facts      int      `json:"facts"`
	Relations  int      `json:"relations"`
	Duplicates int      `json:"duplicates"`
	SelfLoops  int      `json:"self_loops"`
	DryRun     bool     `json:"dry_run"`
}

// MergeEntities makes every spelling in variants read as keep: the entity of each
// fact and both ends of each relation that carry one of them are rewritten.
// Matching ignores capitals and surrounding spaces, like the rest of the entity
// code. Afterwards the relations that became identical collapse into the most
// confident one, and a relation that now points from an entity to itself is
// removed (both as soft deletes). Fact texts, embeddings and history rows such as
// contradictions are left as they were.
//
// The work runs in one transaction. A dry run does all of it and rolls back, so
// the counts are exactly what the real run would do.
func (b *Brain) MergeEntities(ctx context.Context, namespaceSlugs []string, keep string, variants []string, dryRun bool) (*MergeReport, error) {
	if !dryRun {
		if err := requireWrite(ctx); err != nil {
			return nil, err
		}
	}
	keep = strings.TrimSpace(keep)
	if keep == "" || utf8.RuneCountInString(keep) > maxEntityNameLen {
		return nil, ErrMergeInvalid
	}
	seen := map[string]bool{}
	var keys, names []string
	for _, v := range variants {
		v = strings.TrimSpace(v)
		if v == "" || utf8.RuneCountInString(v) > maxEntityNameLen {
			return nil, ErrMergeInvalid
		}
		k := strings.ToLower(v)
		if seen[k] {
			continue
		}
		// A note says which instance is meant, so a fold must not move a spelling
		// across it: that would either erase the clarification or hand one
		// instance's facts to another.
		if err := mergeCrossNote(keep, v); err != nil {
			return nil, err
		}
		seen[k] = true
		keys = append(keys, k)
		names = append(names, v)
	}
	if len(keys) == 0 {
		return nil, ErrMergeInvalid
	}

	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("merge entities: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a rollback after commit is a no-op

	rep := &MergeReport{Keep: keep, Variants: names, DryRun: dryRun}

	rw, err := rewriteEntitySpellings(ctx, tx, nsIDs, keep, keys)
	if err != nil {
		return nil, fmt.Errorf("merge entities: %w", err)
	}
	rep.Facts, rep.Relations, rep.Duplicates, rep.SelfLoops = rw.Facts, rw.Relations, rw.Duplicates, rw.SelfLoops

	// Remember the decision, or the next extraction writes the old spelling again.
	scopes, err := b.aliasScopes(ctx, namespaceSlugs)
	if err != nil {
		return nil, fmt.Errorf("merge entities: %w", err)
	}
	for _, scope := range scopes {
		for _, key := range keys {
			if err := recordEntityAlias(ctx, tx, scope, key, keep); err != nil {
				return nil, fmt.Errorf("merge entities: %w", err)
			}
		}
	}

	if dryRun {
		return rep, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("merge entities: commit: %w", err)
	}
	return rep, nil
}
