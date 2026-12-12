package capture

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSlugAndAllowed(t *testing.T) {
	for in, want := range map[string]string{
		`K:\Projects\CortexIQ`:   "cortexiq",
		"/home/bo/My Project.v2": "my-project-v2",
		"K:/Projects/cortexiq/":  "cortexiq",
		"":                       "overig",
		"/":                      "overig",
		"/x/.hidden":             "hidden",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
	cfg := Config{Allow: []string{"K:/Projects/"}, Exclude: []string{"white-vision"}}
	for cwd, want := range map[string]bool{
		`K:\Projects\cortexiq`:          true,
		`k:\projects\cortexiq\internal`: true,
		`K:\Projects\white-vision\app`:  false,
		`C:\Elders`:                     false,
	} {
		if got := Allowed(cwd, cfg); got != want {
			t.Errorf("Allowed(%q) = %v, want %v", cwd, got, want)
		}
	}
	if Allowed("K:/Projects/x", Config{}) {
		t.Error("an empty allow list must allow nothing")
	}
}

func TestChunkRespectsBytesAndRunes(t *testing.T) {
	text := strings.Repeat("een regel met één é en een ë\n", 800) // ~25 KB, multi-byte
	parts := chunk(text, 3000)
	if len(parts) < 8 {
		t.Fatalf("got %d parts", len(parts))
	}
	var rebuilt []string
	for _, p := range parts {
		if len(p) > 3000 {
			t.Errorf("part of %d bytes exceeds 3000", len(p))
		}
		if !utf8.ValidString(p) {
			t.Error("a part splits a character")
		}
		rebuilt = append(rebuilt, p)
	}
	if strings.Count(strings.Join(rebuilt, "\n"), "regel") != 800 {
		t.Error("text was lost in chunking")
	}
	if got := chunk("kort", 3000); len(got) != 1 || got[0] != "kort" {
		t.Errorf("short text = %v", got)
	}
}

func TestBuildEpisodes(t *testing.T) {
	cfg := Config{Since: "2026-12-12T00:00:00Z", SkipTerms: []string{"Vertrouwelijk"}}
	turns := []Turn{
		{ID: "old", At: "2026-12-01T10:00:00Z", User: "oud", Answer: []string{"a"}},
		{ID: "noanswer", At: "2026-12-12T10:00:00Z", User: "vraag"},
		{ID: "skip", At: "2026-12-12T10:01:00Z", User: "dit is vertrouwelijk", Answer: []string{"ja"}},
		{ID: "ok", At: "2026-12-12T10:02:00Z", User: "mail bo@voorbeeld.nl", Answer: []string{"goed", "tot dan"}},
	}
	eps := BuildEpisodes(turns, "sess1", `K:\Projects\CortexIQ`, cfg)
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1: %+v", len(eps), eps)
	}
	e := eps[0]
	checks := map[string]bool{
		"namespace":  e.Namespace == "/archief/claude-code/cortexiq",
		"key":        e.ExternalKey == "cc:sess1:ok:0",
		"refs":       len(e.ExternalRefs) == 1 && e.ExternalRefs[0] == "session:sess1",
		"tags":       strings.Join(e.Tags, ",") == "sessie,claude-code",
		"supersedes": e.Supersedes && e.Importance == 0.3,
		"header":     strings.HasPrefix(e.Content, "Claude Code, project cortexiq, 2026-12-12\n\n"),
		"redacted":   strings.Contains(e.Content, "[E-MAIL]") && !strings.Contains(e.Content, "voorbeeld.nl"),
		"answers":    strings.Contains(e.Content, "Assistent: goed\n\ntot dan"),
		"occurred":   e.OccurredAt == "2026-12-12T10:02:00Z",
	}
	for name, ok := range checks {
		if !ok {
			t.Errorf("%s wrong: %+v", name, e)
		}
	}
	if e.Hash() != BuildEpisodes(turns, "sess1", `K:\Projects\CortexIQ`, cfg)[0].Hash() {
		t.Error("hash is not stable")
	}
}

func TestBuildEpisodesSplitsLongTurns(t *testing.T) {
	long := strings.Repeat("regel van een lang antwoord\n", 900) // ~25 KB
	eps := BuildEpisodes([]Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: "vraag", Answer: []string{long}}}, "s", "/p/x", Config{})
	if len(eps) < 3 {
		t.Fatalf("got %d parts", len(eps))
	}
	for i, e := range eps {
		if len(e.Content) > 10000 {
			t.Errorf("part %d is %d bytes, the server refuses more than 10000", i, len(e.Content))
		}
		if !strings.Contains(e.Content, "(deel ") || e.ExternalKey != "cc:s:t:"+string(rune('0'+i)) {
			t.Errorf("part %d: key %q label missing?", i, e.ExternalKey)
		}
	}
}
