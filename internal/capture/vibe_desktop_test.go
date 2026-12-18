package capture

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeVibeSession writes one desktop session store: meta.json plus chunks.
func writeVibeSession(t *testing.T, root, session, projectDir, kind string, chunks ...string) string {
	t.Helper()
	dir := filepath.Join(root, session)
	if err := os.MkdirAll(filepath.Join(dir, "chunks"), 0o755); err != nil {
		t.Fatal(err)
	}
	meta := map[string]any{
		"session_id": session,
		"title":      "Test sessie",
		"project":    map[string]any{"kind": kind},
	}
	if kind == "none" {
		// Project-less sessions only have a scratch origin directory.
		meta["origin_directory"] = projectDir
	} else {
		meta["repository_root"] = projectDir
	}
	mb, _ := json.Marshal(meta)
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), mb, 0o644); err != nil {
		t.Fatal(err)
	}
	for i, c := range chunks {
		name := filepath.Join(dir, "chunks", strings.Repeat("a", 8)+string(rune('0'+i))+".json")
		if err := os.WriteFile(name, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestParseVibeDesktopSession(t *testing.T) {
	root := t.TempDir()
	// Two turns: turn-a has a user prompt and an assistant answer, turn-b only
	// a user prompt (no answer yet). A reasoning entry must be ignored.
	chunk := `[
	  {"id":"user-1","type":"message","role":"user","turnId":"turn-a","createdAt":1796789078451,"content":[{"type":"text","text":"wat is cortexiq?"}]},
	  {"id":"reasoning-1","type":"reasoning","turnId":"turn-a","createdAt":1796789078500,"text":"think hard"},
	  {"id":"assistant-1","type":"message","role":"assistant","turnId":"turn-a","createdAt":1796789079000,"content":[{"type":"text","text":"CortexIQ is geheugen."}]},
	  {"id":"user-2","type":"message","role":"user","turnId":"turn-b","createdAt":1796789080000,"content":[{"type":"text","text":"nog een vraag"}]}
	]`
	dir := writeVibeSession(t, root, "sess-1", "K:\\Projects\\adlytica", "local", chunk)

	meta, turns, skipped, err := ParseVibeDesktopSession(dir)
	if err != nil {
		t.Fatal(err)
	}
	if meta.ProjectDir() != "K:\\Projects\\adlytica" {
		t.Errorf("ProjectDir = %q", meta.ProjectDir())
	}
	if skipped != 0 {
		t.Errorf("skipped = %d, want 0", skipped)
	}
	if len(turns) != 2 {
		t.Fatalf("len(turns) = %d, want 2", len(turns))
	}
	if turns[0].ID != "turn-a" || turns[0].User != "wat is cortexiq?" {
		t.Errorf("turn 0 = %+v", turns[0])
	}
	if len(turns[0].Answer) != 1 || turns[0].Answer[0] != "CortexIQ is geheugen." {
		t.Errorf("turn 0 answer = %v", turns[0].Answer)
	}
	if turns[1].ID != "turn-b" || len(turns[1].Answer) != 0 {
		t.Errorf("turn 1 = %+v", turns[1])
	}
	// createdAt is Unix milliseconds; the turn timestamp must be RFC3339.
	if !strings.HasPrefix(turns[0].At, "2026-") {
		t.Errorf("turn 0 At = %q, want RFC3339", turns[0].At)
	}
}

func TestBuildVibeDesktopEpisodes(t *testing.T) {
	cfg := Config{Enabled: true, Allow: []string{"K:/Projects/"}}
	turns := []Turn{
		{ID: "turn-a", At: "2026-12-18T10:00:00Z", User: "hoi", Answer: []string{"hallo"}},
		{ID: "turn-b", At: "2026-12-18T10:01:00Z", User: "zonder antwoord", Answer: nil},
	}
	eps := BuildVibeDesktopEpisodes(turns, "sess-1", "K:\\Projects\\adlytica", cfg)
	if len(eps) != 1 {
		t.Fatalf("len(eps) = %d, want 1 (turn zonder antwoord valt weg)", len(eps))
	}
	ep := eps[0]
	if ep.Namespace != "/archief/vibe/adlytica" {
		t.Errorf("Namespace = %q", ep.Namespace)
	}
	if !strings.Contains(ep.Content, "Gebruiker: hoi") || !strings.Contains(ep.Content, "Assistent: hallo") {
		t.Errorf("Content mist beurten: %q", ep.Content)
	}
	if ep.ExternalKey != "vibe-desktop:sess-1:turn-a:0" {
		t.Errorf("ExternalKey = %q", ep.ExternalKey)
	}
}

func TestBuildVibeDesktopEpisodesSkipTerm(t *testing.T) {
	cfg := Config{Enabled: true, SkipTerms: []string{"geheim"}}
	turns := []Turn{
		{ID: "turn-a", At: "2026-12-18T10:00:00Z", User: "dit is geheim", Answer: []string{"antwoord"}},
	}
	if eps := BuildVibeDesktopEpisodes(turns, "s", "K:\\Projects\\x", cfg); len(eps) != 0 {
		t.Errorf("skip term niet gerespecteerd: %d episodes", len(eps))
	}
}

func TestSweepVibeDesktop(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	if err := SaveConfig(dir, Config{Enabled: true, Allow: []string{"K:/Projects/"}}); err != nil {
		t.Fatal(err)
	}
	chunk := `[
	  {"id":"user-1","type":"message","role":"user","turnId":"turn-a","createdAt":1796789078451,"content":[{"type":"text","text":"vraag een"}]},
	  {"id":"assistant-1","type":"message","role":"assistant","turnId":"turn-a","createdAt":1796789079000,"content":[{"type":"text","text":"antwoord een"}]}
	]`
	writeVibeSession(t, root, "sess-1", "K:\\Projects\\adlytica", "local", chunk)

	poster := &fakePoster{}
	opts := VibeDesktopSweepOptions{Dir: dir, Root: root, Poster: poster}
	stored, failed, err := SweepVibeDesktop(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if stored != 1 || failed != 0 {
		t.Errorf("stored=%d failed=%d, want 1/0", stored, failed)
	}
	if len(poster.posts) != 1 {
		t.Fatalf("posts = %d, want 1", len(poster.posts))
	}
	if poster.posts[0].Namespace != "/archief/vibe/adlytica" {
		t.Errorf("Namespace = %q", poster.posts[0].Namespace)
	}

	// A second sweep sends nothing: the state file remembers what landed.
	stored2, _, err := SweepVibeDesktop(context.Background(), opts)
	if err != nil {
		t.Fatal(err)
	}
	if stored2 != 0 {
		t.Errorf("tweede sweep stored=%d, want 0 (idempotent)", stored2)
	}
}

func TestSweepVibeDesktopNotAllowed(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	if err := SaveConfig(dir, Config{Enabled: true, Allow: []string{"K:/Projects/"}}); err != nil {
		t.Fatal(err)
	}
	chunk := `[
	  {"id":"user-1","type":"message","role":"user","turnId":"turn-a","createdAt":1796789078451,"content":[{"type":"text","text":"vraag"}]},
	  {"id":"assistant-1","type":"message","role":"assistant","turnId":"turn-a","createdAt":1796789079000,"content":[{"type":"text","text":"antwoord"}]}
	]`
	// A real project outside the allow list must not be captured.
	writeVibeSession(t, root, "sess-2", "C:\\Users\\bojan\\OtherProject", "local", chunk)

	poster := &fakePoster{}
	stored, _, err := SweepVibeDesktop(context.Background(), VibeDesktopSweepOptions{Dir: dir, Root: root, Poster: poster})
	if err != nil {
		t.Fatal(err)
	}
	if stored != 0 || len(poster.posts) != 0 {
		t.Errorf("niet-allowed project toch gecaptured: stored=%d posts=%d", stored, len(poster.posts))
	}
}

func TestBuildVibeDesktopEpisodesStripsInjectedMemory(t *testing.T) {
	cfg := Config{Enabled: true}
	turns := []Turn{{
		ID:     "turn-a",
		At:     "2026-12-18T10:00:00Z",
		User:   MemoryTagOpen + "\noude feiten\n" + MemoryTagClose + "\nWelke bestanden?",
		Answer: []string{"Xem x.go"},
	}}
	eps := BuildVibeDesktopEpisodes(turns, "sess-1", "K:\\Projects\\adlytica", cfg)
	if len(eps) != 1 {
		t.Fatalf("len(eps) = %d, want 1", len(eps))
	}
	if strings.Contains(eps[0].Content, "oude feiten") || !strings.Contains(eps[0].Content, "Gebruiker: Welke bestanden?") {
		t.Errorf("content = %q", eps[0].Content)
	}
}

func TestBuildVibeDesktopEpisodesDropsInjectedOnlyTurn(t *testing.T) {
	cfg := Config{Enabled: true}
	turns := []Turn{{
		ID:     "turn-a",
		At:     "2026-12-18T10:00:00Z",
		User:   MemoryTagOpen + "\nalleen geheugen\n" + MemoryTagClose,
		Answer: []string{"ok"},
	}}
	if eps := BuildVibeDesktopEpisodes(turns, "sess-1", "K:\\Projects\\adlytica", cfg); len(eps) != 0 {
		t.Errorf("a turn of only injected memory must be dropped, got %d episodes", len(eps))
	}
}

func TestSweepVibeDesktopInbox(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	if err := SaveConfig(dir, Config{Enabled: true, Allow: []string{"K:/Projects/"}}); err != nil {
		t.Fatal(err)
	}
	chunk := `[
	  {"id":"user-1","type":"message","role":"user","turnId":"turn-a","createdAt":1796789078451,"content":[{"type":"text","text":"proberen 123"}]},
	  {"id":"assistant-1","type":"message","role":"assistant","turnId":"turn-a","createdAt":1796789079000,"content":[{"type":"text","text":"antwoord"}]}
	]`
	// A project-less scratch session does not match the allow list but must
	// still be captured, in the inbox namespace.
	writeVibeSession(t, root, "sess-3", "C:\\Users\\bojan\\.vibe\\scratch\\abc", "none", chunk)

	poster := &fakePoster{}
	stored, failed, err := SweepVibeDesktop(context.Background(), VibeDesktopSweepOptions{Dir: dir, Root: root, Poster: poster})
	if err != nil {
		t.Fatal(err)
	}
	if stored != 1 || failed != 0 {
		t.Errorf("stored=%d failed=%d, want 1/0", stored, failed)
	}
	if len(poster.posts) != 1 || poster.posts[0].Namespace != inboxNamespace {
		t.Errorf("posts = %+v, want one episode in %s", poster.posts, inboxNamespace)
	}
}
