package capture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// The Vibe desktop app (Le Chat Desktop, Electron) does not fire the
// pre_agent/post_agent hooks reliably, so hook-based capture misses turns.
// What the app does write reliably is one directory per session under
// ~/.vibe/logs/session/unified/<session-id>/:
//
//   meta.json       project path, title, session times
//   chunks/*.json   arrays of entries; the conversation lives in the entries
//                   with type="message" and role="user" or role="assistant",
//                   grouped by turnId, text in content[].text
//   journal/        projection deltas (indices, not the conversation itself)
//
// This file reads that store directly, the same way the Claude Code sweep
// reads its transcript, so capture does not depend on the desktop app's hooks.

// VibeDesktopMeta is the part of meta.json the sweep needs.
type VibeDesktopMeta struct {
	SessionID       string `json:"session_id"`
	Title           string `json:"title"`
	RepositoryRoot  string `json:"repository_root"`
	OriginDirectory string `json:"origin_directory"`
	Environment     struct {
		WorkingDirectory string `json:"working_directory"`
	} `json:"environment"`
	Project struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	} `json:"project"`
}

// inboxNamespace collects sessions that have no real project. The desktop
// app runs those in a scratch directory (project.kind "none"), so there is
// no project path to build a namespace from and the allow list cannot match
// them. They are captured here instead of being dropped.
const inboxNamespace = "/archief/vibe/inbox"

// isScratch reports whether dir sits in the desktop app's scratch area.
func isScratch(dir string) bool {
	return strings.Contains(norm(dir), "/.vibe/scratch/")
}

// ProjectDir picks the real project path out of meta.json, preferring the
// repository root and falling back to the other directory fields.
func (m VibeDesktopMeta) ProjectDir() string {
	for _, d := range []string{m.RepositoryRoot, m.OriginDirectory, m.Environment.WorkingDirectory} {
		if d != "" {
			return d
		}
	}
	return ""
}

// vibeDesktopEntry is one entry in a chunks/*.json array. Only the message
// entries carry the conversation; the rest (reasoning, effect, checkpoint,
// callback) is harness bookkeeping and is ignored.
type vibeDesktopEntry struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Role      string `json:"role"`
	TurnID    string `json:"turnId"`
	CreatedAt int64  `json:"createdAt"` // Unix milliseconds
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

// text joins the text blocks of the entry content; other block types (tool
// calls, images) contribute nothing.
func (e vibeDesktopEntry) text() string {
	var parts []string
	for _, b := range e.Content {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// VibeDesktopSessionsDir is where the desktop app keeps its session stores.
func VibeDesktopSessionsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".vibe", "logs", "session", "unified"), nil
}

// ParseVibeDesktopSession reads one session directory and returns its turns.
// Turns are ordered by the user message time. Entries that are not readable
// messages are skipped and counted, so a format change shows up as skipped
// rather than as an empty archive.
func ParseVibeDesktopSession(sessionDir string) (meta VibeDesktopMeta, turns []Turn, skipped int, err error) {
	mb, err := os.ReadFile(filepath.Join(sessionDir, "meta.json"))
	if err != nil {
		return meta, nil, 0, err
	}
	if err := json.Unmarshal(mb, &meta); err != nil {
		return meta, nil, 0, fmt.Errorf("meta.json: %w", err)
	}

	chunkDir := filepath.Join(sessionDir, "chunks")
	files, err := filepath.Glob(filepath.Join(chunkDir, "*.json"))
	if err != nil {
		return meta, nil, 0, err
	}
	// Group message entries by turn, keeping every entry's text and time.
	type turnAcc struct {
		userAt  int64
		user    string
		answers []string
		ansAt   int64
	}
	byTurn := map[string]*turnAcc{}
	var order []string
	for _, f := range files {
		data, rerr := os.ReadFile(f)
		if rerr != nil {
			skipped++
			continue
		}
		var entries []vibeDesktopEntry
		if json.Unmarshal(data, &entries) != nil {
			skipped++
			continue
		}
		for _, e := range entries {
			if e.Type != "message" || e.TurnID == "" {
				continue
			}
			text := e.text()
			if text == "" {
				continue
			}
			acc, ok := byTurn[e.TurnID]
			if !ok {
				acc = &turnAcc{}
				byTurn[e.TurnID] = acc
				order = append(order, e.TurnID)
			}
			switch e.Role {
			case "user":
				if acc.user == "" {
					acc.user = text
					acc.userAt = e.CreatedAt
				}
			case "assistant":
				acc.answers = append(acc.answers, text)
				if e.CreatedAt > acc.ansAt {
					acc.ansAt = e.CreatedAt
				}
			}
		}
	}

	for _, turnID := range order {
		acc := byTurn[turnID]
		if acc.user == "" {
			continue
		}
		at := acc.userAt
		if at == 0 {
			at = acc.ansAt
		}
		ts := time.UnixMilli(at).UTC().Format(time.RFC3339)
		turns = append(turns, Turn{ID: turnID, At: ts, User: acc.user, Answer: acc.answers})
	}
	sort.Slice(turns, func(i, j int) bool { return turns[i].At < turns[j].At })
	return meta, turns, skipped, nil
}

// BuildVibeDesktopEpisodes turns parsed desktop turns into episodes under
// /archief/vibe/<project>. Unlike the hook path, the desktop store already
// separates user and assistant messages, so the turn is stored verbatim.
// Turns without an answer, older than cfg.Since, or containing a skip term
// are left out, as in the Claude Code sweep.
func BuildVibeDesktopEpisodes(turns []Turn, session, cwd string, cfg Config) []Episode {
	project := ProjectSlug(cwd)
	return buildVibeDesktopEpisodes(turns, session, project, "/archief/vibe/"+project, cfg)
}

func buildVibeDesktopEpisodes(turns []Turn, session, project, namespace string, cfg Config) []Episode {
	skip := make([]string, 0, len(cfg.SkipTerms))
	for _, t := range cfg.SkipTerms {
		skip = append(skip, strings.ToLower(t))
	}
	var out []Episode
	for _, turn := range turns {
		if len(turn.Answer) == 0 || turn.ID == "" || turn.At < cfg.Since {
			continue
		}
		// Injected memory is context, not conversation; a turn that is only
		// injected memory is dropped rather than stored.
		user := strings.TrimSpace(StripInjectedMemory(turn.User))
		answer := strings.TrimSpace(StripInjectedMemory(strings.Join(turn.Answer, "\n\n")))
		if user == "" || answer == "" {
			continue
		}
		lower := strings.ToLower("Gebruiker: " + user + "\n\nAssistent: " + answer)
		body := "Gebruiker: " + user + "\n\nAssistent: " + answer
		skipped := false
		for _, term := range skip {
			if term != "" && strings.Contains(lower, term) {
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		day := turn.At
		if len(day) > 10 {
			day = day[:10]
		}
		parts := chunk(Redact(body), MaxBytes-200)
		for i, part := range parts {
			label := ""
			if len(parts) > 1 {
				label = fmt.Sprintf(" (deel %d/%d)", i+1, len(parts))
			}
			out = append(out, Episode{
				Namespace:    namespace,
				Content:      fmt.Sprintf("Vibe, project %s, %s%s\n\n%s", project, day, label, part),
				ExternalKey:  fmt.Sprintf("vibe-desktop:%s:%s:%d", session, turn.ID, i),
				ExternalRefs: []string{"session:" + session, "turn:" + turn.ID},
				OccurredAt:   turn.At,
				Importance:   0.3,
				Tags:         []string{"sessie", "vibe"},
				Supersedes:   true,
			})
		}
	}
	return out
}

// VibeDesktopSweepOptions says where the session stores live and where to send.
type VibeDesktopSweepOptions struct {
	Dir    string // capture dir: config, state and log
	Root   string // the unified session store; defaults to VibeDesktopSessionsDir
	Poster Poster
	DryRun io.Writer
}

// SweepVibeDesktop reads every desktop session store once and sends the turns
// the server has not acknowledged yet. State advances only for episodes the
// server accepted, so a later sweep retries what failed and skips what landed.
func SweepVibeDesktop(ctx context.Context, o VibeDesktopSweepOptions) (stored, failed int, err error) {
	cfg, err := LoadConfig(o.Dir)
	if err != nil {
		return 0, 0, err
	}
	if !cfg.Enabled {
		return 0, 0, nil
	}
	// Serialise sweeps: session_start and session_end can fire close together
	// and each starts a background sweep. Without this lock they race on the
	// same external keys.
	unlock, err := lockSession(ctx, filepath.Join(o.Dir, "state", "vibe-desktop-sweep.lock"), defaultLockWait)
	if err != nil {
		return 0, 0, nil // another sweep is running; it will pick up the work
	}
	defer unlock()

	root := o.Root
	if root == "" {
		root, err = VibeDesktopSessionsDir()
		if err != nil {
			return 0, 0, err
		}
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sessionDir := filepath.Join(root, entry.Name())
		meta, turns, _, perr := ParseVibeDesktopSession(sessionDir)
		if perr != nil {
			Log(o.Dir, "vibe-desktop skip="+entry.Name()+" fout="+perr.Error())
			continue
		}
		// Sessions without a real project live in the app's scratch directory
		// and would never match the allow list; they go to the inbox namespace.
		// Sessions with a project are captured only when that project is allowed.
		cwd := meta.ProjectDir()
		project := "inbox"
		namespace := inboxNamespace
		if meta.Project.Kind != "none" && cwd != "" && !isScratch(cwd) {
			if !Allowed(cwd, cfg) {
				continue
			}
			project = ProjectSlug(cwd)
			namespace = "/archief/vibe/" + project
		} else {
			// Default-inert: without AllowAll or at least one configured Allow
			// root, inbox capture must stay off, and Exclude always vetoes.
			if !cfg.AllowAll && len(cfg.Allow) == 0 {
				continue
			}
			dirNorm := norm(cwd)
			excluded := false
			for _, part := range cfg.Exclude {
				if part != "" && strings.Contains(dirNorm, norm(part)) {
					excluded = true
					break
				}
			}
			if excluded {
				continue
			}
		}
		session := meta.SessionID
		if session == "" {
			session = entry.Name()
		}
		episodes := buildVibeDesktopEpisodes(turns, session, project, namespace, cfg)
		if len(episodes) == 0 {
			continue
		}

		statePath := filepath.Join(o.Dir, "state", "vibe-desktop-"+safeName(session)+".json")
		state := loadState(statePath)
		changed := false
		for _, ep := range episodes {
			if state[ep.ExternalKey] == ep.Hash() {
				continue
			}
			if o.DryRun != nil {
				b, _ := json.Marshal(ep)
				fmt.Fprintf(o.DryRun, "%s\n", b)
				stored++
				continue
			}
			if o.Poster == nil {
				continue
			}
			r, rerr := PostEpisode(ctx, o.Poster, ep)
			if rerr != nil {
				Log(o.Dir, "vibe-desktop fout="+rerr.Error())
				failed++
				continue
			}
			if r.Status == 409 {
				// The server already has this external key (a previous sweep
				// stored it). Count it as present and record the state so this
				// episode is not retried.
				state[ep.ExternalKey] = ep.Hash()
				changed = true
				stored++
				continue
			}
			if !r.OK {
				Log(o.Dir, fmt.Sprintf("vibe-desktop fout status=%d key=%s err=%s", r.Status, ep.ExternalKey, r.Err))
				failed++
				continue
			}
			if r.Skipped {
				Log(o.Dir, "vibe-desktop overgeslagen key="+ep.ExternalKey+" reden="+r.Reason)
				continue
			}
			state[ep.ExternalKey] = ep.Hash()
			changed = true
			stored++
		}
		if changed {
			if serr := saveState(statePath, state); serr != nil {
				Log(o.Dir, "vibe-desktop fout=state: "+serr.Error())
			}
		}
		if o.DryRun != nil {
			if stored > 0 {
				Log(o.Dir, fmt.Sprintf("vibe-desktop %s dry-run=%d", project, stored))
			}
		} else if stored > 0 || failed > 0 {
			Log(o.Dir, fmt.Sprintf("vibe-desktop %s opgeslagen=%d mislukt=%d", project, stored, failed))
		}
	}
	return stored, failed, nil
}
