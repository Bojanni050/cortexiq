package capture

import (
	"fmt"
	"strings"
	"testing"
)

func TestReadOpenCodeTurnInput(t *testing.T) {
	payload := `{
		"session_id": "sess-9",
		"message_id": "msg-42",
		"cwd": "/home/user/cortexiq",
		"prompt": "fix de authz bug",
		"response_text": "Gefixt in authz.go."
	}`
	in, err := ReadOpenCodeTurnInput(strings.NewReader(payload))
	if err != nil {
		t.Fatalf("ReadOpenCodeTurnInput: %v", err)
	}
	if in.SessionID != "sess-9" || in.MessageID != "msg-42" {
		t.Errorf("got session=%q message=%q", in.SessionID, in.MessageID)
	}
	if in.Cwd != "/home/user/cortexiq" {
		t.Errorf("Cwd = %q", in.Cwd)
	}
	if in.Prompt != "fix de authz bug" || in.ResponseText != "Gefixt in authz.go." {
		t.Errorf("prompt=%q response=%q", in.Prompt, in.ResponseText)
	}
}

func TestReadOpenCodeTurnInputEmpty(t *testing.T) {
	if _, err := ReadOpenCodeTurnInput(strings.NewReader("")); err == nil {
		t.Error("expected error for empty payload")
	}
}

func TestReadOpenCodeTurnInputInvalidJSON(t *testing.T) {
	if _, err := ReadOpenCodeTurnInput(strings.NewReader("not json")); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

// opencodeTurn returns a turn in a directory that is not a git repository,
// so ProjectSlug falls back to the folder name, like the Vibe tests do.
func opencodeTurn() OpenCodeTurnInput {
	return OpenCodeTurnInput{
		SessionID:    "sess-9",
		MessageID:    "msg-42",
		Cwd:          "/home/user/cortexiq",
		Prompt:       "fix de authz bug",
		ResponseText: "Gefixt in authz.go.",
	}
}

func TestBuildOpenCodeEpisodes(t *testing.T) {
	eps := BuildOpenCodeEpisodes(opencodeTurn(), Config{})
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	ep := eps[0]
	if ep.Namespace != "/archief/opencode/cortexiq" {
		t.Errorf("Namespace = %q", ep.Namespace)
	}
	if ep.ExternalKey != "opencode:sess-9:msg-42:0" {
		t.Errorf("ExternalKey = %q", ep.ExternalKey)
	}
	if !ep.Supersedes {
		t.Error("Supersedes = false, want true")
	}
	if ep.Importance != 0.3 {
		t.Errorf("Importance = %v", ep.Importance)
	}
	if !hasRef(ep.ExternalRefs, "session:sess-9") || !hasRef(ep.ExternalRefs, "message:msg-42") {
		t.Errorf("ExternalRefs = %v", ep.ExternalRefs)
	}
	if !hasRef(ep.Tags, "sessie") || !hasRef(ep.Tags, "opencode") {
		t.Errorf("Tags = %v", ep.Tags)
	}
	if !strings.Contains(ep.Content, "Gebruiker: fix de authz bug") {
		t.Errorf("content misses prompt:\n%s", ep.Content)
	}
	if !strings.Contains(ep.Content, "Assistent: Gefixt in authz.go.") {
		t.Errorf("content misses answer:\n%s", ep.Content)
	}
	if !strings.HasPrefix(ep.Content, "OpenCode, project cortexiq, ") {
		t.Errorf("content header wrong:\n%s", ep.Content)
	}
}

func TestBuildOpenCodeEpisodesNoAnswer(t *testing.T) {
	in := opencodeTurn()
	in.ResponseText = ""
	eps := BuildOpenCodeEpisodes(in, Config{})
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	ep := eps[0]
	if strings.Contains(ep.Content, "Assistent:") {
		t.Errorf("content should not carry an answer:\n%s", ep.Content)
	}
	if !strings.Contains(ep.Content, "[onvolledig: geen assistent-antwoord]") {
		t.Errorf("content misses the incomplete marker:\n%s", ep.Content)
	}
	if !hasRef(ep.Tags, "onvolledig") {
		t.Errorf("Tags = %v", ep.Tags)
	}
}

func TestBuildOpenCodeEpisodesAssistantDisabled(t *testing.T) {
	off := false
	eps := BuildOpenCodeEpisodes(opencodeTurn(), Config{CaptureAssistant: &off})
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	ep := eps[0]
	if strings.Contains(ep.Content, "Assistent:") {
		t.Errorf("content should not carry an answer when captureAssistant is off:\n%s", ep.Content)
	}
	if strings.Contains(ep.Content, "onvolledig") {
		t.Errorf("a deliberately omitted answer is not incomplete:\n%s", ep.Content)
	}
	if !strings.Contains(ep.Content, "Gebruiker: fix de authz bug") {
		t.Errorf("content misses prompt:\n%s", ep.Content)
	}
}

func TestBuildOpenCodeEpisodesSkipTerm(t *testing.T) {
	in := opencodeTurn()
	in.Prompt = "werk de geheimetaal bij"
	eps := BuildOpenCodeEpisodes(in, Config{SkipTerms: []string{"geheimetaal"}})
	if len(eps) != 0 {
		t.Errorf("got %d episodes, want 0 for a skip term", len(eps))
	}
}

func TestBuildOpenCodeEpisodesStripsInjectedMemory(t *testing.T) {
	in := opencodeTurn()
	in.Prompt = MemoryTagOpen + "\nUit mijn geheugen: oude feiten\n" + MemoryTagClose + "\nfix de authz bug"
	eps := BuildOpenCodeEpisodes(in, Config{})
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	if strings.Contains(eps[0].Content, "oude feiten") {
		t.Errorf("injected memory was not stripped:\n%s", eps[0].Content)
	}
	if !strings.Contains(eps[0].Content, "Gebruiker: fix de authz bug") {
		t.Errorf("content misses prompt:\n%s", eps[0].Content)
	}
}

func TestBuildOpenCodeEpisodesRedactsSecrets(t *testing.T) {
	in := opencodeTurn()
	in.ResponseText = "gebruik sk-live-abcdefghijklmnop1234 niet meer"
	eps := BuildOpenCodeEpisodes(in, Config{})
	if len(eps) != 1 {
		t.Fatalf("got %d episodes, want 1", len(eps))
	}
	if strings.Contains(eps[0].Content, "sk-live-abcdefghijklmnop1234") {
		t.Errorf("secret was not redacted:\n%s", eps[0].Content)
	}
}

func TestBuildOpenCodeEpisodesChunksLongTurns(t *testing.T) {
	in := opencodeTurn()
	in.ResponseText = strings.Repeat("een lange regel tekst.\n", 2000)
	eps := BuildOpenCodeEpisodes(in, Config{})
	if len(eps) < 2 {
		t.Fatalf("got %d episodes, want several parts", len(eps))
	}
	for i, ep := range eps {
		if len(ep.Content) > MaxBytes {
			t.Errorf("part %d is %d bytes, over MaxBytes", i, len(ep.Content))
		}
		wantKey := fmt.Sprintf("opencode:sess-9:msg-42:%d", i)
		if ep.ExternalKey != wantKey {
			t.Errorf("part %d key = %q, want %q", i, ep.ExternalKey, wantKey)
		}
		if !strings.Contains(ep.Content, "(deel ") {
			t.Errorf("part %d misses the (deel i/n) label", i)
		}
	}
}
