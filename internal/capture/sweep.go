package capture

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Poster sends one JSON body to the server. *Client is the real one.
type Poster interface {
	Post(ctx context.Context, route string, body any) (Result, error)
}

// Result is how the server answered.
type Result struct {
	OK     bool
	Status int
	Err    string // the server's error text, when it gave one
	// Skipped reports a 200 answer in which the server refused the write as
	// not-a-memory (social closer) or filtered it as noise. OK is true then,
	// but nothing was stored, so callers must not count it as saved.
	Skipped bool
	Reason  string
}

// Client talks to the REST API with a bearer token.
type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

// Post sends body as JSON. A non-2xx answer is a Result, not an error: the
// caller decides what a refusal means.
func (c *Client) Post(ctx context.Context, route string, body any) (Result, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+route, bytes.NewReader(b))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	var answer struct {
		Error   string `json:"error"`
		Skipped bool   `json:"skipped"`
		Reason  string `json:"reason"`
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	_ = json.Unmarshal(data, &answer)
	return Result{
		OK:      resp.StatusCode >= 200 && resp.StatusCode < 300,
		Status:  resp.StatusCode,
		Err:     answer.Error,
		Skipped: answer.Skipped,
		Reason:  answer.Reason,
	}, nil
}

// PostEpisode sends one episode to the server, creating the target namespace
// first when the server does not know it yet. The caller still decides what
// the Result means: a refused or skipped write is a Result, not an error.
func PostEpisode(ctx context.Context, c *Client, ep Episode) (Result, error) {
	r, err := c.Post(ctx, "/api/v1/remember", ep)
	if err != nil {
		return Result{}, err
	}
	if !r.OK && namespaceMissing.MatchString(r.Err) {
		if _, err := c.Post(ctx, "/api/v1/namespaces", map[string]string{"slug": ep.Namespace, "name": ep.Namespace}); err != nil {
			return Result{}, err
		}
		r, err = c.Post(ctx, "/api/v1/remember", ep)
		if err != nil {
			return Result{}, err
		}
	}
	return r, nil
}

// SweepOptions says which transcript to read and where to send it.
type SweepOptions struct {
	Dir        string // config, state and log folder
	Transcript string
	Session    string
	Cwd        string
	Poster     Poster
	// DryRun, when set, receives one JSON line per episode and nothing is
	// sent or remembered.
	DryRun io.Writer
	// LockWait is how long to wait for another sweep of the same session; zero
	// means two minutes.
	LockWait time.Duration
}

// SweepResult reports one pass.
type SweepResult struct {
	Stored  int
	Skipped int // transcript lines the parser could not read
	Failed  string
}

var namespaceMissing = regexp.MustCompile(`(?i)namespace not found`)

// Sweep reads the transcript, builds the episodes and sends those the server
// has not acknowledged yet. State advances only for episodes the server
// accepted; the first refusal stops the pass and the rest is retried next time.
func Sweep(ctx context.Context, o SweepOptions) (SweepResult, error) {
	cfg, err := LoadConfig(o.Dir)
	if err != nil {
		return SweepResult{}, err
	}
	if !cfg.Enabled || !Allowed(o.Cwd, cfg) {
		return SweepResult{}, nil
	}
	if o.DryRun == nil {
		// One sweep per session at a time, and the transcript is read only after
		// the lock is held, so the sweep that goes second sees the newest turns
		// and the first one's state.
		wait := o.LockWait
		if wait <= 0 {
			wait = defaultLockWait
		}
		unlock, err := lockSession(ctx, filepath.Join(o.Dir, "state", safeName(o.Session)+".lock"), wait)
		if err != nil {
			Log(o.Dir, fmt.Sprintf("%s opgeslagen=0 fout=lock: %v", Slug(o.Cwd), err))
			return SweepResult{Failed: "lock: " + err.Error()}, nil
		}
		defer unlock()
	}
	f, err := os.Open(o.Transcript)
	if errors.Is(err, os.ErrNotExist) {
		return SweepResult{}, nil // a new session has no transcript yet
	}
	if err != nil {
		return SweepResult{}, err
	}
	defer f.Close()
	turns, skipped, err := ParseTurns(f)
	if err != nil {
		return SweepResult{Skipped: skipped}, err
	}
	episodes := BuildEpisodes(turns, o.Session, o.Cwd, cfg)

	if o.DryRun != nil {
		enc := json.NewEncoder(o.DryRun)
		for _, e := range episodes {
			if err := enc.Encode(e); err != nil {
				return SweepResult{Skipped: skipped}, err
			}
		}
		return SweepResult{Skipped: skipped}, nil
	}

	statePath := filepath.Join(o.Dir, "state", safeName(o.Session)+".json")
	state := loadState(statePath)
	res := SweepResult{Skipped: skipped}
	checked := false // the filter mode is asked once per pass, and only when something is to be sent
	for _, e := range episodes {
		if state[e.ExternalKey] == e.Hash() {
			continue
		}
		if !checked {
			checked = true
			if refused, note := filterRefuses(ctx, o.Poster); refused {
				res.Failed = note
				break
			}
		}
		r, err := o.Poster.Post(ctx, "/api/v1/remember", e)
		if err != nil {
			res.Failed = err.Error()
			break
		}
		if !r.OK && namespaceMissing.MatchString(r.Err) {
			if _, err := o.Poster.Post(ctx, "/api/v1/namespaces", map[string]string{"slug": e.Namespace, "name": e.Namespace}); err == nil {
				r, err = o.Poster.Post(ctx, "/api/v1/remember", e)
				if err != nil {
					res.Failed = err.Error()
					break
				}
			}
		}
		if !r.OK {
			res.Failed = fmt.Sprintf("%d %s", r.Status, truncate(r.Err, 160))
			break // the rest comes round again on the next sweep
		}
		state[e.ExternalKey] = e.Hash()
		res.Stored++
	}
	if res.Stored > 0 {
		if err := saveState(statePath, state); err != nil {
			return res, err
		}
	}
	if res.Stored > 0 || res.Failed != "" || res.Skipped > 0 {
		Log(o.Dir, fmt.Sprintf("%s opgeslagen=%d%s%s", Slug(o.Cwd), res.Stored,
			ifNonEmpty(res.Skipped > 0, fmt.Sprintf(" regels-overgeslagen=%d", res.Skipped)),
			ifNonEmpty(res.Failed != "", " fout="+res.Failed)))
	}
	return res, nil
}

func ifNonEmpty(cond bool, s string) string {
	if cond {
		return s
	}
	return ""
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// safeName keeps a session id usable as a file name.
func safeName(s string) string {
	s = regexp.MustCompile(`[^A-Za-z0-9_.-]+`).ReplaceAllString(s, "_")
	if s == "" || strings.Trim(s, ".") == "" {
		return "onbekend"
	}
	return s
}

func loadState(path string) map[string]string {
	state := map[string]string{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &state)
	}
	return state
}

func saveState(path string, state map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

// Log appends one line to log.txt, and starts a fresh file past 1 MiB. It never
// fails the caller: a hook that cannot write its log must still stay silent.
func Log(dir, line string) {
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "log.txt")
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), line)
}

// HookInput is what Claude Code sends a hook on stdin.
type HookInput struct {
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
	Cwd            string `json:"cwd"`
	HookEventName  string `json:"hook_event_name"`
	AgentID        string `json:"agent_id"`
	// Source is how a SessionStart began: startup, resume, clear, compact, fork.
	Source string `json:"source"`
}

// ParseHookInput reads the hook's stdin. Sub-agent runs (agent_id set) and
// events without a transcript are not captured: ok is false for them.
func ParseHookInput(r io.Reader) (in HookInput, ok bool) {
	in, ok, _ = ReadHookInput(r)
	return in, ok
}

// ReadHookInput is ParseHookInput that also says why stdin was unreadable. err
// is set only when the payload could not be decoded (empty, truncated, not
// JSON): that is a hook that never captures, and the caller should log it. A
// sub-agent run or an event without a transcript is a normal skip: ok false,
// err nil. A leading UTF-8 byte order mark is ignored. The error never carries
// the payload text.
func ReadHookInput(r io.Reader) (in HookInput, ok bool, err error) {
	br := bufio.NewReader(io.LimitReader(r, 1<<20))
	// Windows PowerShell 5.1 puts a UTF-8 BOM before piped text and the JSON
	// decoder refuses it; Claude Code sends none, so only a hand-run hook has one.
	if b, _ := br.Peek(3); bytes.Equal(b, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = br.Discard(3)
	}
	if err := json.NewDecoder(br).Decode(&in); err != nil {
		return HookInput{}, false, err
	}
	return in, in.TranscriptPath != "" && in.AgentID == "" && in.SessionID != "", nil
}
