// Package hindsight converts a Hindsight bank archive (the zip written by
// "hindsight-admin export-bank") into the JSON Lines format "cortexiq import"
// reads.
//
// World and experience facts become episodes, so CortexIQ consolidates them
// itself. Observations are Hindsight's own consolidation of those facts and are
// left out unless asked for. Entities, causal links, mental models, directives
// and webhooks are not carried over.
package hindsight

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxContent = 10000 // bytes; brain rejects longer content
	maxTags    = 8
	maxTag     = 32
	sourceTag  = "hindsight"
	// Observations are derived beliefs, not established facts.
	observationConfidence = float32(0.7)
)

// Options controls a conversion.
type Options struct {
	Namespace    string  // target namespace for records no route claims
	Observations bool    // also emit observations, as facts
	Routes       []Route // split by tag; the first route that matches wins
}

// Route files every memory that carries Tag under Namespace.
type Route struct {
	Tag       string
	Namespace string
}

// ParseRoute reads "tag=/namespace/path".
func ParseRoute(s string) (Route, error) {
	tag, ns, ok := strings.Cut(s, "=")
	r := Route{Tag: cleanTag(tag), Namespace: strings.TrimSpace(ns)}
	if !ok || r.Tag == "" {
		return r, fmt.Errorf("hindsight: route %q must look like tag=/namespace", s)
	}
	return r, checkNamespace(r.Namespace)
}

var namespacePattern = regexp.MustCompile(`^(/[a-z0-9][a-z0-9_-]{0,63})+$`)

func checkNamespace(ns string) error {
	if !namespacePattern.MatchString(ns) {
		return fmt.Errorf("hindsight: namespace %q must look like /name or /name/sub (lowercase letters, digits, '-', '_')", ns)
	}
	return nil
}

// Stats reports what a conversion did.
type Stats struct {
	Bank                string `json:"bank"`
	Documents           int    `json:"documents"`
	Episodes            int    `json:"episodes"`
	ObservationFacts    int    `json:"observation_facts"`
	ObservationsSkipped int    `json:"observations_skipped"`
	EmptySkipped        int    `json:"empty_skipped"`
	Duplicates          int    `json:"duplicates"`
	SplitMemories       int    `json:"split_memories"`
	TagsChanged         int    `json:"tags_changed"`
	TagsDropped         int    `json:"tags_dropped"`
	Undated             int    `json:"undated"`
	// Namespaces counts the records written to each target.
	Namespaces map[string]int `json:"namespaces"`
}

type fact struct {
	Text          string   `json:"text"`
	FactType      string   `json:"fact_type"`
	EventDate     string   `json:"event_date"`
	OccurredStart string   `json:"occurred_start"`
	MentionedAt   string   `json:"mentioned_at"`
	CreatedAt     string   `json:"created_at"`
	Tags          []string `json:"tags"`
	Sources       []source `json:"sources"` // observations only
}

type source struct {
	DocumentID string `json:"document_id"`
	FactIndex  int    `json:"fact_index"`
}

type document struct {
	ID        string   `json:"id"`
	Tags      []string `json:"tags"`
	CreatedAt string   `json:"created_at"`
	Facts     []fact   `json:"facts"`
}

type record struct {
	Type       string     `json:"type"`
	Namespace  string     `json:"namespace"`
	Content    string     `json:"content"`
	OccurredAt *time.Time `json:"occurred_at,omitempty"`
	CreatedAt  *time.Time `json:"created_at,omitempty"`
	Confidence *float32   `json:"confidence,omitempty"`
	ValidFrom  *time.Time `json:"valid_from,omitempty"`
	Tags       []string   `json:"tags,omitempty"`
}

// Convert reads the archive and writes a header line plus one record per line.
func Convert(z *zip.Reader, w io.Writer, opts Options) (Stats, error) {
	st := Stats{Namespaces: map[string]int{}}
	if err := checkNamespace(opts.Namespace); err != nil {
		return st, err
	}

	var manifest struct {
		SourceBankID string `json:"source_bank_id"`
	}
	if err := readJSON(z, "manifest.json", &manifest); err != nil {
		return st, fmt.Errorf("hindsight: not a bank archive: %w", err)
	}
	st.Bank = manifest.SourceBankID

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(map[string]any{"format": "cortexiq-export", "version": 1, "exported_at": time.Now().UTC()}); err != nil {
		return st, err
	}

	seen := map[string]bool{}
	emit := func(r record) error {
		parts := split(strings.TrimSpace(r.Content))
		if len(parts) == 0 {
			st.EmptySkipped++
			return nil
		}
		if len(parts) > 1 {
			st.SplitMemories++
		}
		for _, part := range parts {
			key := r.Namespace + "\x00" + r.Type + "\x00" + part
			if seen[key] {
				st.Duplicates++
				continue
			}
			seen[key] = true
			r.Content = part
			if err := enc.Encode(r); err != nil {
				return err
			}
			st.Namespaces[r.Namespace]++
			if r.Type == "episode" {
				st.Episodes++
			} else {
				st.ObservationFacts++
			}
		}
		return nil
	}

	var names []string
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "documents/") && strings.HasSuffix(f.Name, ".json") {
			names = append(names, f.Name)
		}
	}
	sort.Strings(names)

	// Tags per fact, so an observation without a routing tag of its own can
	// follow the facts it was built from.
	factTags := map[source][]string{}

	for _, name := range names {
		var doc document
		if err := readJSON(z, name, &doc); err != nil {
			return st, fmt.Errorf("hindsight: %s: %w", name, err)
		}
		st.Documents++
		for i, f := range doc.Facts {
			all := append(append([]string{}, f.Tags...), doc.Tags...)
			factTags[source{doc.ID, i}] = all
			ns, matched := route(opts, all)
			if f.FactType == "observation" {
				st.ObservationsSkipped++ // observations travel in observations.json
				continue
			}
			occurred := firstTime(f.OccurredStart, f.MentionedAt, f.EventDate, doc.CreatedAt)
			if occurred == nil {
				st.Undated++
			}
			err := emit(record{
				Type:       "episode",
				Namespace:  ns,
				Content:    f.Text,
				OccurredAt: occurred,
				CreatedAt:  firstTime(f.CreatedAt, f.MentionedAt, doc.CreatedAt),
				Tags:       tags(&st, matched, all),
			})
			if err != nil {
				return st, err
			}
		}
	}

	var observations []fact
	if has(z, "observations.json") {
		if err := readJSON(z, "observations.json", &observations); err != nil {
			return st, fmt.Errorf("hindsight: observations.json: %w", err)
		}
	}
	for _, o := range observations {
		if !opts.Observations {
			st.ObservationsSkipped++
			continue
		}
		conf := observationConfidence
		ns, matched := route(opts, o.Tags)
		if matched == "" {
			var inherited []string
			for _, s := range o.Sources {
				inherited = append(inherited, factTags[s]...)
			}
			ns, matched = route(opts, inherited)
		}
		err := emit(record{
			Type:       "fact",
			Namespace:  ns,
			Content:    o.Text,
			Confidence: &conf,
			ValidFrom:  firstTime(o.OccurredStart),
			CreatedAt:  firstTime(o.CreatedAt, o.MentionedAt, o.EventDate),
			Tags:       tags(&st, matched, o.Tags),
		})
		if err != nil {
			return st, err
		}
	}
	return st, nil
}

func has(z *zip.Reader, name string) bool {
	for _, f := range z.File {
		if f.Name == name {
			return true
		}
	}
	return false
}

func readJSON(z *zip.Reader, name string, v any) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(v)
}

// firstTime returns the first value that parses as a timestamp.
func firstTime(values ...string) *time.Time {
	for _, v := range values {
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
			if t, err := time.Parse(layout, v); err == nil {
				t = t.UTC()
				return &t
			}
		}
	}
	return nil
}

var tagInvalid = regexp.MustCompile(`[^a-z0-9_:-]+`)

// route picks the namespace for a memory and reports the tag that decided it.
func route(opts Options, tags []string) (namespace, matched string) {
	have := map[string]bool{}
	for _, t := range tags {
		have[cleanTag(t)] = true
	}
	for _, r := range opts.Routes {
		if have[r.Tag] {
			return r.Namespace, r.Tag
		}
	}
	return opts.Namespace, ""
}

func cleanTag(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	clean := strings.Trim(tagInvalid.ReplaceAllString(t, "-"), "-_:")
	if len(clean) > maxTag {
		clean = strings.TrimRight(clean[:maxTag], "-_:")
	}
	return clean
}

// tags turns Hindsight tags into ones CortexIQ accepts. The source tag comes
// first so an import can always be found again, then the tag that routed the
// memory, so it never falls off the end.
func tags(st *Stats, matched string, raws []string) []string {
	out := []string{sourceTag}
	seen := map[string]bool{sourceTag: true}
	if matched != "" && !seen[matched] {
		seen[matched] = true
		out = append(out, matched)
	}
	all := append([]string{}, raws...)
	// Session ids say least about a memory, so they are the first to fall off
	// when there are more tags than fit.
	sort.SliceStable(all, func(i, j int) bool { return !isSession(all[i]) && isSession(all[j]) })
	for _, raw := range all {
		t := strings.ToLower(strings.TrimSpace(raw))
		clean := cleanTag(raw)
		if clean == "" {
			st.TagsDropped++
			continue
		}
		if seen[clean] {
			continue
		}
		if len(out) == maxTags {
			st.TagsDropped++
			continue
		}
		if clean != t {
			st.TagsChanged++
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}

func isSession(tag string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(tag)), "session:")
}

// TagCounts reports how many facts carry each tag, to choose routes by.
func TagCounts(z *zip.Reader) (map[string]int, error) {
	counts := map[string]int{}
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, "documents/") || !strings.HasSuffix(f.Name, ".json") {
			continue
		}
		var doc document
		if err := readJSON(z, f.Name, &doc); err != nil {
			return nil, fmt.Errorf("hindsight: %s: %w", f.Name, err)
		}
		for _, fact := range doc.Facts {
			seen := map[string]bool{}
			for _, raw := range append(append([]string{}, fact.Tags...), doc.Tags...) {
				if t := cleanTag(raw); t != "" && !seen[t] && !isSession(t) {
					seen[t] = true
					counts[t]++
				}
			}
		}
	}
	return counts, nil
}

// split cuts content that is too long for one memory, preferably at a space.
func split(s string) []string {
	var parts []string
	for len(s) > maxContent {
		cut := strings.LastIndexAny(s[:maxContent], " \n")
		if cut < maxContent/2 {
			cut = maxContent
			for !utf8.RuneStart(s[cut]) {
				cut--
			}
		}
		parts = append(parts, strings.TrimSpace(s[:cut]))
		s = strings.TrimSpace(s[cut:])
	}
	if s != "" {
		parts = append(parts, s)
	}
	return parts
}
