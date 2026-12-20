package capture

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// OpenCodeTurnInput is the JSON payload the OpenCode plugin sends to
// `cortexiq hook run --client opencode` on stdin: one finished turn, user
// prompt and assistant answer already paired by the plugin. Unlike the
// Claude Code path there is no transcript to parse; unlike Vibe there is no
// pending-turn store, because the plugin only sends a turn once the answer
// is complete.
type OpenCodeTurnInput struct {
	SessionID string `json:"session_id"`
	// MessageID is the id of the user message that opened the turn. It keys
	// the episode, so a re-sent turn replaces its episode (Supersedes).
	MessageID    string `json:"message_id"`
	Cwd          string `json:"cwd"`
	Prompt       string `json:"prompt"`
	ResponseText string `json:"response_text"`
}

// ReadOpenCodeTurnInput reads and parses the plugin's payload from r.
func ReadOpenCodeTurnInput(r io.Reader) (OpenCodeTurnInput, error) {
	var in OpenCodeTurnInput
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

// BuildOpenCodeEpisodes turns one completed OpenCode turn into episodes,
// ready for POST /api/v1/remember. It mirrors BuildVibeEpisodes: the turn
// arrives complete, so the text is stored verbatim (after redaction) rather
// than clipped, and a turn without an answer is stored as incomplete.
//
// Unlike BuildVibeEpisodes it honours AssistantEnabled: CORTEXIQ_CAPTURE_ASSISTANT
// and captureAssistant switch the assistant's text off, and the episode then
// carries the prompt only, without the incomplete marker (the answer was
// deliberately left out, not missing).
func BuildOpenCodeEpisodes(in OpenCodeTurnInput, cfg Config) []Episode {
	project := ProjectSlug(in.Cwd)
	now := time.Now().UTC().Format(time.RFC3339)
	// Injected memory is context, not something the person or the agent said.
	prompt := strings.TrimSpace(StripInjectedMemory(in.Prompt))
	responseText := strings.TrimSpace(StripInjectedMemory(in.ResponseText))

	lower := strings.ToLower(prompt + "\n" + responseText)
	for _, term := range cfg.SkipTerms {
		if term != "" && strings.Contains(lower, strings.ToLower(term)) {
			return nil
		}
	}

	withAssistant := AssistantEnabled(cfg)
	body := "Gebruiker: " + prompt
	incomplete := withAssistant && responseText == ""
	if withAssistant && !incomplete {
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
		tags := []string{"sessie", "opencode"}
		if incomplete {
			tags = append(tags, "onvolledig")
		}
		out = append(out, Episode{
			Namespace:    "/archief/opencode/" + project,
			Content:      fmt.Sprintf("OpenCode, project %s, %s%s\n\n%s", project, day, label, part),
			ExternalKey:  fmt.Sprintf("opencode:%s:%s:%d", in.SessionID, in.MessageID, i),
			ExternalRefs: []string{"session:" + in.SessionID, "message:" + in.MessageID},
			OccurredAt:   now,
			Importance:   0.3,
			Tags:         tags,
			Supersedes:   true,
		})
	}
	return out
}
