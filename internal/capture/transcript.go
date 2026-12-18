package capture

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

// Turn is one thing the person typed and everything the assistant answered
// with text before the next thing they typed.
type Turn struct {
	ID     string // uuid of the user record, the stable part of the episode key
	At     string // RFC 3339 timestamp of the user record
	User   string
	Answer []string
}

var (
	systemReminder = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	pastedTags     = regexp.MustCompile(`</?pasted_content[^>]*>`)
	// Text the harness puts in the user's seat: command expansions, task
	// notifications, interrupt markers, the summary written after a compaction,
	// and the feedback of a Stop hook. None of it is something the person said.
	machineText = regexp.MustCompile(`^(?:<(?:command-|local-command|task-notification|ci-monitor|side-sessions|bash-)|\[Request interrupted|\[SYSTEM NOTIFICATION|This session is being continued|Stop hook feedback|Caveat:)`)
)

// ParseTurns reads a Claude Code transcript (JSON lines) and returns its turns.
// Lines it cannot read are skipped and counted: the format is the client's own
// and may change, so a parser that finds nothing must be visible as skipped
// lines, not as an empty archive.
func ParseTurns(r io.Reader) (turns []Turn, skipped int, err error) {
	br := bufio.NewReaderSize(r, 1<<20)
	cur := -1 // index of the turn answers attach to; an index, because turns grows
	for {
		line, readErr := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var rec map[string]json.RawMessage
			if json.Unmarshal(line, &rec) != nil {
				skipped++
			} else if text, ok := userText(rec); ok {
				turns = append(turns, Turn{ID: str(rec["uuid"]), At: str(rec["timestamp"]), User: text})
				cur = len(turns) - 1
			} else if cur >= 0 && str(rec["type"]) == "assistant" && !truthy(rec["isSidechain"]) {
				if answer := strings.TrimSpace(textOf(messageContent(rec))); answer != "" {
					turns[cur].Answer = append(turns[cur].Answer, answer)
				}
			}
		}
		if readErr == io.EOF {
			return turns, skipped, nil
		}
		if readErr != nil {
			return turns, skipped, readErr
		}
	}
}

// userText returns what the person typed in this record, if it is one.
func userText(rec map[string]json.RawMessage) (string, bool) {
	var raw string
	switch str(rec["type"]) {
	case "attachment":
		var att struct {
			Type        string          `json:"type"`
			CommandMode string          `json:"commandMode"`
			Origin      json.RawMessage `json:"origin"`
			Prompt      json.RawMessage `json:"prompt"`
		}
		if json.Unmarshal(rec["attachment"], &att) != nil || att.Type != "queued_command" {
			return "", false
		}
		if att.CommandMode != "prompt" || originKind(att.Origin) != "human" {
			return "", false
		}
		raw = textOf(att.Prompt)
	case "user":
		if truthy(rec["isMeta"]) || truthy(rec["isSidechain"]) || truthy(rec["isCompactSummary"]) {
			return "", false
		}
		content := messageContent(rec)
		if hasToolResult(content) {
			return "", false
		}
		// A record with no origin is the person; one with an origin must say so.
		if k := originKind(rec["origin"]); k != "" && k != "human" {
			return "", false
		}
		raw = textOf(content)
	default:
		return "", false
	}
	text := systemReminder.ReplaceAllString(raw, "")
	text = pastedTags.ReplaceAllString(text, "")
	text = StripInjectedMemory(text) // memory this session was given is not something the person said
	text = strings.TrimSpace(text)
	if text == "" || machineText.MatchString(text) {
		return "", false
	}
	return text, true
}

func messageContent(rec map[string]json.RawMessage) json.RawMessage {
	var m struct {
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(rec["message"], &m) != nil {
		return nil
	}
	return m.Content
}

// originKind is "" when there is no origin, the kind of an object origin, and
// "?" for anything else, so only an absent or human origin counts as the person.
func originKind(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" || string(raw) == `""` {
		return ""
	}
	var o struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(raw, &o) != nil || o.Kind == "" {
		return "?"
	}
	return o.Kind
}

// textOf joins the text blocks of a content value; other blocks (thinking,
// tool_use, tool_result, images) contribute nothing.
func textOf(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		_ = json.Unmarshal(raw, &s)
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func hasToolResult(raw json.RawMessage) bool {
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(bytes.TrimSpace(raw), &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == "tool_result" {
			return true
		}
	}
	return false
}

func str(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

// truthy mirrors JavaScript truthiness for the flag fields: absent, null,
// false, 0 and "" are false, anything else is true.
func truthy(raw json.RawMessage) bool {
	switch string(bytes.TrimSpace(raw)) {
	case "", "null", "false", "0", `""`:
		return false
	}
	return true
}
