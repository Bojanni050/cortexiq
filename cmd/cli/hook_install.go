package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// marker identifies the hook entries this command owns.
const (
	hookMarker    = "hook run"
	legacyArchive = "cortexiq-archive.js" // the Node trial this command replaces
)

// hookEvents are the Claude Code events that start a sweep. Stop is the one
// that matters; PreCompact and SessionStart catch up what an earlier Stop missed.
var hookEvents = []string{"Stop", "PreCompact", "SessionStart"}

func claudeSettingsPath(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// shellQuote quotes exe for POSIX shells or Windows cmd so spaces and shell
// metacharacters cannot inject commands when a hook runs.
func shellQuote(exe string) string {
	p := filepath.ToSlash(exe)
	if runtime.GOOS == "windows" {
		clean := strings.NewReplacer(`"`, "", `%`, "", `!`, "", "\r", "", "\n", "").Replace(p)
		return `"` + clean + `"`
	}
	return `'` + strings.ReplaceAll(p, `'`, `'\''`) + `'`
}

// hookCommand is what settings.json runs.
func hookCommand(exe string) string {
	return shellQuote(exe) + " " + hookMarker + " --client claude-code"
}

// jsonObject is a JSON object that keeps its key order, so editing one key does
// not reshuffle a file the person wrote by hand.
type jsonObject struct {
	keys []string
	vals map[string]json.RawMessage
}

func parseObject(raw []byte) (*jsonObject, error) {
	o := &jsonObject{vals: map[string]json.RawMessage{}}
	if len(bytes.TrimSpace(raw)) == 0 {
		return o, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	for dec.More() {
		kTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key := kTok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if _, dup := o.vals[key]; !dup {
			o.keys = append(o.keys, key)
		}
		o.vals[key] = v
	}
	return o, nil
}

func (o *jsonObject) set(key string, v json.RawMessage) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = v
}

func (o *jsonObject) remove(key string) {
	delete(o.vals, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

func (o *jsonObject) bytes() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(o.vals[k])
	}
	b.WriteByte('}')
	var out bytes.Buffer
	if err := json.Indent(&out, b.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// hookEntry is one element of an event's array: {"matcher"?, "hooks":[...]}.
type hookEntry struct {
	Matcher string `json:"matcher,omitempty"`
	Hooks   []struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	} `json:"hooks"`
}

func (e hookEntry) ours() bool {
	for _, h := range e.Hooks {
		if strings.Contains(h.Command, hookMarker) && strings.Contains(h.Command, "--client claude-code") {
			return true
		}
	}
	return false
}

func (e hookEntry) legacy() bool {
	for _, h := range e.Hooks {
		if strings.Contains(h.Command, legacyArchive) {
			return true
		}
	}
	return false
}

// editHooks applies fn to each event's entries and writes the result, or only
// describes it on a dry run. A backup of the original is kept next to the file.
func editHooks(path string, dryRun bool, fn func(event string, entries []json.RawMessage) ([]json.RawMessage, []string)) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	root, err := parseObject(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	hooks, err := parseObject(root.vals["hooks"])
	if err != nil {
		return "", fmt.Errorf("%s: hooks: %w", path, err)
	}
	var notes []string
	for _, event := range hookEvents {
		var entries []json.RawMessage
		if v, ok := hooks.vals[event]; ok {
			if err := json.Unmarshal(v, &entries); err != nil {
				return "", fmt.Errorf("%s: hooks.%s: %w", path, event, err)
			}
		}
		updated, note := fn(event, entries)
		notes = append(notes, note...)
		if len(updated) == 0 {
			hooks.remove(event)
			continue
		}
		b, _ := json.Marshal(updated)
		hooks.set(event, b)
	}
	if len(hooks.keys) == 0 {
		root.remove("hooks")
	} else {
		hb, err := hooks.bytes()
		if err != nil {
			return "", err
		}
		root.set("hooks", json.RawMessage(bytes.TrimSpace(hb)))
	}
	if len(notes) == 0 {
		return path + ": nothing to change", nil
	}
	out, err := root.bytes()
	if err != nil {
		return "", err
	}
	summary := path + ":\n  " + strings.Join(notes, "\n  ")
	if dryRun {
		return "Dry run, nothing written. " + summary, nil
	}
	if len(raw) > 0 {
		backup := fmt.Sprintf("%s.bak-cortexiq-hook-%s", path, time.Now().Format("20060102T150405"))
		if err := os.WriteFile(backup, raw, 0o600); err != nil {
			return "", err
		}
		summary += "\n  backup: " + backup
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	tmp := path + ".tmp-cortexiq"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return summary, nil
}

func decodeEntry(raw json.RawMessage) hookEntry {
	var e hookEntry
	_ = json.Unmarshal(raw, &e)
	return e
}

// installClaudeHooks adds the sweep to each event, once, and replaces the
// Node trial hook where it finds it. Everything else in the file stays.
func installClaudeHooks(path, command string, dryRun bool) (string, error) {
	cmdJSON, _ := json.Marshal(command)
	entry := json.RawMessage(fmt.Sprintf(`{"hooks":[{"type":"command","command":%s,"timeout":15}]}`, cmdJSON))
	return editHooks(path, dryRun, func(event string, entries []json.RawMessage) ([]json.RawMessage, []string) {
		var out []json.RawMessage
		var notes []string
		have := false
		for _, raw := range entries {
			e := decodeEntry(raw)
			switch {
			case e.legacy():
				notes = append(notes, event+": replaced the "+legacyArchive+" trial hook")
				if !have {
					out = append(out, entry)
					have = true
				}
			case e.ours():
				if have {
					notes = append(notes, event+": removed a duplicate entry")
					continue
				}
				have = true
				if !bytes.Contains(raw, cmdJSON[1:len(cmdJSON)-1]) {
					notes = append(notes, event+": updated the command")
					out = append(out, entry)
				} else {
					out = append(out, raw)
				}
			default:
				out = append(out, raw)
			}
		}
		if !have {
			out = append(out, entry)
			notes = append(notes, event+": added")
		}
		return out, notes
	})
}

// uninstallClaudeHooks removes the entries installClaudeHooks added.
func uninstallClaudeHooks(path string, dryRun bool) (string, error) {
	return editHooks(path, dryRun, func(event string, entries []json.RawMessage) ([]json.RawMessage, []string) {
		var out []json.RawMessage
		var notes []string
		for _, raw := range entries {
			if decodeEntry(raw).ours() {
				notes = append(notes, event+": removed")
				continue
			}
			out = append(out, raw)
		}
		return out, notes
	})
}
