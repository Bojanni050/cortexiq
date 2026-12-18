package capture

import (
	"strings"
	"testing"
	"time"
)

func TestReadVibeHookInput(t *testing.T) {
	payload := `{
		"session_id": "sess-123",
		"transcript_path": "/tmp/transcript.jsonl",
		"cwd": "/home/user/project",
		"hook_event_name": "pre_agent",
		"agent_name": "main",
		"turn_id": "turn-42",
		"prompt": "fix de authz bug"
	}`
	in, err := ReadVibeHookInput(strings.NewReader(payload))
	if err != nil {
		t.Fatalf("ReadVibeHookInput: %v", err)
	}
	if in.SessionID != "sess-123" {
		t.Errorf("SessionID = %q, want sess-123", in.SessionID)
	}
	if in.HookEventName != "pre_agent" {
		t.Errorf("HookEventName = %q, want pre_agent", in.HookEventName)
	}
	if in.TurnID != "turn-42" {
		t.Errorf("TurnID = %q, want turn-42", in.TurnID)
	}
	if in.Prompt != "fix de authz bug" {
		t.Errorf("Prompt = %q, want 'fix de authz bug'", in.Prompt)
	}
}

func TestReadVibeHookInputPostAgent(t *testing.T) {
	payload := `{
		"session_id": "sess-123",
		"cwd": "/home/user/project",
		"hook_event_name": "post_agent",
		"agent_name": "main",
		"turn_id": "turn-42",
		"response_text": "Ik heb de bug fixed in authz.go."
	}`
	in, err := ReadVibeHookInput(strings.NewReader(payload))
	if err != nil {
		t.Fatalf("ReadVibeHookInput: %v", err)
	}
	if in.ResponseText != "Ik heb de bug fixed in authz.go." {
		t.Errorf("ResponseText = %q", in.ResponseText)
	}
}

func TestReadVibeHookInputEmpty(t *testing.T) {
	if _, err := ReadVibeHookInput(strings.NewReader("")); err == nil {
		t.Error("expected error for empty payload")
	}
}

func TestReadVibeHookInputInvalidJSON(t *testing.T) {
	if _, err := ReadVibeHookInput(strings.NewReader("not json")); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestVibeTurnStorePutTake(t *testing.T) {
	dir := t.TempDir()
	store := NewVibeTurnStore(dir)

	turn := VibePendingTurn{
		TurnID:    "turn-1",
		SessionID: "sess-1",
		Cwd:       "/project",
		Prompt:    "hello",
		At:        time.Now().UTC().Format(time.RFC3339),
	}
	if err := store.Put(turn); err != nil {
		t.Fatalf("Put: %v", err)
	}

	got, ok, err := store.Take("turn-1")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if !ok {
		t.Fatal("Take: turn not found")
	}
	if got.Prompt != "hello" {
		t.Errorf("Prompt = %q, want hello", got.Prompt)
	}

	// Second take must find nothing.
	if _, ok, _ := store.Take("turn-1"); ok {
		t.Error("Take after Take should return ok=false")
	}
}

func TestVibeTurnStoreFlushStale(t *testing.T) {
	dir := t.TempDir()
	store := NewVibeTurnStore(dir)

	old := VibePendingTurn{
		TurnID:    "old-turn",
		SessionID: "sess-1",
		Cwd:       "/project",
		Prompt:    "old prompt",
		At:        time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339),
	}
	fresh := VibePendingTurn{
		TurnID:    "fresh-turn",
		SessionID: "sess-1",
		Cwd:       "/project",
		Prompt:    "fresh prompt",
		At:        time.Now().UTC().Format(time.RFC3339),
	}
	store.Put(old)
	store.Put(fresh)

	stale, err := store.FlushStale()
	if err != nil {
		t.Fatalf("FlushStale: %v", err)
	}
	if len(stale) != 1 || stale[0].TurnID != "old-turn" {
		t.Errorf("FlushStale returned %d turns, want 1 (old-turn)", len(stale))
	}

	// Fresh turn must still be there.
	remaining, err := store.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(remaining) != 1 || remaining[0].TurnID != "fresh-turn" {
		t.Errorf("All returned %d turns, want 1 (fresh-turn)", len(remaining))
	}
}

func TestBuildVibeEpisodesVerbatim(t *testing.T) {
	cfg := Config{Enabled: true}
	episodes := BuildVibeEpisodes(
		"fix de authz bug",
		"Ik heb de bug fixed in authz.go: de token check was omgekeerd.",
		"sess-1", "turn-1", "/home/user/myproject", cfg,
	)
	if len(episodes) == 0 {
		t.Fatal("expected at least one episode")
	}
	ep := episodes[0]
	if ep.Namespace != "/archief/vibe/myproject" {
		t.Errorf("Namespace = %q, want /archief/vibe/myproject", ep.Namespace)
	}
	if !strings.Contains(ep.Content, "Gebruiker: fix de authz bug") {
		t.Errorf("Content missing user prompt:\n%s", ep.Content)
	}
	if !strings.Contains(ep.Content, "Assistent: Ik heb de bug fixed") {
		t.Errorf("Content missing assistant response:\n%s", ep.Content)
	}
	if ep.ExternalKey != "vibe:sess-1:turn-1:0" {
		t.Errorf("ExternalKey = %q, want vibe:sess-1:turn-1:0", ep.ExternalKey)
	}
	if !hasRef(ep.ExternalRefs, "session:sess-1") {
		t.Error("ExternalRefs missing session:sess-1")
	}
	if !hasRef(ep.ExternalRefs, "turn:turn-1") {
		t.Error("ExternalRefs missing turn:turn-1")
	}
}

func TestBuildVibeEpisodesStripsInjectedMemory(t *testing.T) {
	cfg := Config{Enabled: true}
	prompt := MemoryTagOpen + "\nUit mijn geheugen: oude feiten\n" + MemoryTagClose + "\nWat is cortexiq?"
	episodes := BuildVibeEpisodes(prompt, "Het is geheugen.", "sess-1", "turn-9", "/home/user/myproject", cfg)
	if len(episodes) != 1 {
		t.Fatalf("got %d episodes, want 1", len(episodes))
	}
	content := episodes[0].Content
	if strings.Contains(content, "oude feiten") || strings.Contains(content, MemoryTagOpen) {
		t.Errorf("injected memory was captured:\n%s", content)
	}
	if !strings.Contains(content, "Gebruiker: Wat is cortexiq?") {
		t.Errorf("the real question is missing:\n%s", content)
	}
}

func TestBuildVibeEpisodesIncomplete(t *testing.T) {
	cfg := Config{Enabled: true}
	episodes := BuildVibeEpisodes(
		"een vraag zonder antwoord",
		"",
		"sess-1", "turn-2", "/project", cfg,
	)
	if len(episodes) == 0 {
		t.Fatal("expected at least one episode")
	}
	if !strings.Contains(episodes[0].Content, "onvolledig") {
		t.Errorf("Content should be marked incomplete:\n%s", episodes[0].Content)
	}
	if !hasRef(episodes[0].Tags, "onvolledig") {
		t.Error("Tags should contain onvolledig")
	}
}

func TestBuildVibeEpisodesSkipTerms(t *testing.T) {
	cfg := Config{Enabled: true, SkipTerms: []string{"geheim"}}
	episodes := BuildVibeEpisodes(
		"dit is een geheim bericht",
		"antwoord",
		"sess-1", "turn-3", "/project", cfg,
	)
	if len(episodes) != 0 {
		t.Errorf("expected no episodes for skip term, got %d", len(episodes))
	}
}

func TestBuildVibeEpisodesNotAllowedEmptyPrompt(t *testing.T) {
	cfg := Config{Enabled: true}
	// A post_agent without matching pre_agent: empty prompt, response only.
	episodes := BuildVibeEpisodes(
		"",
		"Alleen een antwoord.",
		"sess-1", "turn-4", "/project", cfg,
	)
	if len(episodes) == 0 {
		t.Fatal("expected episode for response-only turn")
	}
	if !strings.Contains(episodes[0].Content, "Assistent: Alleen een antwoord.") {
		t.Errorf("Content missing response:\n%s", episodes[0].Content)
	}
}
