package brain

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrRenameInvalid means a rename has no spelling to rename, no new name, a name that
// is too long, or a name that would change nothing.
var ErrRenameInvalid = errors.New("brain: rename needs an entity and a different name")

// ErrEntityNotFound means no fact and no relation in the namespace carries the spelling
// that was asked to be renamed.
var ErrEntityNotFound = errors.New("brain: no fact or relation carries that entity")

// RenameReport says what a rename changed, or in a dry run what it would change.
type RenameReport struct {
	// From is the spelling that was asked for, as it was given.
	From string `json:"from"`
	// Requested is the new name as it was typed; To is what the write side stores.
	// They differ when the name needs normalising — capitals, a leading "the", an
	// address in a note — and the UI says so before anything happens.
	Requested  string `json:"requested"`
	To         string `json:"to"`
	Facts      int    `json:"facts"`
	Relations  int    `json:"relations"`
	Duplicates int    `json:"duplicates"`
	SelfLoops  int    `json:"self_loops"`
	DryRun     bool   `json:"dry_run"`
}

// RenameEntity makes every fact and relation that carries `from` read as `to`. It is the
// one place a name can be changed by hand: the clean-up only folds spellings that are
// already the same thing, and a note never folds at all, so a name that says the right
// thing in a clumsy way had no way out before this.
//
// The new name is stored in the form NormalizeEntity writes, because every new fact is
// written that way too; storing it verbatim would split the name again on the next
// episode. A dry run does the whole rewrite and rolls back, so the counts are exactly
// what the real run would do.
//
// Renaming onto a spelling that already exists is allowed and behaves like a merge:
// relations that become identical collapse into the most confident one and a relation
// from the name to itself is removed.
func (b *Brain) RenameEntity(ctx context.Context, namespaceSlugs []string, from, to string, dryRun bool) (*RenameReport, error) {
	if !dryRun {
		if err := requireWrite(ctx); err != nil {
			return nil, err
		}
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" ||
		utf8.RuneCountInString(from) > maxEntityNameLen || utf8.RuneCountInString(to) > maxEntityNameLen {
		return nil, ErrRenameInvalid
	}
	stored, ok := NormalizeEntity(to)
	if !ok || stored == "" || stored == from {
		return nil, ErrRenameInvalid
	}

	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("rename entity: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a rollback after commit is a no-op

	rep := &RenameReport{From: from, Requested: to, To: stored, DryRun: dryRun}

	rw, err := rewriteEntitySpellings(ctx, tx, nsIDs, stored, []string{entityKey(from)})
	if err != nil {
		return nil, fmt.Errorf("rename entity: %w", err)
	}
	if rw.Facts == 0 && rw.Relations == 0 {
		return nil, ErrEntityNotFound
	}
	rep.Facts, rep.Relations, rep.Duplicates, rep.SelfLoops = rw.Facts, rw.Relations, rw.Duplicates, rw.SelfLoops

	scopes, err := b.aliasScopes(ctx, namespaceSlugs)
	if err != nil {
		return nil, fmt.Errorf("rename entity: %w", err)
	}
	for _, scope := range scopes {
		if err := recordEntityAlias(ctx, tx, scope, entityKey(from), stored); err != nil {
			return nil, fmt.Errorf("rename entity: %w", err)
		}
	}

	if dryRun {
		return rep, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("rename entity: commit: %w", err)
	}
	return rep, nil
}
