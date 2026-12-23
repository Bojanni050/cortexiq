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
	if Allowed("/home/user/app-secrets", Config{Allow: []string{"/home/user/app"}}) {
		t.Error("prefix without trailing separator must not match sibling directory")
	}
	if !Allowed("/home/user/app/sub", Config{Allow: []string{"/home/user/app"}}) {
		t.Error("child directory under allowed root must be allowed")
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
	// The answer is clipped, so only a long prompt can still need several parts.
	long := strings.Repeat("regel van een lange vraag\n", 900) // ~23 KB
	eps := BuildEpisodes([]Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: long, Answer: []string{"kort"}}}, "s", "/p/x", Config{})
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

func TestAssistantTextIsClippedAndMarked(t *testing.T) {
	t.Setenv("CORTEXIQ_CAPTURE_ASSISTANT", "")
	long := strings.Repeat("é", AssistantClipRunes+500)
	eps := BuildEpisodes([]Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: "vraag", Answer: []string{long}}}, "s", "/p/x", Config{})
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, a clipped answer must fit one", len(eps))
	}
	c := eps[0].Content
	if n := strings.Count(c, "é"); n != AssistantClipRunes {
		t.Errorf("kept %d characters, want %d", n, AssistantClipRunes)
	}
	if !strings.HasSuffix(c, "[…ingekort]") || !utf8.ValidString(c) {
		t.Errorf("cut not marked or splits a character: %q", c[len(c)-30:])
	}
	short := BuildEpisodes([]Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: "vraag", Answer: []string{"kort antwoord"}}}, "s", "/p/x", Config{})
	if strings.Contains(short[0].Content, "ingekort") {
		t.Error("a short answer must not be marked")
	}
}

func TestAssistantSwitchEnvBeatsConfigBeatsDefault(t *testing.T) {
	off, on := false, true
	for name, tc := range map[string]struct {
		env  string
		cfg  Config
		want bool
	}{
		"default is on":        {"", Config{}, true},
		"config off":           {"", Config{CaptureAssistant: &off}, false},
		"env off beats config": {"false", Config{CaptureAssistant: &on}, false},
		"env on beats config":  {"true", Config{CaptureAssistant: &off}, true},
		"junk env is not set":  {"misschien", Config{CaptureAssistant: &off}, false},
		"junk env, default":    {"misschien", Config{}, true},
	} {
		t.Setenv("CORTEXIQ_CAPTURE_ASSISTANT", tc.env)
		if got := AssistantEnabled(tc.cfg); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestUserOnlyCaptureKeepsTheKeyAndDropsTheAnswer(t *testing.T) {
	t.Setenv("CORTEXIQ_CAPTURE_ASSISTANT", "false")
	turns := []Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: "wat kiezen we?", Answer: []string{"geheim antwoord"}}}
	eps := BuildEpisodes(turns, "s", "/p/x", Config{})
	if len(eps) != 1 || eps[0].ExternalKey != "cc:s:t:0" {
		t.Fatalf("got %+v", eps)
	}
	if strings.Contains(eps[0].Content, "Assistent") || strings.Contains(eps[0].Content, "geheim") {
		t.Errorf("the answer leaked into a user-only episode: %q", eps[0].Content)
	}
	// An unfinished turn (no answer yet) is still not sent: it is not a turn yet.
	if got := BuildEpisodes([]Turn{{ID: "u", At: "2026-12-12T10:00:00Z", User: "nog bezig"}}, "s", "/p/x", Config{}); len(got) != 0 {
		t.Errorf("unfinished turn sent: %+v", got)
	}
}

func TestSkipTermsLookBeyondTheClip(t *testing.T) {
	t.Setenv("CORTEXIQ_CAPTURE_ASSISTANT", "")
	answer := strings.Repeat("x", AssistantClipRunes+100) + " Vertrouwelijk"
	cfg := Config{SkipTerms: []string{"vertrouwelijk"}}
	if got := BuildEpisodes([]Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: "vraag", Answer: []string{answer}}}, "s", "/p/x", cfg); len(got) != 0 {
		t.Error("a skip term past the clip must still veto the turn")
	}
	t.Setenv("CORTEXIQ_CAPTURE_ASSISTANT", "false")
	if got := BuildEpisodes([]Turn{{ID: "t", At: "2026-12-12T10:00:00Z", User: "vraag", Answer: []string{"vertrouwelijk"}}}, "s", "/p/x", cfg); len(got) != 0 {
		t.Error("a skip term in a dropped answer must still veto the turn")
	}
}
