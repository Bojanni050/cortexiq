package brain

import (
	"context"
	"fmt"
	"strings"
)

// SweepReport says what one background pass over the duplicate groups did.
type SweepReport struct {
	// Decidable is how many groups the pass found that need no judgement.
	Decidable int `json:"decidable"`
	// Merged is how many of those were actually folded together. A group whose
	// spellings all read the same is not a merge and is not counted.
	Merged int `json:"merged"`
	// Facts and Relations count what the merges rewrote.
	Facts     int `json:"facts"`
	Relations int `json:"relations"`
	// Failed counts the groups a merge refused; the pass went on with the rest.
	Failed int `json:"failed"`
	// FirstError is the reason the first of those failed, for the log line.
	FirstError string `json:"first_error,omitempty"`
	// Folded and Refused name the groups behind those counts, so a pass can be read
	// back: a merge nobody can trace is a merge nobody can undo.
	Folded  []SweepMerge   `json:"folded,omitempty"`
	Refused []SweepRefusal `json:"refused,omitempty"`
}

// SweepMerge is one group the sweep folded: the spelling that stayed, the spellings
// that went into it, and what that rewrote.
type SweepMerge struct {
	Keep      string   `json:"keep"`
	Folded    []string `json:"folded"`
	Facts     int      `json:"facts"`
	Relations int      `json:"relations"`
}

// SweepRefusal is a group the sweep meant to fold and could not, with the reason.
type SweepRefusal struct {
	Keep   string   `json:"keep"`
	Folded []string `json:"folded"`
	Error  string   `json:"error"`
}

// SweepCleanup folds the duplicate groups that need no judgement — the ones that
// differ only in capitals or by a leading "the" — into the spelling the system
// writes itself. It is the decision the Clean-up screen offers, taken without
// anyone to press the button.
//
// It reads the groups whole rather than as the screen shows them: the screen caps
// its list at a hundred, and a pass that stopped where the screen stops would keep
// returning to the same hundred groups while the rest waited behind them.
//
// It stays on the safe side of that decision in two ways. It only touches a group
// whose Keep the server computed for it (canonicalSpelling). And it merges one
// group at a time through MergeEntities, so the same transaction rules apply as
// when a person presses the button: fact texts, embeddings and contradictions are
// left alone. The empty-Keep check stays as a guard: a group the report could not
// decide is never folded, whatever a future kind decides.
func (b *Brain) SweepCleanup(ctx context.Context, namespaceSlugs []string) (SweepReport, error) {
	var rep SweepReport
	if err := requireWrite(ctx); err != nil {
		return rep, err
	}
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return rep, err
	}
	factCounts, relCounts, err := b.entitySpellings(ctx, nsIDs)
	if err != nil {
		return rep, err
	}
	for _, g := range buildDuplicates(factCounts, relCounts) {
		if g.Keep == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		rep.Decidable++
		others := mergeTargets(g)
		if len(others) == 0 {
			continue
		}
		m, err := b.MergeEntities(ctx, namespaceSlugs, g.Keep, others, false)
		if err != nil {
			rep.Failed++
			if rep.FirstError == "" {
				rep.FirstError = fmt.Sprintf("%s: %v", g.Keep, err)
			}
			rep.Refused = append(rep.Refused, SweepRefusal{Keep: g.Keep, Folded: others, Error: err.Error()})
			continue
		}
		rep.Merged++
		rep.Facts += m.Facts
		rep.Relations += m.Relations
		rep.Folded = append(rep.Folded, SweepMerge{Keep: g.Keep, Folded: others, Facts: m.Facts, Relations: m.Relations})
	}
	return rep, nil
}

// mergeTargets lists the spellings a decidable group folds away: everything that
// does not already read as the kept spelling. A group without a Keep has nothing
// to fold, which is how groups that differ in a separator or carry a "(note)" stay
// out of the sweep.
//
// The comparison is exact on purpose. Keep is the canonical spelling, so a variant
// that only differs in capitals is exactly what has to be folded in; comparing
// without capitals would empty every case group and merge nothing.
func mergeTargets(g DuplicateGroup) []string {
	if g.Keep == "" {
		return nil
	}
	others := make([]string, 0, len(g.Variants))
	for _, v := range g.Variants {
		if strings.TrimSpace(v.Name) != g.Keep {
			others = append(others, v.Name)
		}
	}
	return others
}
