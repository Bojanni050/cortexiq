package brain

import (
	"regexp"
	"strings"
)

// Cosine similarity says two statements are about the same thing, not that they
// say the same. A changed number or an added "not" barely moves an embedding
// (0.92 to 0.97 with the production model), well above the duplicate threshold.
// This guard keeps such a pair from being merged without anyone reading it.

var (
	numberToken = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	// English and Dutch, the two languages facts are written in.
	negationWord = regexp.MustCompile(`(?i)\b(not|no|never|none|without|cannot|niet|geen|nooit|zonder)\b|n['’]t\b`)
)

// factNumbers returns the numbers in s, normalised so that "0,90" equals "0.9"
// and "04" equals "4".
func factNumbers(s string) map[string]bool {
	out := map[string]bool{}
	for _, n := range numberToken.FindAllString(s, -1) {
		n = strings.ReplaceAll(n, ",", ".")
		if strings.Count(n, ".") == 1 {
			n = strings.TrimRight(strings.TrimRight(n, "0"), ".")
		}
		if t := strings.TrimLeft(n, "0"); t != "" && t[0] != '.' {
			n = t
		}
		out[n] = true
	}
	return out
}

// mergeWouldLose reports whether folding incoming into existing, which keeps only
// the text of existing, would drop a number or turn a claim around. It does not
// see changes in words alone ("enabled" versus "disabled").
func mergeWouldLose(existing, incoming string) bool {
	if negationWord.MatchString(existing) != negationWord.MatchString(incoming) {
		return true
	}
	have := factNumbers(existing)
	for n := range factNumbers(incoming) {
		if !have[n] {
			return true
		}
	}
	return false
}
