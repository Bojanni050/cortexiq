package capture

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is ~/.claude/cortexiq-archive/config.json, the file the Node hook read.
type Config struct {
	Enabled bool `json:"enabled"`
	// Since leaves out turns before this RFC 3339 instant; empty means no limit.
	Since string `json:"since"`
	// Allow lists project roots to capture; empty captures nothing.
	Allow []string `json:"allow"`
	// AllowAll captures every project, ignoring the Allow list. It is an
	// explicit opt-in: the default stays inert so nothing is stored until
	// someone chooses. Exclude and SkipTerms still apply.
	AllowAll bool `json:"allowAll,omitempty"`
	// Exclude lists path parts that veto an allowed project.
	Exclude []string `json:"exclude"`
	// SkipTerms drops a turn whose text contains one of them, case-insensitive.
	SkipTerms []string `json:"skipTerms"`
	// APIURL is where the REST API listens, when $CORTEXIQ_API_URL is not set.
	APIURL string `json:"apiUrl,omitempty"`
	// CaptureAssistant switches the assistant's text on or off; unset means on.
	// $CORTEXIQ_CAPTURE_ASSISTANT overrides it.
	CaptureAssistant *bool `json:"captureAssistant,omitempty"`
	// InjectContext switches the SessionStart memory injection on or off; unset
	// means on. $CORTEXIQ_INJECT_CONTEXT overrides it.
	InjectContext *bool `json:"injectContext,omitempty"`
}

// AssistantClipRunes is how much of an answer is kept. Decisions sit in the
// assistant's text, but a long answer is mostly tool narration and code, so the
// head is kept and the cut is marked.
const AssistantClipRunes = 4000

// AssistantEnabled says whether the assistant's text is captured: the
// environment variable CORTEXIQ_CAPTURE_ASSISTANT first, then config.json,
// default on. A value that is not a boolean counts as not set.
func AssistantEnabled(cfg Config) bool {
	if v, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("CORTEXIQ_CAPTURE_ASSISTANT"))); err == nil {
		return v
	}
	if cfg.CaptureAssistant != nil {
		return *cfg.CaptureAssistant
	}
	return true
}

// Dir is where config, state and log live: $CORTEXIQ_ARCHIVE_HOME, else
// ~/.claude/cortexiq-archive.
func Dir() (string, error) {
	if d := os.Getenv("CORTEXIQ_ARCHIVE_HOME"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "cortexiq-archive"), nil
}

// LoadConfig reads config.json. A missing file is a disabled capture, not an
// error: nothing is stored until someone has chosen which projects to capture.
func LoadConfig(dir string) (Config, error) {
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("config.json: %w", err)
	}
	return cfg, nil
}

// SaveConfig writes config.json, creating the directory.
func SaveConfig(dir string, cfg Config) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "config.json"), append(b, '\n'))
}

// APISettings finds the REST API's URL and token. The token comes from the
// environment or from a Hermes .env file (the Node hook read the latter and
// nothing else), and is never written anywhere by this package.
func APISettings(cfg Config) (url, token string, err error) {
	url = os.Getenv("CORTEXIQ_API_URL")
	token = os.Getenv("CORTEXIQ_API_TOKEN")
	if url == "" {
		url = cfg.APIURL
	}
	if url == "" || token == "" {
		legacy := readLegacyEnv()
		if url == "" {
			url = legacy["CORTEXIQ_API_URL"]
		}
		if token == "" {
			token = legacy["CORTEXIQ_API_TOKEN"]
		}
	}
	switch {
	case url == "":
		return "", "", errors.New("no API URL: set $CORTEXIQ_API_URL or apiUrl in config.json")
	case token == "":
		return "", "", errors.New("no API token: set $CORTEXIQ_API_TOKEN")
	}
	return strings.TrimRight(url, "/"), token, nil
}

// readLegacyEnv reads KEY=VALUE lines from the first Hermes .env that exists.
func readLegacyEnv() map[string]string {
	var candidates []string
	if h := os.Getenv("HERMES_HOME"); h != "" {
		candidates = append(candidates, filepath.Join(h, ".env"))
	}
	if l := os.Getenv("LOCALAPPDATA"); l != "" {
		candidates = append(candidates, filepath.Join(l, "hermes", ".env"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".hermes", ".env"))
	}
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		out := map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			line = strings.TrimSpace(line)
			k, v, ok := strings.Cut(line, "=")
			if !ok || strings.HasPrefix(line, "#") {
				continue
			}
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
		return out
	}
	return nil
}

// writeAtomic writes through a temp file in the same folder, so a reader never
// sees half a file and a crash leaves the old one.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
