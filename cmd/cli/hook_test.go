package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/capture"
)

const realisticSettings = `{
  "permissions": {"allow": ["Bash(ls:*)"]},
  "hooks": {
    "Stop": [
      {"hooks": [{"type": "command", "command": "node ~/.claude/hooks/require-remember.js", "timeout": 15}]},
      {"hooks": [{"type": "command", "command": "node ~/.claude/hooks/cortexiq-archive.js", "timeout": 15}]},
      {"hooks": [{"type": "command", "command": "node design-deep-pass.js"}]}
    ],
    "SessionStart": [
      {"matcher": "startup", "hooks": [{"type": "command", "command": "bash claude-ads-python-path.sh"}]}
    ]
  },
  "theme": "dark"
}
`

func writeSettings(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func commandsOf(t *testing.T, path, event string) []string {
	t.Helper()
	raw, _ := os.ReadFile(path)
	var doc struct {
		Hooks map[string][]hookEntry `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("settings is no longer valid JSON: %v\n%s", err, raw)
	}
	var out []string
	for _, e := range doc.Hooks[event] {
		for _, h := range e.Hooks {
			out = append(out, h.Command)
		}
	}
	return out
}

const testCmd = `"C:/bin/cortexiq.exe" hook run --client claude-code`

func TestInstallReplacesTrialAndKeepsTheRest(t *testing.T) {
	p := writeSettings(t, realisticSettings)
	report, err := installClaudeHooks(p, testCmd, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "replaced the cortexiq-archive.js trial hook") || !strings.Contains(report, "backup:") {
		t.Errorf("report = %s", report)
	}
	stop := commandsOf(t, p, "Stop")
	want := []string{"node ~/.claude/hooks/require-remember.js", testCmd, "node design-deep-pass.js"}
	if strings.Join(stop, "|") != strings.Join(want, "|") {
		t.Errorf("Stop = %q, want %q (trial replaced in place, others untouched, same order)", stop, want)
	}
	for _, ev := range []string{"PreCompact", "SessionStart"} {
		if !contains(commandsOf(t, p, ev), testCmd) {
			t.Errorf("%s misses the hook", ev)
		}
	}
	if !contains(commandsOf(t, p, "SessionStart"), "bash claude-ads-python-path.sh") {
		t.Error("the existing SessionStart hook was lost")
	}
	raw, _ := os.ReadFile(p)
	for _, key := range []string{`"permissions"`, `"theme": "dark"`, `"matcher": "startup"`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("settings lost %s:\n%s", key, raw)
		}
	}
	if strings.Index(string(raw), `"permissions"`) > strings.Index(string(raw), `"hooks"`) || strings.Index(string(raw), `"hooks"`) > strings.Index(string(raw), `"theme"`) {
		t.Error("top-level key order changed")
	}
	backups, _ := filepath.Glob(p + ".bak-cortexiq-hook-*")
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if b, _ := os.ReadFile(backups[0]); string(b) != realisticSettings {
		t.Error("backup differs from the original")
	}
}

func TestInstallIsIdempotent(t *testing.T) {
	p := writeSettings(t, realisticSettings)
	if _, err := installClaudeHooks(p, testCmd, false); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(p)
	report, err := installClaudeHooks(p, testCmd, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(report, "nothing to change") {
		t.Errorf("second install reported %q", report)
	}
	second, _ := os.ReadFile(p)
	if string(first) != string(second) {
		t.Error("second install changed the file")
	}
	if n := countOf(commandsOf(t, p, "Stop"), testCmd); n != 1 {
		t.Errorf("hook present %d times", n)
	}
}

func TestInstallUpdatesMovedBinary(t *testing.T) {
	p := writeSettings(t, realisticSettings)
	_, _ = installClaudeHooks(p, testCmd, false)
	moved := `"D:/tools/cortexiq.exe" hook run --client claude-code`
	if _, err := installClaudeHooks(p, moved, false); err != nil {
		t.Fatal(err)
	}
	stop := commandsOf(t, p, "Stop")
	if !contains(stop, moved) || contains(stop, testCmd) {
		t.Errorf("Stop = %q", stop)
	}
}

func TestInstallDryRunWritesNothing(t *testing.T) {
	p := writeSettings(t, realisticSettings)
	report, err := installClaudeHooks(p, testCmd, true)
	if err != nil || !strings.Contains(report, "Dry run") {
		t.Fatalf("%q %v", report, err)
	}
	if b, _ := os.ReadFile(p); string(b) != realisticSettings {
		t.Error("dry run changed the file")
	}
	if m, _ := filepath.Glob(p + ".*"); len(m) != 0 {
		t.Errorf("dry run left %v", m)
	}
}

func TestInstallCreatesMissingFileAndUninstallRemovesOnlyOurs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nieuw", "settings.json")
	if _, err := installClaudeHooks(p, testCmd, false); err != nil {
		t.Fatal(err)
	}
	if !contains(commandsOf(t, p, "Stop"), testCmd) {
		t.Fatal("not installed in a fresh file")
	}
	if _, err := uninstallClaudeHooks(p, false); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(p); strings.Contains(string(raw), "hook run") || strings.Contains(string(raw), `"hooks"`) {
		t.Errorf("uninstall left hooks behind:\n%s", raw)
	}

	q := writeSettings(t, realisticSettings)
	_, _ = installClaudeHooks(q, testCmd, false)
	if _, err := uninstallClaudeHooks(q, false); err != nil {
		t.Fatal(err)
	}
	stop := commandsOf(t, q, "Stop")
	if contains(stop, testCmd) || !contains(stop, "node ~/.claude/hooks/require-remember.js") || !contains(stop, "node design-deep-pass.js") {
		t.Errorf("Stop after uninstall = %q", stop)
	}
}

func TestInstallRefusesFileThatIsNotAnObject(t *testing.T) {
	p := writeSettings(t, `[1,2]`)
	if _, err := installClaudeHooks(p, testCmd, false); err == nil {
		t.Fatal("expected an error")
	}
	if b, _ := os.ReadFile(p); string(b) != `[1,2]` {
		t.Error("file was touched")
	}
}

func TestHookCommandQuotesAndUsesSlashes(t *testing.T) {
	got := hookCommand(`C:\Program Files\cortexiq\cortexiq.exe`)
	if got != `"C:/Program Files/cortexiq/cortexiq.exe" hook run --client claude-code` && !strings.Contains(got, "Program Files") {
		t.Errorf("got %q", got)
	}
	if strings.Contains(got, `\`) && filepath.Separator == '\\' {
		t.Errorf("backslashes survive in %q", got)
	}
}

func contains(list []string, s string) bool { return countOf(list, s) > 0 }
func countOf(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

func TestHookRunLogsUnreadablePayloadAndStaysQuiet(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CORTEXIQ_ARCHIVE_HOME", dir)
	run := func(stdin string) {
		t.Helper()
		f := filepath.Join(t.TempDir(), "stdin")
		if err := os.WriteFile(f, []byte(stdin), 0o600); err != nil {
			t.Fatal(err)
		}
		in, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
		old := os.Stdin
		os.Stdin = in
		defer func() { os.Stdin = old }()
		if err := hookRunCmd(context.Background(), nil); err != nil {
			t.Fatalf("a hook must never fail: %v", err)
		}
	}
	logText := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "log.txt"))
		return string(b)
	}

	run("kapot")
	if got := logText(); !strings.Contains(got, "fout=hook-payload onleesbaar") {
		t.Fatalf("unreadable payload left no log line: %q", got)
	}
	before := logText()
	run(`{"session_id":"s","transcript_path":"/t","agent_id":"sub"}`)
	if got := logText(); got != before {
		t.Fatalf("a sub-agent skip must stay silent, log grew: %q", got)
	}
}

func TestInjectContextAnswersOnlyForAllowedStartupAndCompact(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/facts") {
			_, _ = w.Write([]byte(`{"items":[{"content":"Een feit over het project."}]}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	t.Setenv("CORTEXIQ_ARCHIVE_HOME", dir)
	t.Setenv("CORTEXIQ_API_URL", srv.URL)
	t.Setenv("CORTEXIQ_API_TOKEN", "tok")
	t.Setenv("CORTEXIQ_INJECT_CONTEXT", "")
	if err := capture.SaveConfig(dir, capture.Config{Enabled: true, Allow: []string{"/work/"}}); err != nil {
		t.Fatal(err)
	}
	run := func(in capture.HookInput) string {
		var b bytes.Buffer
		injectContext(in, &b)
		return b.String()
	}

	out := run(capture.HookInput{HookEventName: "SessionStart", Source: "startup", SessionID: "S", Cwd: "/work/app"})
	var got struct {
		Hook struct {
			Name    string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Hook.Name != "SessionStart" || !strings.Contains(got.Hook.Context, "Een feit over het project.") {
		t.Fatalf("startup answer: %q err=%v", out, err)
	}
	for name, in := range map[string]capture.HookInput{
		"resume":      {Source: "resume", SessionID: "S", Cwd: "/work/app"},
		"not allowed": {Source: "startup", SessionID: "S", Cwd: "/elders/app"},
	} {
		if out := run(in); out != "" {
			t.Errorf("%s must stay silent, got %q", name, out)
		}
	}
	t.Setenv("CORTEXIQ_INJECT_CONTEXT", "false")
	if out := run(capture.HookInput{Source: "startup", SessionID: "S", Cwd: "/work/app"}); out != "" {
		t.Errorf("switched off must stay silent, got %q", out)
	}
	t.Setenv("CORTEXIQ_INJECT_CONTEXT", "")
	t.Setenv("CORTEXIQ_API_TOKEN", "fout")
	if out := run(capture.HookInput{Source: "startup", SessionID: "S", Cwd: "/work/app"}); out != "" {
		t.Errorf("a refused token must stay silent, got %q", out)
	}
}
