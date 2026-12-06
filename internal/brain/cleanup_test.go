package brain

import (
	"errors"
	"strconv"
	"strings"
	"testing"
)

// A merge may fold spellings that say where a name was read, but never one that says
// which instance is meant: that note is the only thing telling two Varnishes apart.
func TestMergeCrossNoteKeepsTheInstanceApart(t *testing.T) {
	refused := [][2]string{
		{"Varnish", "Varnish (white-vision.nl server)"},
		{"Varnish (white-vision.nl server)", "Varnish"},
		{"Varnish", "Varnish (white-vision.nl)"},
		{"varnish cache", "Varnish cache (white-vision.nl)"},
		{"Hermes (PC)", "Hermes (VPS)"},
		{"Hermes", "Hermes (hermes/desktop)"},
		{"Foundation", "Foundation (Gaia)"},
		{"computeSafeWatermark", "computeSafeWatermark (gaia-api/src/kairos/worker.js)"},
		{"integration tests", "integration tests (external_test.go)"},
	}
	for _, pair := range refused {
		err := mergeCrossNote(pair[0], pair[1])
		if !errors.Is(err, ErrMergeNote) {
			t.Errorf("mergeCrossNote(%q, %q) = %v, want ErrMergeNote", pair[0], pair[1], err)
		}
	}
	allowed := [][2]string{
		{"Varnish", "varnish"},
		{"Varnish (white-vision.nl server)", "varnish (white-vision.nl server)"},
		{"computeSafeWatermark", "computesafewatermark (vectorize, gaia)"},
	}
	for _, pair := range allowed {
		if err := mergeCrossNote(pair[0], pair[1]); err != nil {
			t.Errorf("mergeCrossNote(%q, %q) = %v, want nil", pair[0], pair[1], err)
		}
	}
}

func TestGroupKey(t *testing.T) {
	same := [][]string{
		{"CortexIQ", "cortexiq", " cortexIQ "},
		{"Hermes agent", "Hermes Agent", "The Hermes agent", "Hermes agent (hermes/desktop)"},
	}
	for _, names := range same {
		want := groupKey(names[0])
		for _, n := range names[1:] {
			if got := groupKey(n); got != want {
				t.Errorf("groupKey(%q) = %q, want %q (same as %q)", n, got, want, names[0])
			}
		}
	}
	// A separator is part of the name, so these never become one entity.
	apart := [][2]string{
		{"Google Ads", "google-ads"},
		{"negative prompt", "negative_prompt"},
		{"cortexiq log", "cortexiq-log"},
		{".gitignore", "gitignore"},
		{"sessions", "sessions/"},
	}
	for _, pair := range apart {
		if groupKey(pair[0]) == groupKey(pair[1]) {
			t.Errorf("groupKey(%q) and groupKey(%q) must differ", pair[0], pair[1])
		}
	}
	// Different things must not collapse together.
	if groupKey("Bo") == groupKey("Bojan") {
		t.Error("Bo and Bojan are aliases that spelling cannot tell, they must stay apart")
	}
	if groupKey("Hermes") == groupKey("Hermes agent") {
		t.Error("Hermes and Hermes agent are different names")
	}
	// Symbols that change the meaning of a name must keep names apart.
	if groupKey("C++") == groupKey("C#") || groupKey("C++") == groupKey("C") || groupKey("C#") == groupKey("C") {
		t.Errorf("C, C++ and C# are different things: %q %q %q", groupKey("C"), groupKey("C++"), groupKey("C#"))
	}
}

func TestDuplicateKind(t *testing.T) {
	tests := []struct {
		names []string
		want  string
	}{
		{[]string{"CortexIQ", "cortexiq", "cortexIQ"}, DupCase},
		{[]string{"Foundation", "Foundation (Gaia)"}, DupQualifier},
		{[]string{"Hermes agent", "The Hermes agent"}, DupArticle},
		// A note anywhere in the group makes it the less safe kind, even when a
		// leading "the" is the only other difference.
		{[]string{"Hermes agent", "hermes-agent", "Hermes agent (hermes/desktop)"}, DupQualifier},
		{[]string{"Foundation", "The Foundation", "Foundation (Gaia)"}, DupQualifier},
	}
	for _, tt := range tests {
		if got := duplicateKind(tt.names); got != tt.want {
			t.Errorf("duplicateKind(%v) = %q, want %q", tt.names, got, tt.want)
		}
	}
}

func TestBuildCleanupDuplicatesCountAcrossFactsAndRelations(t *testing.T) {
	c := buildCleanup(
		map[string]int{"CortexIQ": 400, "cortexiq": 5, "Gaia": 10},
		map[string]int{"CortexIQ": 283, "cortexIQ": 2, "Gaia": 3},
		100)

	if c.DuplicateTotal != 1 || len(c.Duplicates) != 1 {
		t.Fatalf("only CortexIQ is spelled several ways: %+v", c.Duplicates)
	}
	g := c.Duplicates[0]
	if g.Kind != DupCase || g.Facts != 405 || g.Relations != 285 || len(g.Variants) != 3 {
		t.Errorf("group should add up both sources over three spellings: %+v", g)
	}
	if g.Variants[0].Name != "CortexIQ" || g.Variants[0].Facts != 400 || g.Variants[0].Relations != 283 {
		t.Errorf("busiest spelling first, with both counts: %+v", g.Variants[0])
	}
	if g.Keep != "cortexiq" {
		t.Errorf("a case-only group carries the spelling the system writes, got %q", g.Keep)
	}
}

// A group that differs by more than capitals or a leading "the" drops text from a
// name, so it must not carry a spelling to merge into: that choice stays with the
// reader.
func TestBuildCleanupKeepOnlyForDecidableGroups(t *testing.T) {
	// The only note this tab still asks about is a list of examples, so the fixture
	// stays a list: an address there would not form a group at all.
	c := buildCleanup(
		map[string]int{
			"Monitor": 3, "monitor": 2,
			"aside element": 4, "the aside element": 1,
			"computeSafeWatermark":                   2,
			"computeSafeWatermark (vectorize, gaia)": 1,
		},
		map[string]int{},
		100)

	byKind := map[string]DuplicateGroup{}
	for _, g := range c.Duplicates {
		byKind[g.Kind] = g
	}
	if got := byKind[DupCase].Keep; got != "monitor" {
		t.Errorf("case group should carry %q, got %q", "monitor", got)
	}
	if got := byKind[DupArticle].Keep; got != "aside element" {
		t.Errorf("article group should carry %q, got %q", "aside element", got)
	}
	if byKind[DupQualifier].Kind != DupQualifier {
		t.Fatalf("the example list should still be a question: %+v", c.Duplicates)
	}
	if got := byKind[DupQualifier].Keep; got != "" {
		t.Errorf("a group that folds an example list away must leave the choice open, got keep %q", got)
	}
}

// A separator is part of a name, not a typo: "Google Ads" is the product and
// "google-ads" the name of a package or an MCP server, and both must keep existing.
// The write path keeps them apart too, so the tab suggests nothing.
func TestBuildCleanupSeparatorsArePartOfTheName(t *testing.T) {
	c := buildCleanup(
		map[string]int{"Google Ads": 3, "google-ads": 0, "negative prompt": 4, "negative_prompt": 2},
		map[string]int{"Google Ads": 15, "google-ads": 1},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("a space and a hyphen are two different names: %+v", c.Duplicates)
	}
}

// Two different notes on one base name name two things, and the bare spelling between
// them is neither: the Hermes agent on the PC and the one on the VPS are not
// duplicates, so there is nothing to merge and nothing to ask.
func TestBuildCleanupNotesThatNameTwoThingsAreNotAGroup(t *testing.T) {
	c := buildCleanup(
		map[string]int{"Hermes agent": 406, "Hermes agent (PC)": 2, "Hermes agent (VPS)": 2},
		map[string]int{},
		100)
	if c.DuplicateTotal != 0 || len(c.Duplicates) != 0 {
		t.Fatalf("two different notes are not a duplicate group: %+v", c.Duplicates)
	}

	c = buildCleanup(
		map[string]int{"Foundation": 2, "Foundation (Gaia)": 1, "Foundation (PC)": 1},
		map[string]int{},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("Gaia and PC are two things, so the bare name is ambiguous: %+v", c.Duplicates)
	}

	// A note says which instance is meant, so it never joins the bare name: merging
	// "Varnish (white-vision.nl server)" into "Varnish" would erase the clarification.
	// The bare spellings still fold with each other, and the noted ones with the same
	// note.
	c = buildCleanup(
		map[string]int{"varnish": 0, "Varnish": 2, "Varnish (white-vision.nl server)": 1},
		map[string]int{"varnish": 10, "Varnish": 2},
		100)
	if c.DuplicateTotal != 1 || c.Duplicates[0].Kind != DupCase || len(c.Duplicates[0].Variants) != 2 {
		t.Fatalf("the bare pair folds, the noted spelling stays out: %+v", c.Duplicates)
	}
	for _, v := range c.Duplicates[0].Variants {
		if strings.Contains(v.Name, "(") {
			t.Fatalf("a note that names an instance must not be in the group: %+v", c.Duplicates[0])
		}
	}

	// The same note in another case is one note, not two, so those spellings fold
	// among themselves while the bare name stays apart.
	c = buildCleanup(
		map[string]int{"Foundation": 2, "Foundation (PC)": 1, "foundation (pc)": 1},
		map[string]int{},
		100)
	if c.DuplicateTotal != 1 || c.Duplicates[0].Kind != DupCase || len(c.Duplicates[0].Variants) != 2 {
		t.Fatalf("(PC) and (pc) are one note: %+v", c.Duplicates)
	}
}

// Two notes that each name a thing do not hide the spellings inside them: "Hermes" and
// "hermes" are still one name under the rule the system writes names with, and so are
// the two spellings of the VPS instance. Only the unfixable question between the notes
// is left alone.
func TestBuildCleanupNotesFoldAmongThemselves(t *testing.T) {
	c := buildCleanup(
		map[string]int{
			"Hermes": 9, "hermes": 8,
			"Hermes (Strato-VPS)": 5, "hermes (Strato-VPS)": 4,
			"Hermes (root instance on Strato VPS)": 3,
		},
		map[string]int{},
		100)
	if c.DuplicateTotal != 2 {
		t.Fatalf("want the bare pair and the VPS pair, got %+v", c.Duplicates)
	}
	for _, g := range c.Duplicates {
		if g.Kind != DupCase || g.Keep == "" {
			t.Fatalf("a capitals-only difference is decided, not asked: %+v", g)
		}
	}

	// A note that lists examples says nothing about which thing is meant, so it does
	// not split the name: these two are one entity to weigh.
	c = buildCleanup(
		map[string]int{
			"GTM trigger 65 (White Vision, GTM-WS8KZDBH)":     2,
			"GTM trigger 65 (White Vision, GTM-WS8KZDBH v33)": 1,
		},
		map[string]int{},
		100)
	if c.DuplicateTotal != 1 || c.Duplicates[0].Kind != DupQualifier {
		t.Fatalf("a list of examples is not a distinguishing note: %+v", c.Duplicates)
	}

	// An address anywhere in the note makes it a source or a machine, not an
	// example list, so nothing is folded across it.
	c = buildCleanup(
		map[string]int{
			"GTM trigger 65 (White Vision, GTM-WS8KZDBH)":                      2,
			"GTM trigger 65 (White Vision, white-vision.nl, GTM-WS8KZDBH v33)": 1,
		},
		map[string]int{},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("a domain in the note keeps the spellings apart: %+v", c.Duplicates)
	}
}

// A path is copied into code and configuration verbatim, so a trailing separator or a
// leading slash is not a typo to fold away: "sessions/" and "sessions" are two things
// that must both keep existing.
func TestBuildCleanupPathsAreLiteral(t *testing.T) {
	c := buildCleanup(
		map[string]int{"sessions": 0, "sessions/": 0},
		map[string]int{"sessions": 14, "sessions/": 2},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("a path is not a duplicate: %+v", c.Duplicates)
	}

	c = buildCleanup(
		map[string]int{"hermes/default": 1},
		map[string]int{"/hermes/default": 2, "hermes/default": 1, "/home/hermes/apps": 2, "/home/hermes/apps/": 3},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("a slash is part of the name: %+v", c.Duplicates)
	}

	// A dash between words is part of the name, not a typo: "cortexiq log" is a
	// command and "cortexiq-log" a file, and both must keep existing.
	c = buildCleanup(
		map[string]int{"cortexiq log": 2, "cortexiq-log": 1},
		map[string]int{},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("a dash between words is not a duplicate: %+v", c.Duplicates)
	}

	// A path inside the note is an address, so the noted spelling names its own
	// thing and is never offered as a fold of the bare name.
	c = buildCleanup(
		map[string]int{"computeSafeWatermark": 3, "computeSafeWatermark (gaia-api/src/kairos/worker.js)": 1},
		map[string]int{},
		100)
	if c.DuplicateTotal != 0 {
		t.Fatalf("a path in the note keeps the spelling out of the fold: %+v", c.Duplicates)
	}
}

// The keep must be a spelling the group already carries. NormalizeEntity trims words
// such as "config" and "server", so its answer can be shorter than every spelling in
// the group — merging there would weld the group onto a different entity.
func TestCanonicalSpellingNeverTrimsWords(t *testing.T) {
	cases := []struct {
		names []string
		want  string
	}{
		{[]string{"Monitor", "monitor", "MONITOR"}, "monitor"},
		{[]string{"aside element", "the aside element"}, "aside element"},
		{[]string{"The Chronicle-Gaia plugin", "chronicle-gaia plugin"}, "chronicle-gaia plugin"},
		// NormalizeEntity turns both into "hermes", which is nobody's spelling here.
		{[]string{"Hermes agent config", "Hermes Agent config", "the Hermes agent config"}, ""},
		{[]string{"The Hermes agent analytics server", "Hermes agent analytics server"}, ""},
		// A punctuation difference is a judgement even when one spelling is an article.
		{[]string{"read endpoint", "read-endpoint", "the read endpoint"}, ""},
		{[]string{"GTM-server", "GTM server", "the GTM server"}, ""},
	}
	for _, c := range cases {
		if got := canonicalSpelling(c.names); got != c.want {
			t.Errorf("canonicalSpelling(%q) = %q, want %q", c.names, got, c.want)
		}
		// The answer may not depend on the order the spellings arrive in.
		shuffled := append([]string{c.names[len(c.names)-1]}, c.names[:len(c.names)-1]...)
		if got := canonicalSpelling(shuffled); got != c.want {
			t.Errorf("canonicalSpelling(%q) = %q, want %q (order dependent)", shuffled, got, c.want)
		}
	}
}

func TestBuildCleanupIslands(t *testing.T) {
	c := buildCleanup(
		map[string]int{"Chronicle-db": 6, "pc-monitor": 6, "Gaia": 10, "oc-mnemoria-v2": 2, "OC-Mnemoria-v2": 3},
		map[string]int{"gaia": 4}, // Gaia is related, only spelled with other capitals
		100)

	if c.IslandTotal != 3 {
		t.Fatalf("want Chronicle-db, pc-monitor and oc-mnemoria-v2, got %+v", c.Islands)
	}
	for _, is := range c.Islands {
		if is.Entity == "Gaia" {
			t.Errorf("Gaia is in a relation (capitals are ignored there too), not an island: %+v", is)
		}
	}
	// Two spellings of one island are one island, summed and named after the busier.
	var merged *Island
	for i := range c.Islands {
		if entityKey(c.Islands[i].Entity) == "oc-mnemoria-v2" {
			merged = &c.Islands[i]
		}
	}
	if merged == nil || merged.Facts != 5 || merged.Entity != "OC-Mnemoria-v2" {
		t.Errorf("spellings of one island should be summed: %+v", merged)
	}
	if c.Islands[0].Facts < c.Islands[len(c.Islands)-1].Facts {
		t.Errorf("busiest island first: %+v", c.Islands)
	}
}

// Relations are stored in the system's normal form, facts are not. A fact about
// "Hermes agent" and a relation about "hermes" are one entity, not an island.
func TestBuildCleanupIslandsUseTheSystemsOwnNormalisation(t *testing.T) {
	c := buildCleanup(
		map[string]int{
			"Hermes agent":                      317, // normalises to "hermes"
			"The Hermes agent (hermes/default)": 5,   // also "hermes"
			"Hindsight MCP setup":               3,   // normalises to "hindsight"
			"Chronicle-db":                      6,   // related to nothing
		},
		map[string]int{"hermes": 54, "hindsight": 142},
		100)

	if c.IslandTotal != 1 || c.Islands[0].Entity != "Chronicle-db" {
		t.Errorf("only Chronicle-db is unrelated, got %+v", c.Islands)
	}
}

func TestBuildCleanupLimitsListsButNotTotals(t *testing.T) {
	facts := map[string]int{}
	for i := 0; i < 30; i++ {
		facts[string(rune('a'+i%26))+string(rune('a'+i/26))+"x"] = 1 + i
	}
	c := buildCleanup(facts, map[string]int{}, 10)
	if c.IslandTotal != 30 || len(c.Islands) != 10 {
		t.Errorf("total must stay 30 while the list is cut to 10: total %d, shown %d", c.IslandTotal, len(c.Islands))
	}
	if c.Totals.FactEntities != 30 || c.Totals.RelationEntities != 0 {
		t.Errorf("totals count distinct entities per source: %+v", c.Totals)
	}
}

func TestBuildCleanupEmpty(t *testing.T) {
	c := buildCleanup(nil, nil, 100)
	if c.Duplicates == nil || c.Islands == nil || c.Weak == nil || c.Unmapped == nil {
		t.Error("lists must be empty arrays, not null, so the UI can map over them")
	}
	if c.DuplicateTotal != 0 || c.IslandTotal != 0 {
		t.Errorf("nothing to clean up: %+v", c)
	}
}

// The sweep reads the duplicate groups whole. The hundred is a rule for the screen,
// and a pass that stopped where the screen stops would keep meeting the same hundred
// groups while everything behind them waited.
func TestBuildDuplicatesIsNotCappedLikeTheScreen(t *testing.T) {
	facts := map[string]int{}
	for i := 0; i < 150; i++ {
		facts["tool "+strconv.Itoa(i)] = 1
		facts["Tool "+strconv.Itoa(i)] = 1
	}
	if got := len(buildDuplicates(facts, map[string]int{})); got != 150 {
		t.Errorf("the sweep works on every group: got %d of 150", got)
	}
	c := buildCleanup(facts, map[string]int{}, defaultCleanupLimit)
	if len(c.Duplicates) != defaultCleanupLimit || c.DuplicateTotal != 150 {
		t.Errorf("the screen shows %d of %d, want 100 of 150", len(c.Duplicates), c.DuplicateTotal)
	}
}
