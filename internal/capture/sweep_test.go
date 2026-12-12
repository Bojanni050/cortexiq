package capture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakePoster struct {
	posts     []Episode
	namespace []string
	// refuse, when set, decides the answer for the n-th remember call (1-based).
	refuse func(n int, e Episode) (Result, error)
	calls  int
	known  map[string]bool // namespaces that exist; nil means all do
}

func (f *fakePoster) Post(_ context.Context, route string, body any) (Result, error) {
	if route == "/api/v1/namespaces" {
		m := body.(map[string]string)
		f.namespace = append(f.namespace, m["slug"])
		if f.known != nil {
			f.known[m["slug"]] = true
		}
		return Result{OK: true, Status: 201}, nil
	}
	e := body.(Episode)
	f.calls++
	if f.known != nil && !f.known[e.Namespace] {
		return Result{Status: 400, Err: "namespace not found"}, nil
	}
	if f.refuse != nil {
		if r, err := f.refuse(f.calls, e); r.Status != 0 || err != nil {
			return r, err
		}
	}
	f.posts = append(f.posts, e)
	return Result{OK: true, Status: 201}, nil
}

func setup(t *testing.T, lines ...string) (dir, transcript string) {
	t.Helper()
	dir = t.TempDir()
	if err := SaveConfig(dir, Config{Enabled: true, Allow: []string{"/work/"}}); err != nil {
		t.Fatal(err)
	}
	transcript = filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, transcript
}

func turn(id, q, a string) []string {
	return []string{
		`{"type":"user","uuid":"` + id + `","timestamp":"2026-12-12T10:00:00Z","message":{"content":"` + q + `"}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"` + a + `"}]}}`,
	}
}

func opts(dir, tr string, p Poster) SweepOptions {
	return SweepOptions{Dir: dir, Transcript: tr, Session: "S1", Cwd: "/work/app", Poster: p}
}

func TestSweepSendsOnceAndOnlyChanges(t *testing.T) {
	dir, tr := setup(t, append(turn("u1", "een", "antwoord een"), turn("u2", "twee", "antwoord twee")...)...)
	p := &fakePoster{}
	res, err := Sweep(context.Background(), opts(dir, tr, p))
	if err != nil || res.Stored != 2 || len(p.posts) != 2 {
		t.Fatalf("first sweep: %+v err=%v posts=%d", res, err, len(p.posts))
	}
	res, _ = Sweep(context.Background(), opts(dir, tr, p))
	if res.Stored != 0 || len(p.posts) != 2 {
		t.Fatalf("second sweep re-sent: %+v posts=%d", res, len(p.posts))
	}
	// The answer to turn two grows: only that episode goes again, as a supersede.
	f, _ := os.OpenFile(tr, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString(`{"type":"assistant","message":{"content":[{"type":"text","text":"en nog iets"}]}}` + "\n")
	f.Close()
	res, _ = Sweep(context.Background(), opts(dir, tr, p))
	if res.Stored != 1 || len(p.posts) != 3 || p.posts[2].ExternalKey != "cc:S1:u2:0" || !p.posts[2].Supersedes {
		t.Fatalf("grown turn: %+v posts=%d last=%+v", res, len(p.posts), p.posts[len(p.posts)-1])
	}
}

func TestSweepStopsAtRefusalAndResumes(t *testing.T) {
	dir, tr := setup(t, append(append(turn("u1", "een", "a1"), turn("u2", "twee", "a2")...), turn("u3", "drie", "a3")...)...)
	p := &fakePoster{refuse: func(n int, _ Episode) (Result, error) {
		if n == 2 {
			return Result{Status: 500, Err: "kapot"}, nil
		}
		return Result{}, nil
	}}
	res, err := Sweep(context.Background(), opts(dir, tr, p))
	if err != nil || res.Stored != 1 || !strings.HasPrefix(res.Failed, "500 kapot") {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	p.refuse = nil
	res, _ = Sweep(context.Background(), opts(dir, tr, p))
	if res.Stored != 2 || res.Failed != "" {
		t.Fatalf("resume: %+v", res)
	}
	keys := []string{}
	for _, e := range p.posts {
		keys = append(keys, e.ExternalKey)
	}
	if strings.Join(keys, ",") != "cc:S1:u1:0,cc:S1:u2:0,cc:S1:u3:0" {
		t.Errorf("sent %v, want each turn once in order", keys)
	}
}

func TestSweepCreatesMissingNamespaceOnce(t *testing.T) {
	dir, tr := setup(t, turn("u1", "een", "a1")...)
	p := &fakePoster{known: map[string]bool{}}
	res, err := Sweep(context.Background(), opts(dir, tr, p))
	if err != nil || res.Stored != 1 || len(p.namespace) != 1 || p.namespace[0] != "/archief/claude-code/app" {
		t.Fatalf("res=%+v err=%v ns=%v", res, err, p.namespace)
	}
}

func TestSweepNetworkErrorKeepsStateAndLogs(t *testing.T) {
	dir, tr := setup(t, turn("u1", "een", "a1")...)
	p := &fakePoster{refuse: func(int, Episode) (Result, error) { return Result{}, errors.New("connection refused") }}
	res, err := Sweep(context.Background(), opts(dir, tr, p))
	if err != nil || res.Stored != 0 || res.Failed != "connection refused" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "state", "S1.json")); statErr == nil {
		t.Error("state written although nothing was acknowledged")
	}
	log, _ := os.ReadFile(filepath.Join(dir, "log.txt"))
	if !strings.Contains(string(log), "app opgeslagen=0 fout=connection refused") {
		t.Errorf("log = %q", log)
	}
}

func TestSweepDoesNothingWhenDisabledOrOutsideAllowList(t *testing.T) {
	dir, tr := setup(t, turn("u1", "een", "a1")...)
	p := &fakePoster{}
	o := opts(dir, tr, p)
	o.Cwd = "/elders/app"
	if res, err := Sweep(context.Background(), o); err != nil || res.Stored != 0 || len(p.posts) != 0 {
		t.Fatalf("outside allow list: %+v %v", res, err)
	}
	_ = SaveConfig(dir, Config{Enabled: false, Allow: []string{"/work/"}})
	if res, _ := Sweep(context.Background(), opts(dir, tr, p)); res.Stored != 0 || len(p.posts) != 0 {
		t.Fatalf("disabled: %+v", res)
	}
	empty := t.TempDir() // no config.json at all
	if res, err := Sweep(context.Background(), opts(empty, tr, p)); err != nil || res.Stored != 0 {
		t.Fatalf("no config: %+v %v", res, err)
	}
}

func TestSweepMissingTranscriptIsQuiet(t *testing.T) {
	dir, _ := setup(t, turn("u1", "een", "a1")...)
	res, err := Sweep(context.Background(), opts(dir, filepath.Join(dir, "bestaat-niet.jsonl"), &fakePoster{}))
	if err != nil || res.Stored != 0 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestSweepDryRunPrintsAndSendsNothing(t *testing.T) {
	dir, tr := setup(t, turn("u1", "een", "a1")...)
	p := &fakePoster{}
	var out bytes.Buffer
	o := opts(dir, tr, p)
	o.DryRun = &out
	if _, err := Sweep(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	var e Episode
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &e); err != nil || e.ExternalKey != "cc:S1:u1:0" {
		t.Fatalf("dry run output %q err=%v", out.String(), err)
	}
	if len(p.posts) != 0 {
		t.Error("dry run sent something")
	}
	if _, err := os.Stat(filepath.Join(dir, "state")); err == nil {
		t.Error("dry run wrote state")
	}
}

func TestParseHookInput(t *testing.T) {
	in, ok := ParseHookInput(strings.NewReader(`{"session_id":"s","transcript_path":"/t.jsonl","cwd":"/c","hook_event_name":"Stop"}`))
	if !ok || in.SessionID != "s" || in.Cwd != "/c" {
		t.Fatalf("%+v %v", in, ok)
	}
	for _, bad := range []string{`{"session_id":"s","transcript_path":"/t","agent_id":"sub"}`, `{"session_id":"s"}`, `kapot`, ``} {
		if _, ok := ParseHookInput(strings.NewReader(bad)); ok {
			t.Errorf("%q should not be captured", bad)
		}
	}
}

func TestReadHookInputSeparatesUnreadableFromSkipped(t *testing.T) {
	for _, bad := range []string{`kapot`, ``, `{"session_id":"s","transcript_`} {
		if _, ok, err := ReadHookInput(strings.NewReader(bad)); ok || err == nil {
			t.Errorf("%q: want unreadable (ok=false, err set), got ok=%v err=%v", bad, ok, err)
		}
	}
	for _, skip := range []string{`{"session_id":"s","transcript_path":"/t","agent_id":"sub"}`, `{"session_id":"s"}`} {
		if _, ok, err := ReadHookInput(strings.NewReader(skip)); ok || err != nil {
			t.Errorf("%q: want a quiet skip (ok=false, err nil), got ok=%v err=%v", skip, ok, err)
		}
	}
	if _, ok, err := ReadHookInput(strings.NewReader(`{"session_id":"s","transcript_path":"/t.jsonl"}`)); !ok || err != nil {
		t.Errorf("valid payload: ok=%v err=%v", ok, err)
	}
}

func TestReadHookInputIgnoresUTF8BOM(t *testing.T) {
	body := `{"session_id":"s","transcript_path":"/t.jsonl"}`
	in, ok, err := ReadHookInput(strings.NewReader("\xEF\xBB\xBF" + body))
	if !ok || err != nil || in.SessionID != "s" {
		t.Fatalf("with BOM: %+v ok=%v err=%v", in, ok, err)
	}
	// A BOM in front of garbage is still unreadable, and a short input must not panic.
	for _, bad := range []string{"\xEF\xBB\xBFkapot", "\xEF\xBB", "\xEF\xBB\xBF"} {
		if _, ok, err := ReadHookInput(strings.NewReader(bad)); ok || err == nil {
			t.Errorf("%q: want unreadable, got ok=%v err=%v", bad, ok, err)
		}
	}
}

func TestAPISettingsPrecedence(t *testing.T) {
	t.Setenv("HERMES_HOME", t.TempDir())
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CORTEXIQ_API_URL", "")
	t.Setenv("CORTEXIQ_API_TOKEN", "")
	if _, _, err := APISettings(Config{}); err == nil {
		t.Fatal("expected an error with nothing configured")
	}
	_ = os.WriteFile(filepath.Join(os.Getenv("HERMES_HOME"), ".env"), []byte("CORTEXIQ_API_URL=\"https://oud/\"\nCORTEXIQ_API_TOKEN=legacy\n"), 0o600)
	u, tok, err := APISettings(Config{})
	if err != nil || u != "https://oud" || tok != "legacy" {
		t.Fatalf("legacy: %q %q %v", u, tok, err)
	}
	u, _, _ = APISettings(Config{APIURL: "https://uit-config"})
	if u != "https://uit-config" {
		t.Errorf("config url = %q", u)
	}
	t.Setenv("CORTEXIQ_API_URL", "https://uit-env/")
	t.Setenv("CORTEXIQ_API_TOKEN", "envtoken")
	u, tok, _ = APISettings(Config{APIURL: "https://uit-config"})
	if u != "https://uit-env" || tok != "envtoken" {
		t.Errorf("env must win: %q %q", u, tok)
	}
}

// filterPoster is a fakePoster that also answers the filter-mode question.
type filterPoster struct {
	fakePoster
	mode string
	err  error
	asks int
}

func (f *filterPoster) WriteFilterMode(context.Context) (string, error) {
	f.asks++
	return f.mode, f.err
}

func TestSweepRefusesWhenServerFilterIsOff(t *testing.T) {
	dir, tr := setup(t, turn("u1", "vraag", "antwoord")...)
	p := &filterPoster{mode: "off"}
	res, err := Sweep(context.Background(), opts(dir, tr, p))
	if err != nil || res.Stored != 0 || len(p.posts) != 0 || !strings.Contains(res.Failed, "write filter") {
		t.Fatalf("res=%+v err=%v posts=%d", res, err, len(p.posts))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "log.txt")); !strings.Contains(string(b), "fout=write filter") {
		t.Errorf("the refusal is not in the log: %q", b)
	}
}

func TestSweepSendsWhenFilterIsWarnStrictUnknownOrUnreachable(t *testing.T) {
	for name, p := range map[string]*filterPoster{
		"warn":         {mode: "warn"},
		"strict":       {mode: "strict"},
		"niet gemeld":  {mode: ""},
		"onbereikbaar": {err: errors.New("connection refused")},
	} {
		dir, tr := setup(t, turn("u1", "vraag", "antwoord")...)
		res, err := Sweep(context.Background(), opts(dir, tr, p))
		if err != nil || res.Stored != 1 || len(p.posts) != 1 {
			t.Errorf("%s: res=%+v err=%v posts=%d", name, res, err, len(p.posts))
		}
	}
}

func TestSweepAsksTheFilterOncePerPassAndOnlyWhenSending(t *testing.T) {
	dir, tr := setup(t, append(turn("u1", "een", "a"), turn("u2", "twee", "b")...)...)
	p := &filterPoster{mode: "warn"}
	if _, err := Sweep(context.Background(), opts(dir, tr, p)); err != nil || len(p.posts) != 2 || p.asks != 1 {
		t.Fatalf("first pass: posts=%d asks=%d err=%v", len(p.posts), p.asks, err)
	}
	if _, err := Sweep(context.Background(), opts(dir, tr, p)); err != nil || p.asks != 1 {
		t.Fatalf("a pass with nothing to send must not ask: asks=%d err=%v", p.asks, err)
	}
}
