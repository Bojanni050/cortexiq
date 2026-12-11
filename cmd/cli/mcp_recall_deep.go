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
