// Package capture turns an agent client's transcript into CortexIQ episodes.
//
// It is the Go form of the archive hook that ran as a Node script
// (~/.claude/hooks/cortexiq-archive.js) from 2026-12-07 to 2026-12-12 as a
// trial: only what the person typed and what the assistant answered, never
// tool output or thinking, with secrets blanked before anything leaves the
// machine. Keys, namespaces, tags and episode text are kept identical so the
// episodes the trial already stored are replaced in place, not duplicated.
package capture

import (
	"regexp"
	"strings"
)

// replacement is one redaction step. check, when set, vets a candidate the
// regular expression found: Go's RE2 has no lookaround, so the lookbehind and
// lookahead the Node version used are done here on the surrounding text.
type replacement struct {
	re    *regexp.Regexp
	to    string
	check func(s string, loc []int) bool
}

var redactions = []replacement{
	{re: regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|\z)`), to: "[SLEUTEL]"},
	{re: regexp.MustCompile(`\b(?:sk|rk|pk)[-_](?:live|test|proj|ant)?[-_]?[A-Za-z0-9_-]{16,}`), to: "[SLEUTEL]"},
	{re: regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}`), to: "[SLEUTEL]"},
	{re: regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}|\bAKIA[0-9A-Z]{16}\b|\bAIza[0-9A-Za-z_-]{30,}`), to: "[SLEUTEL]"},
	{re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{5,}`), to: "[TOKEN]"},
	{re: regexp.MustCompile(`(?i)\b(Bearer\s+)[A-Za-z0-9._~+/=-]{16,}`), to: "${1}[TOKEN]"},
	{re: regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://[^\s/:@]+:)[^\s/@]+@`), to: "${1}[WACHTWOORD]@"},
	// A value that is already a placeholder ("[SLEUTEL]") is left alone, the
	// (?!\[) the Node version had.
	{re: regexp.MustCompile(`(?i)\b((?:[A-Za-z0-9_]*(?:password|passwd|wachtwoord|secret|token|api[_-]?key))["']?\s*[:=]\s*["']?)([^\s"',;]{6,})`), to: "${1}[GEHEIM]",
		check: func(s string, loc []int) bool { return s[loc[4]] != '[' }},
	// Long random-looking runs: lower case, upper case and a digit all present.
	{re: regexp.MustCompile(`\b[A-Za-z0-9_-]{40,}\b`), to: "[REEKS]",
		check: func(s string, loc []int) bool {
			run := s[loc[0]:loc[1]]
			return strings.ContainsAny(run, "abcdefghijklmnopqrstuvwxyz") &&
				strings.ContainsAny(run, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") &&
				strings.ContainsAny(run, "0123456789")
		}},
	{re: regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`), to: "[E-MAIL]"},
	// Dutch phone numbers, not part of a longer word or number.
	{re: regexp.MustCompile(`(?:\+31|0031|0)[ -]?[1-9](?:[ -]?\d){8}`), to: "[TELEFOON]",
		check: func(s string, loc []int) bool {
			if loc[0] > 0 && isWordOrDot(s[loc[0]-1]) {
				return false
			}
			// A full stop after the number ends a sentence; a full stop and a
			// digit would be a decimal, which this is not a phone number of.
			if loc[1] >= len(s) {
				return true
			}
			next := s[loc[1]]
			if next == '.' {
				return loc[1]+1 >= len(s) || s[loc[1]+1] < '0' || s[loc[1]+1] > '9'
			}
			return !isWordOrDot(next)
		}},
}

// Redact blanks keys, tokens, passwords, addresses and phone numbers.
func Redact(text string) string {
	for _, r := range redactions {
		text = r.apply(text)
	}
	return text
}

func (r replacement) apply(s string) string {
	if r.check == nil {
		return r.re.ReplaceAllString(s, r.to)
	}
	var out strings.Builder
	pos := 0  // everything before pos is already written
	scan := 0 // where the next search starts
	for scan <= len(s) {
		loc := r.re.FindStringSubmatchIndex(s[scan:])
		if loc == nil {
			break
		}
		for k := range loc { // make the indices relative to s, not to s[scan:]
			if loc[k] >= 0 {
				loc[k] += scan
			}
		}
		if r.check(s, loc) {
			out.WriteString(s[pos:loc[0]])
			out.Write(r.re.ExpandString(nil, r.to, s, loc))
			pos, scan = loc[1], loc[1]
			if loc[1] == loc[0] {
				scan++
			}
			continue
		}
		// Rejected: the next candidate may begin inside this one, as it
		// would for a regex engine that tries every start position.
		scan = loc[0] + 1
	}
	out.WriteString(s[pos:])
	return out.String()
}

func isWordOrDot(b byte) bool {
	return b == '_' || b == '.' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
