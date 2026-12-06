package brain

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// ErrRelationshipNotFound means there is no live relation with that id: it never
// existed, or it was already removed.
var ErrRelationshipNotFound = errors.New("brain: relationship not found")

// DismissRelationship removes one relation from the graph the way consolidation
// does: it sets deleted_at and leaves the row, so the removal can be undone with
// `UPDATE relationships SET deleted_at = NULL WHERE id = ...`. The fact the
// relation came from is not touched; use RetractFact when the fact itself is wrong.
func (b *Brain) DismissRelationship(ctx context.Context, id int64) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	tag, err := b.pool.Exec(ctx,
		`UPDATE relationships SET deleted_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("dismiss relationship: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrRelationshipNotFound
	}
	return nil
}

const (
	defaultCleanupLimit = 100
	maxCleanupLimit     = 500
	// defaultCleanupConfidence is the line below which a relation counts as weak.
	defaultCleanupConfidence = 0.8
)

// CleanupOptions narrows what Cleanup returns.
type CleanupOptions struct {
	// MinConfidence marks relations below it as weak (default 0.8).
	MinConfidence float32
	// Limit caps every list (default 100, max 500). Totals are never capped.
	Limit int
}

// Kinds of duplicate group, from the safest merge to the least safe one.
const (
	// DupCase: the spellings differ only in capitals. The graph already folds these
	// into one entity, but facts and relations still carry every spelling.
	DupCase = "case"
	// DupArticle: one carries a leading "the", as in "the aside element" next to
	// "aside element". Dropping the article loses nothing, and the system writes the
	// name without it, so such a group is decidable like DupCase.
	DupArticle = "article"
	// DupQualifier: the spellings differ in a "(note)" that is a list of examples
	// ("GTM trigger 65 (White Vision, GTM-WS8KZDBH)"). Folding drops that text. A
	// note that names an instance or an address never forms a group at all.
	DupQualifier = "qualifier"
)

// EntityVariant is one spelling of an entity and how often it is used.
type EntityVariant struct {
	Name      string `json:"name"`
	Facts     int    `json:"facts"`
	Relations int    `json:"relations"`
}

// DuplicateGroup is a set of spellings that probably name the same entity.
type DuplicateGroup struct {
	Kind     string          `json:"kind"`
	Variants []EntityVariant `json:"variants"`
	// Keep is the spelling the group should be merged into when that needs no
	// judgement: the form NormalizeEntity writes, which every new fact and
	// relation will carry. It is set for DupCase and DupArticle only. A group that
	// holds a list of examples can still hide two things, so there the choice stays
	// with the reader and Keep is empty.
	Keep      string `json:"keep,omitempty"`
	Facts     int    `json:"facts"`
	Relations int    `json:"relations"`
}

// Island is an entity that facts talk about but no relation mentions.
type Island struct {
	Entity string `json:"entity"`
	Facts  int    `json:"facts"`
}

// WeakRelation is a relation below the confidence line.
type WeakRelation struct {
	ID         int64   `json:"id"`
	From       string  `json:"from"`
	Type       string  `json:"type"`
	To         string  `json:"to"`
	Confidence float32 `json:"confidence"`
	FactID     *int64  `json:"fact_id,omitempty"`
}

// UnmappedType is a relation wording without a normalised type. Spellings that
// only differ in punctuation ("pushed to", "pushed_to") count as one wording.
type UnmappedType struct {
	Type      string   `json:"type"`
	Count     int      `json:"count"`
	Spellings []string `json:"spellings"`
}

// CleanupTotals sizes the whole memory, so the lists can say "100 of 568".
type CleanupTotals struct {
	FactEntities      int     `json:"fact_entities"`
	RelationEntities  int     `json:"relation_entities"`
	Relations         int     `json:"relations"`
	UnmappedRelations int     `json:"unmapped_relations"`
	MinConfidence     float32 `json:"min_confidence"`
}

// Cleanup is the clean-up report returned to the UI. It only reads; nothing in it
// changes data.
type Cleanup struct {
	Duplicates     []DuplicateGroup `json:"duplicates"`
	DuplicateTotal int              `json:"duplicate_total"`
	Islands        []Island         `json:"islands"`
	IslandTotal    int              `json:"island_total"`
	Weak           []WeakRelation   `json:"weak"`
	WeakTotal      int              `json:"weak_total"`
	Unmapped       []UnmappedType   `json:"unmapped"`
	UnmappedTotal  int              `json:"unmapped_total"`
	Totals         CleanupTotals    `json:"totals"`
}

// Cleanup reports where the memory is untidy: entities spelled several ways,
// entities no relation connects, weak relations and relation wordings that were
// never normalised. Namespaces include their descendants.
func (b *Brain) Cleanup(ctx context.Context, namespaceSlugs []string, opts CleanupOptions) (*Cleanup, error) {
	nsIDs, err := b.resolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}
	if opts.MinConfidence <= 0 || opts.MinConfidence > 1 {
		opts.MinConfidence = defaultCleanupConfidence
	}
	if opts.Limit <= 0 {
		opts.Limit = defaultCleanupLimit
	}
	if opts.Limit > maxCleanupLimit {
		opts.Limit = maxCleanupLimit
	}

	factCounts, relCounts, err := b.entitySpellings(ctx, nsIDs)
	if err != nil {
		return nil, err
	}

	c := buildCleanup(factCounts, relCounts, opts.Limit)
	c.Totals.MinConfidence = opts.MinConfidence

	if err := b.pool.QueryRow(ctx,
		`SELECT count(*), count(*) FILTER (WHERE canonical_type IS NULL)
		 FROM relationships WHERE namespace_id = ANY($1) AND deleted_at IS NULL`, nsIDs,
	).Scan(&c.Totals.Relations, &c.Totals.UnmappedRelations); err != nil {
		return nil, fmt.Errorf("cleanup relation totals: %w", err)
	}

	rows, err := b.pool.Query(ctx,
		`SELECT id, btrim(from_entity), relation_type, btrim(to_entity), confidence, source_fact_id, count(*) OVER()
		 FROM relationships
		 WHERE namespace_id = ANY($1) AND deleted_at IS NULL AND confidence < $2
		 ORDER BY confidence, id LIMIT $3`, nsIDs, opts.MinConfidence, opts.Limit)
	if err != nil {
		return nil, fmt.Errorf("cleanup weak relations: %w", err)
	}
	defer rows.Close()
	c.Weak = []WeakRelation{}
	for rows.Next() {
		var w WeakRelation
		if err := rows.Scan(&w.ID, &w.From, &w.Type, &w.To, &w.Confidence, &w.FactID, &c.WeakTotal); err != nil {
			return nil, fmt.Errorf("scan weak relation: %w", err)
		}
		c.Weak = append(c.Weak, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	types, err := b.pool.Query(ctx,
		`SELECT regexp_replace(lower(btrim(relation_type)), '[^[:alnum:]]+', '_', 'g') AS k,
		        count(*), array_agg(DISTINCT btrim(relation_type)), count(*) OVER()
		 FROM relationships
		 WHERE namespace_id = ANY($1) AND deleted_at IS NULL AND canonical_type IS NULL
		 GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT $2`, nsIDs, opts.Limit)
	if err != nil {
		return nil, fmt.Errorf("cleanup unmapped types: %w", err)
	}
	defer types.Close()
	c.Unmapped = []UnmappedType{}
	for types.Next() {
		var u UnmappedType
		if err := types.Scan(&u.Type, &u.Count, &u.Spellings, &c.UnmappedTotal); err != nil {
			return nil, fmt.Errorf("scan unmapped type: %w", err)
		}
		sort.Strings(u.Spellings)
		c.Unmapped = append(c.Unmapped, u)
	}
	return c, types.Err()
}

// entitySpellings reads every entity spelling in the namespaces and how often it is
// used, in facts and in relations.
func (b *Brain) entitySpellings(ctx context.Context, nsIDs []int64) (factCounts, relCounts map[string]int, err error) {
	factCounts, err = b.entityCounts(ctx,
		`SELECT btrim(entity), count(*) FROM facts
		 WHERE namespace_id = ANY($1) AND deleted_at IS NULL AND btrim(coalesce(entity, '')) <> ''
		 GROUP BY 1`, nsIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("cleanup fact entities: %w", err)
	}
	relCounts, err = b.entityCounts(ctx,
		`SELECT e, count(*) FROM (
		   SELECT btrim(from_entity) AS e FROM relationships WHERE namespace_id = ANY($1) AND deleted_at IS NULL
		   UNION ALL
		   SELECT btrim(to_entity) FROM relationships WHERE namespace_id = ANY($1) AND deleted_at IS NULL
		 ) x WHERE e <> '' GROUP BY e`, nsIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("cleanup relation entities: %w", err)
	}
	return factCounts, relCounts, nil
}

// entityCounts runs a query that returns (name, count) rows.
func (b *Brain) entityCounts(ctx context.Context, query string, nsIDs []int64) (map[string]int, error) {
	rows, err := b.pool.Query(ctx, query, nsIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var n int
		if err := rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		out[name] = n
	}
	return out, rows.Err()
}

// buildDuplicates is the pure part of the duplicate report: every group of spellings
// that may be one entity, the biggest first, uncapped. Cleanup cuts the list to what
// the screen shows; the background sweep takes it whole, so a pass never goes blind
// to a group that sits past the first hundred.
func buildDuplicates(factCounts, relCounts map[string]int) []DuplicateGroup {
	// Group every spelling, from facts or relations, under one key.
	type spelling struct{ facts, rels int }
	all := map[string]*spelling{}
	for n, v := range factCounts {
		s := all[n]
		if s == nil {
			s = &spelling{}
			all[n] = s
		}
		s.facts = v
	}
	for n, v := range relCounts {
		s := all[n]
		if s == nil {
			s = &spelling{}
			all[n] = s
		}
		s.rels = v
	}
	// Two spellings are candidates for the same thing when they differ only in
	// capitals, a leading "the", or a note that does not say which thing is meant:
	// "hermes agent (pc)" and "hermes agent (vps)" are two machines. They are
	// grouped by that base and by that note, so the bare spellings and each noted
	// set still fold among themselves — "Hermes" and "hermes" stay a case-only
	// duplicate of their own.
	groups := map[string]map[string][]string{}
	gs := []DuplicateGroup{}
	for n := range all {
		// A spelling that names a path is a literal string to code and configuration:
		// "sessions/" and "sessions" are not one thing that got typed two ways, and
		// merging them would rewrite a path in the facts. Capitals included, nothing
		// about them is ours to decide, so they are never part of a group.
		if isPathLike(n) {
			continue
		}
		k, note := groupKey(n), survivingNote(n)
		if k == "" {
			continue
		}
		if groups[k] == nil {
			groups[k] = map[string][]string{}
		}
		groups[k][note] = append(groups[k][note], n)
	}

	for _, byNote := range groups {
		// A note says which thing is meant: "Varnish (white-vision.nl server)" is
		// that server, not every Varnish on the machine. So it splits the group the
		// way a path does — the bare spellings fold among themselves and each noted
		// set folds only among itself. Joining a note to the bare name would offer a
		// merge that erases the clarification, and spelling cannot tell two instances
		// apart. An address in a note ("(white-vision.nl)", "(src/kairos/worker.js)")
		// is no different: the text tells the reader which machine or which file, so
		// survivingNote keeps it out of the fold too. Only a list of examples shares
		// the bucket with the bare name and stays a question.
		sets := make([][]string, 0, len(byNote))
		for _, names := range byNote {
			sets = append(sets, names)
		}
		for _, names := range sets {
			if len(names) < 2 {
				continue
			}
			g := DuplicateGroup{Kind: duplicateKind(names)}
			if g.Kind == DupCase || g.Kind == DupArticle {
				// Nothing to weigh: capitals and a leading "the" are the same name under
				// the rule the system writes names with, so the merge target follows from
				// the group. A note stays a question, because it can name a second thing.
				g.Keep = canonicalSpelling(names)
			}
			for _, n := range names {
				s := all[n]
				g.Variants = append(g.Variants, EntityVariant{Name: n, Facts: s.facts, Relations: s.rels})
				g.Facts += s.facts
				g.Relations += s.rels
			}
			sort.Slice(g.Variants, func(i, j int) bool {
				a, b := g.Variants[i], g.Variants[j]
				if a.Facts+a.Relations != b.Facts+b.Relations {
					return a.Facts+a.Relations > b.Facts+b.Relations
				}
				return a.Name < b.Name
			})
			gs = append(gs, g)
		}
	}
	sort.Slice(gs, func(i, j int) bool {
		a, b := gs[i], gs[j]
		if a.Facts+a.Relations != b.Facts+b.Relations {
			return a.Facts+a.Relations > b.Facts+b.Relations
		}
		return a.Variants[0].Name < b.Variants[0].Name
	})
	return gs
}

// buildCleanup is the rest of the pure part: the duplicate groups as the screen shows
// them, and the islands.
func buildCleanup(factCounts, relCounts map[string]int, limit int) *Cleanup {
	c := &Cleanup{Islands: []Island{}, Weak: []WeakRelation{}, Unmapped: []UnmappedType{}}
	c.Duplicates = buildDuplicates(factCounts, relCounts)
	c.DuplicateTotal = len(c.Duplicates)
	if len(c.Duplicates) > limit {
		c.Duplicates = c.Duplicates[:limit]
	}

	// An island is an entity with facts that no relation mentions. "Mentions" means
	// the same entity under the rule the system itself writes relations with: a fact
	// about "Hermes agent" and a relation about "hermes" are one entity, because
	// NormalizeEntity folds both to "hermes". Comparing raw spellings would call it
	// an island once the relations are normalised and the facts are not.
	inRelation := map[string]bool{}
	for n := range relCounts {
		inRelation[identityKey(n)] = true
	}
	byKey := map[string]*Island{}
	for n, v := range factCounts {
		k := identityKey(n)
		if inRelation[k] {
			continue
		}
		is := byKey[k]
		if is == nil {
			byKey[k] = &Island{Entity: n, Facts: v}
			continue
		}
		// Several spellings of one island: add them up, name it after the busiest.
		if v > is.Facts || (v == is.Facts && n < is.Entity) {
			is.Entity = n
		}
		is.Facts += v
	}
	for _, is := range byKey {
		c.Islands = append(c.Islands, *is)
	}
	sort.Slice(c.Islands, func(i, j int) bool {
		if c.Islands[i].Facts != c.Islands[j].Facts {
			return c.Islands[i].Facts > c.Islands[j].Facts
		}
		return c.Islands[i].Entity < c.Islands[j].Entity
	})
	c.IslandTotal = len(c.Islands)
	if len(c.Islands) > limit {
		c.Islands = c.Islands[:limit]
	}

	factKeys, relKeys := map[string]bool{}, map[string]bool{}
	for n := range factCounts {
		factKeys[entityKey(n)] = true
	}
	for n := range relCounts {
		relKeys[entityKey(n)] = true
	}
	c.Totals.FactEntities, c.Totals.RelationEntities = len(factKeys), len(relKeys)
	return c
}

// identityKey is the entity a name stands for under the system's own rule
// (NormalizeEntity). A name that rule rejects as a description keeps its folded
// spelling, so it is still compared with itself.
func identityKey(name string) string {
	if canonical, ok := NormalizeEntity(name); ok {
		return canonical
	}
	return entityKey(name)
}

// isPathLike reports whether a spelling names a path or a file rather than a thing.
// A slash, a backslash or a trailing separator is what a path is made of, and a path
// is copied into code and configuration verbatim, so it is nobody's duplicate. The
// trailing note is ignored: a note may hold a path without the name being one.
func isPathLike(name string) bool {
	return strings.ContainsAny(stripNote(entityKey(name)), "/\\")
}

// groupKey is what makes two spellings candidates for the same entity: capitals, a
// doubled space, a leading "the" and a trailing "(note)" are set aside. Every
// separator stays, because a separator carries meaning: "Google Ads" is the product
// and "google-ads" the name of a package or an MCP server, "negative_prompt" is not
// "negative prompt", and ".gitignore" is not "gitignore". The write path keeps those
// apart too, so a difference it preserves is not a typo this tab may fold away.
func groupKey(s string) string {
	return stripQualifier(entityKey(s))
}

// duplicateKind says how far apart the spellings of a group are. A differing note
// outranks an article: two names in one group only differ in their note when that note
// is a list of examples, and folding one drops the list. A "the" in front is only the
// same name with a word on it. Two spellings that carry the same note are as decidable
// as two that carry none — "Hermes (Strato-VPS)" and its lower-case twin are one name
// written two ways.
func duplicateKind(names []string) string {
	notes := map[string]bool{}
	article := false
	for _, n := range names {
		k := entityKey(n)
		note := ""
		if got, ok := noteOf(k); ok {
			note = got
		}
		notes[note] = true
		if stripArticle(k) != k {
			article = true
		}
	}
	switch {
	case len(notes) > 1:
		return DupQualifier
	case article:
		return DupArticle
	default:
		return DupCase
	}
}

// stripQualifier drops a trailing "(note)" and a leading "the " from a folded name.
// A note has a space before it; a parenthesis glued to the word belongs to a call or
// a signature ("hide()", "postChatCompletion(...)") and is part of the name.
func stripQualifier(k string) string {
	if i := strings.LastIndex(k, " ("); i > 0 && strings.HasSuffix(k, ")") {
		k = strings.TrimSpace(k[:i])
	}
	return stripArticle(k)
}

// stripNote drops a trailing "(note)", which may name a second thing.
func stripNote(k string) string {
	if i := strings.LastIndex(k, "("); i > 0 && strings.HasSuffix(k, ")") {
		k = strings.TrimSpace(k[:i])
	}
	return k
}

// survivingNote is the note in a name that a merge must not drop — or "" when the note
// is only a list of examples. Anything else in brackets is either which thing is meant
// ("Hermes (PC)") or an address ("Varnish (white-vision.nl)",
// "worker (gaia-api/src/kairos/worker.js)"). Both are part of the identity here: the
// text is what tells two rows apart, or what the reader needs to find the thing again,
// and a fold that erases it cannot be taken back. So an addressed or describing note
// never joins the bare spelling, and only a list of examples still asks.
func survivingNote(name string) string {
	note, ok := noteOf(entityKey(name))
	if !ok || noteIsExampleList(note) {
		return ""
	}
	return note
}

// noteIsExampleList reports whether a note is a list of examples and nothing else:
// "slash-commands (mn-ask, mn-search, mn-stats)". The comma is what makes it a list; an
// address anywhere in it ("(White Vision, white-vision.nl, GTM-WS8KZDBH v33)") makes it
// a source or a machine instead, and that text is not ours to drop.
func noteIsExampleList(note string) bool {
	return strings.Contains(note, ",") && !strings.ContainsAny(note, `./\`)
}

// noteOf returns the text of a trailing "(note)". It is read from the folded spelling
// so that "(PC)" and "(pc)" count as the same note.
func noteOf(k string) (string, bool) {
	if !strings.HasSuffix(k, ")") {
		return "", false
	}
	i := strings.LastIndex(k, " (")
	if i <= 0 {
		return "", false
	}
	return strings.TrimSpace(k[i+2 : len(k)-1]), true
}

// stripArticle drops a leading "the ", which never changes what a name means.
func stripArticle(k string) string {
	return strings.TrimPrefix(k, "the ")
}

// plainSpelling is a spelling with only the capitals, the punctuation around it and a
// leading noise word taken off. It is what a reader would still call the same name.
// NormalizeEntity goes further and also trims words that say how something is set up
// or where it sits, which is right at write time but wrong as a merge target for a
// group that still spells those words out.
func plainSpelling(name string) string {
	s := strings.Trim(entityKey(name), " \t.,;:!?'\"`")
	for {
		before := s
		for _, prefix := range entityLeadingNoise {
			if strings.HasPrefix(s, prefix) {
				s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
				break
			}
		}
		if s == before {
			break
		}
	}
	return strings.Trim(s, " \t.,;:!?'\"`")
}

// canonicalSpelling is the spelling the system writes for this group, or "" when
// saying so would take a judgement. The answer has to be a spelling the group already
// carries once capitals and a leading "the" are off: when NormalizeEntity would trim
// real words ("Hermes agent config" becomes "hermes"), a merge to its answer welds the
// group onto a different entity, and when the spellings differ by punctuation as well
// there is no free choice. Both stay with the reader.
func canonicalSpelling(names []string) string {
	plain := make(map[string]bool, len(names))
	for _, n := range names {
		plain[plainSpelling(n)] = true
	}
	if len(plain) != 1 {
		return ""
	}
	var only string
	for p := range plain {
		only = p
	}
	if c, ok := NormalizeEntity(only); ok && c == only {
		return only
	}
	return ""
}
