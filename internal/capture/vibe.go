package capture

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// VibeHookInput is the JSON payload Vibe sends to each hook on stdin.
// Universal fields come from the session context; the rest depends on the
// hook type (pre_agent, post_agent, session_start, session_end).
type VibeHookInput struct {
	SessionID       string `json:"session_id"`
	ParentSessionID string `json:"parent_session_id"`
	TranscriptPath  string `json:"transcript_path"`
	Cwd             string `json:"cwd"`
	HookEventName   string `json:"hook_event_name"`

	// pre_agent and post_agent.
	AgentName string `json:"agent_name"`
	TurnID    string `json:"turn_id"`

	// pre_agent only: what the person typed.
	Prompt string `json:"prompt"`

	// post_agent only: the assistant's final answer.
	ResponseText string `json:"response_text"`

	// session_start only.
	Source string `json:"source"`
	Model  string `json:"model"`

	// session_end only.
	Reason string `json:"reason"`
}

// ReadVibeHookInput reads and parses the Vibe hook payload from r.
func ReadVibeHookInput(r io.Reader) (VibeHookInput, error) {
	var in VibeHookInput
	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return in, fmt.Errorf("read hook payload: %w", err)
	}
	if len(data) == 0 {
		return in, fmt.Errorf("empty hook payload")
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return in, fmt.Errorf("parse hook payload: %w", err)
	}
	return in, nil
}

// VibePendingTurn is a user prompt received by pre_agent, waiting for the
// assistant response that post_agent delivers. Turns are keyed by TurnID.
type VibePendingTurn struct {
	TurnID    string `json:"turn_id"`
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Prompt    string `json:"prompt"`
	At        string `json:"at"`
}

// vibeTurnStorePath is where pending turns live, inside the capture dir.
const vibeTurnStoreFile = "vibe-turns.json"

// vibeTurnMaxAge is how long a pending turn waits for its post_agent before
// it is flushed without an answer.
const vibeTurnMaxAge = time.Hour

// VibeTurnStore keeps pending Vibe turns on disk, keyed by turn_id. The file
// is read and written under a mutex; hooks run as separate processes so a
// file lock would be needed for multi-process safety, but in practice each
// turn_id is written once (pre_agent) and read once (post_agent) by the same
// session, so an in-process mutex plus atomic write is sufficient.
type VibeTurnStore struct {
	mu   sync.Mutex
	path string
}

// NewVibeTurnStore returns a store inside the capture dir.
func NewVibeTurnStore(dir string) *VibeTurnStore {
	return &VibeTurnStore{path: filepath.Join(dir, vibeTurnStoreFile)}
}

// Put stores a pending turn, replacing any existing entry with the same id.
func (s *VibeTurnStore) Put(turn VibePendingTurn) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	turns, err := s.load()
	if err != nil {
		return err
	}
	turns[turn.TurnID] = turn
	return s.save(turns)
}

// Take removes and returns the pending turn with the given id.
func (s *VibeTurnStore) Take(turnID string) (VibePendingTurn, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	turns, err := s.load()
	if err != nil {
		return VibePendingTurn{}, false, err
	}
	turn, ok := turns[turnID]
	if ok {
		delete(turns, turnID)
		if err := s.save(turns); err != nil {
			return VibePendingTurn{}, false, err
		}
	}
	return turn, ok, nil
}

// FlushStale removes and returns all turns older than vibeTurnMaxAge.
func (s *VibeTurnStore) FlushStale() ([]VibePendingTurn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	turns, err := s.load()
	if err != nil {
		return nil, err
	}
	cutoff := time.Now().Add(-vibeTurnMaxAge)
	var stale []VibePendingTurn
	for id, turn := range turns {
		at, err := time.Parse(time.RFC3339, turn.At)
		if err != nil || at.Before(cutoff) {
			stale = append(stale, turn)
			delete(turns, id)
		}
	}
	if len(stale) > 0 {
		if err := s.save(turns); err != nil {
			return nil, err
		}
	}
	return stale, nil
}

// All returns every pending turn without removing them.
func (s *VibeTurnStore) All() ([]VibePendingTurn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	turns, err := s.load()
	if err != nil {
		return nil, err
	}
	out := make([]VibePendingTurn, 0, len(turns))
	for _, t := range turns {
		out = append(out, t)
	}
	return out, nil
}

func (s *VibeTurnStore) load() (map[string]VibePendingTurn, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return map[string]VibePendingTurn{}, nil
	}
	if err != nil {
		return nil, err
	}
	turns := map[string]VibePendingTurn{}
	if err := json.Unmarshal(data, &turns); err != nil {
		return nil, fmt.Errorf("vibe-turns.json: %w", err)
	}
	return turns, nil
}

func (s *VibeTurnStore) save(turns map[string]VibePendingTurn) error {
	data, err := json.MarshalIndent(turns, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// BuildVibeEpisodes turns one completed Vibe turn into episodes, ready for
// POST /api/v1/remember. The user prompt and assistant response are stored
// verbatim (after redaction), unlike the Claude Code path which clips the
// answer: Vibe delivers response_text directly and the verbatim record is the
// point of the per-turn capture.
//
// A turn without a response is stored with the prompt only, marked as
// incomplete. A turn containing a skip term is dropped entirely.
func BuildVibeEpisodes(prompt, responseText, session, turnID, cwd string, cfg Config) []Episode {
	project := ProjectSlug(cwd)
	now := time.Now().UTC().Format(time.RFC3339)
	// Injected memory is context, not something the person or the agent said.
	prompt = strings.TrimSpace(StripInjectedMemory(prompt))
	responseText = strings.TrimSpace(StripInjectedMemory(responseText))

	lower := strings.ToLower(prompt + "\n" + responseText)
	for _, term := range cfg.SkipTerms {
		if term != "" && strings.Contains(lower, strings.ToLower(term)) {
			return nil
		}
	}

	body := "Gebruiker: " + prompt
	incomplete := responseText == ""
	if !incomplete {
		body += "\n\nAssistent: " + responseText
	}

	day := now
	if len(day) > 10 {
		day = day[:10]
	}
	parts := chunk(Redact(body), MaxBytes-200)
	out := make([]Episode, 0, len(parts))
	for i, part := range parts {
		label := ""
		if len(parts) > 1 {
			label = fmt.Sprintf(" (deel %d/%d)", i+1, len(parts))
		}
		if incomplete {
			label += " [onvolledig: geen assistent-antwoord]"
		}
		tags := []string{"sessie", "vibe"}
		if incomplete {
			tags = append(tags, "onvolledig")
		}
		out = append(out, Episode{
			Namespace:    "/archief/vibe/" + project,
			Content:      fmt.Sprintf("Vibe, project %s, %s%s\n\n%s", project, day, label, part),
			ExternalKey:  fmt.Sprintf("vibe:%s:%s:%d", session, turnID, i),
			ExternalRefs: []string{"session:" + session, "turn:" + turnID},
			OccurredAt:   now,
			Importance:   0.3,
			Tags:         tags,
			Supersedes:   true,
		})
	}
	return out
}
