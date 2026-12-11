package main

import (
	"fmt"
	"strings"
)

const (
	recallDepthNormal = "normal"
	recallDepthDeep   = "deep"

	// deepLimitFactor widens the candidate set of a deep recall. The cap equals
	// the ceiling Brain.recall applies to any limit, so asking for more would
	// only be silently cut there.
	deepLimitFactor = 3
	deepLimitCap    = 100
)

// parseRecallDepth validates the depth argument. An empty value is normal, so
// existing callers see no change. An unknown value is an error rather than a
// silent fallback: a typo such as "deeper" would otherwise return a shallow
// answer that looks like a thorough one.
func parseRecallDepth(raw string) (string, error) {
	switch d := strings.ToLower(strings.TrimSpace(raw)); d {
	case "", recallDepthNormal:
		return recallDepthNormal, nil
	case recallDepthDeep:
		return recallDepthDeep, nil
	default:
		return "", fmt.Errorf("unknown depth %q: use normal or deep", raw)
	}
}

// deepRecallLimit is the number of candidates a deep recall fetches for a
// requested limit. A non-positive limit means the default of 10.
func deepRecallLimit(limit int) int {
	if limit <= 0 {
		limit = 10
	}
	if n := limit * deepLimitFactor; n < deepLimitCap {
		return n
	}
	return deepLimitCap
}

const (
	recallMatchSemantic = "semantic"
	recallMatchExact    = "exact"
)

// parseRecallMatch validates the match argument. An empty value is semantic, so
// existing callers see no change. An unknown value is an error for the same
// reason as in parseRecallDepth: a typo must not quietly fall back to the fuzzy
// search the caller was trying to avoid.
func parseRecallMatch(raw string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(raw)); m {
	case "", recallMatchSemantic:
		return recallMatchSemantic, nil
	case recallMatchExact:
		return recallMatchExact, nil
	default:
		return "", fmt.Errorf("unknown match %q: use semantic or exact", raw)
	}
}
