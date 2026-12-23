package capture

import (
	"crypto/sha1" //nolint:gosec // identifies content for change detection, not security; matches the state files the Node hook wrote
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxBytes is the most one episode carries. The server refuses more than
// 10,000 bytes, and the header line the episode starts with comes on top.
const MaxBytes = 9000

// Episode is the body of POST /api/v1/remember for one stored turn (or one
// part of a long turn).
type Episode struct {
	Namespace    string   `json:"namespace"`
	Content      string   `json:"content"`
	ExternalKey  string   `json:"external_key"`
	ExternalRefs []string `json:"external_refs"`
	OccurredAt   string   `json:"occurred_at"`
	Importance   float64  `json:"importance"`
	Tags         []string `json:"tags"`
	Supersedes   bool     `json:"supersedes"`
}

// Hash identifies the episode's content so an unchanged one is not sent again.
func (e Episode) Hash() string {
	sum := sha1.Sum([]byte(e.Content)) //nolint:gosec // see import
	return hex.EncodeToString(sum[:])
}

func norm(p string) string { return strings.ToLower(strings.ReplaceAll(p, `\`, "/")) }

// Allowed reports whether cwd may be captured. AllowAll captures every
// project; otherwise cwd must sit under an allowed root. An empty allow list
// without AllowAll allows nothing: capture starts inert. Exclude vetoes both.
func Allowed(cwd string, cfg Config) bool {
	dir := strings.TrimRight(norm(cwd), "/") + "/"
	allowed := cfg.AllowAll
	if !allowed {
		for _, root := range cfg.Allow {
			r := strings.TrimRight(norm(root), "/")
			if r == "" {
				continue
			}
			if strings.HasPrefix(dir, r+"/") {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		return false
	}
	for _, part := range cfg.Exclude {
		if part != "" && strings.Contains(dir, norm(part)) {
			return false
		}
	}
	return true
}

var (
	slugBad   = regexp.MustCompile(`[^a-z0-9_-]+`)
	slugStart = regexp.MustCompile(`^[^a-z0-9]+`)
)

// Slug names the project: the last folder of cwd as a namespace segment.
func Slug(cwd string) string {
	s := slugBad.ReplaceAllString(path.Base(norm(cwd)), "-")
	s = slugStart.ReplaceAllString(s, "")
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" {
		return "overig"
	}
	return s
}

// chunk splits text on a line break where it can, at most maxBytes per part.
func chunk(text string, maxBytes int) []string {
	var parts []string
	rest := text
	for len(rest) > maxBytes {
		end := maxBytes
		for end > 0 && !utf8.RuneStart(rest[end]) {
			end--
		}
		if nl := strings.LastIndex(rest[:end], "\n"); float64(nl) > float64(end)*0.5 {
			end = nl
		}
		if part := strings.TrimSpace(rest[:end]); part != "" {
			parts = append(parts, part)
		}
		rest = strings.TrimSpace(rest[end:])
	}
	if rest != "" {
		parts = append(parts, rest)
	}
	return parts
}

// clipRunes keeps the first max characters and marks the cut. A text that fits
// is returned as it is; the cut never splits a character.
func clipRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimRight(string(r[:max]), " \n\t") + "\n[…ingekort]"
}

// BuildEpisodes turns parsed turns into the episodes to store, already redacted.
// A turn without an answer, without an id, older than cfg.Since, or containing
// a skip term is left out.
func BuildEpisodes(turns []Turn, session, cwd string, cfg Config) []Episode {
	project := ProjectSlug(cwd)
	withAssistant := AssistantEnabled(cfg)
	skip := make([]string, 0, len(cfg.SkipTerms))
	for _, t := range cfg.SkipTerms {
		skip = append(skip, strings.ToLower(t))
	}
	var out []Episode
	for _, turn := range turns {
		if len(turn.Answer) == 0 || turn.ID == "" || turn.At < cfg.Since {
			continue
		}
		answer := strings.Join(turn.Answer, "\n\n")
		// Skip terms look at the whole turn, not at what survives the clip or the
		// switch: a turn about a vetoed client stays out even when its name only
		// shows up in the part that would have been cut.
		lower := strings.ToLower("Gebruiker: " + turn.User + "\n\nAssistent: " + answer)
		body := "Gebruiker: " + turn.User
		if withAssistant {
			body += "\n\nAssistent: " + clipRunes(answer, AssistantClipRunes)
		}
		skipped := false
		for _, term := range skip {
			if term != "" && strings.Contains(lower, term) {
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		day := turn.At
		if len(day) > 10 {
			day = day[:10]
		}
		parts := chunk(Redact(body), MaxBytes-200)
		for i, part := range parts {
			label := ""
			if len(parts) > 1 {
				label = fmt.Sprintf(" (deel %d/%d)", i+1, len(parts))
			}
			out = append(out, Episode{
				Namespace:    "/archief/claude-code/" + project,
				Content:      fmt.Sprintf("Claude Code, project %s, %s%s\n\n%s", project, day, label, part),
				ExternalKey:  fmt.Sprintf("cc:%s:%s:%d", session, turn.ID, i),
				ExternalRefs: []string{"session:" + session},
				OccurredAt:   turn.At,
				Importance:   0.3,
				Tags:         []string{"sessie", "claude-code"},
				Supersedes:   true,
			})
		}
	}
	return out
}
