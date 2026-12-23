package capture

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// GitSeedOptions says which repository to seed and where to send.
type GitSeedOptions struct {
	Dir    string // capture dir: config, state and log
	Cwd    string // any directory inside the repository
	Limit  int    // commits per run, newest first; default 100
	Poster Poster
	DryRun io.Writer
}

// gitSeedState remembers which commits were already sent and which HEAD a
// complete run finished at. The seeded set is the idempotency mechanism: a
// commit is posted once, however often the seed runs.
type gitSeedState struct {
	Head   string          `json:"head"`
	Seeded map[string]bool `json:"seeded"`
}

type gitCommit struct {
	sha  string
	date string // RFC 3339 author date
	subj string
}

func gitHead(root string) (string, error) {
	out, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse HEAD: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// gitLogCommits lists the newest limit commits of root, oldest first. The
// author date is strict ISO 8601 (%aI), which is RFC 3339 and so valid as an
// episode's occurred_at.
func gitLogCommits(root string, limit int) ([]gitCommit, error) {
	args := []string{"-C", root, "log", "--reverse", "--format=%H%x1f%aI%x1f%s"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}
	var commits []gitCommit
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.SplitN(line, "\x1f", 3)
		if len(parts) != 3 {
			continue
		}
		commits = append(commits, gitCommit{sha: parts[0], date: parts[1], subj: parts[2]})
	}
	return commits, nil
}

func loadGitSeedState(path string) gitSeedState {
	st := gitSeedState{Seeded: map[string]bool{}}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &st)
	}
	if st.Seeded == nil {
		st.Seeded = map[string]bool{}
	}
	return st
}

func saveGitSeedState(path string, st gitSeedState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

// SeedGitLog stores the repository's commit messages as episodes in
// /projects/<slug>, so the facts extracted from them show up in the project
// injection. It is incremental and idempotent: the seeded set skips commits
// that were sent before, a 409 from the server counts as already present, and
// the head is only recorded when a run completed without failures — so a
// partially failed run is retried on the next one. The head is informational:
// it never skips a run, so a larger --limit can still seed older commits.
// After a rebase or
// force-push the new commits have new shas and are seeded as new episodes;
// the abandoned ones are left in place.
func SeedGitLog(ctx context.Context, o GitSeedOptions) (stored, failed int, err error) {
	cfg, err := LoadConfig(o.Dir)
	if err != nil {
		return 0, 0, err
	}
	if !cfg.Enabled {
		return 0, 0, nil
	}
	root, ok := GitProjectRoot(o.Cwd)
	if !ok {
		return 0, 0, fmt.Errorf("geen git-repository gevonden voor %s", o.Cwd)
	}
	if !Allowed(root, cfg) {
		Log(o.Dir, "git-seed skip=project niet allowed root="+root)
		return 0, 0, nil
	}
	slug := Slug(root)
	namespace := "/projects/" + slug

	head, err := gitHead(root)
	if err != nil {
		return 0, 0, err
	}
	statePath := filepath.Join(o.Dir, "state", "gitlog-"+safeName(slug)+".json")
	st := loadGitSeedState(statePath)
	limit := o.Limit
	if limit <= 0 {
		limit = 100
	}
	commits, err := gitLogCommits(root, limit)
	if err != nil {
		return 0, 0, err
	}

	if o.DryRun == nil && o.Poster != nil {
		if refused, note := filterRefuses(ctx, o.Poster); refused {
			Log(o.Dir, "git-seed skip="+note)
			return 0, 0, nil
		}
	}

	skip := make([]string, 0, len(cfg.SkipTerms))
	for _, t := range cfg.SkipTerms {
		if t = strings.ToLower(t); t != "" {
			skip = append(skip, t)
		}
	}

	changed := false
	for _, c := range commits {
		if st.Seeded[c.sha] {
			continue
		}
		if cfg.Since != "" && c.date < cfg.Since {
			continue
		}
		subjLower := strings.ToLower(c.subj)
		skipped := false
		for _, term := range skip {
			if strings.Contains(subjLower, term) {
				skipped = true
				break
			}
		}
		if skipped {
			continue
		}
		day := c.date
		if len(day) > 10 {
			day = day[:10]
		}
		short := c.sha
		if len(short) > 10 {
			short = short[:10]
		}
		ep := Episode{
			Namespace:    namespace,
			Content:      fmt.Sprintf("Git, project %s, %s\n\nCommit %s: %s", slug, day, short, Redact(c.subj)),
			ExternalKey:  "gitlog:" + slug + ":" + c.sha,
			ExternalRefs: []string{"repo:" + slug, "commit:" + c.sha},
			OccurredAt:   c.date,
			Importance:   0.2,
			Tags:         []string{"git", "seed"},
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
			Log(o.Dir, "git-seed fout="+rerr.Error())
			failed++
			continue
		}
		if r.Status == 409 {
			st.Seeded[c.sha] = true // the server already has this commit
			changed = true
			stored++
			continue
		}
		if !r.OK {
			Log(o.Dir, fmt.Sprintf("git-seed fout status=%d key=%s err=%s", r.Status, ep.ExternalKey, r.Err))
			failed++
			continue
		}
		// A skipped write is processed too: retrying filtered content on every
		// run would never change the answer.
		st.Seeded[c.sha] = true
		changed = true
		if !r.Skipped {
			stored++
		} else {
			Log(o.Dir, "git-seed overgeslagen key="+ep.ExternalKey+" reden="+r.Reason)
		}
	}
	if o.DryRun != nil {
		return stored, failed, nil
	}
	if failed == 0 {
		st.Head = head // only a complete run may mark the head as done
		changed = true
	}
	if changed {
		if serr := saveGitSeedState(statePath, st); serr != nil {
			Log(o.Dir, "git-seed fout=state: "+serr.Error())
		}
	}
	if stored > 0 || failed > 0 {
		Log(o.Dir, fmt.Sprintf("git-seed %s opgeslagen=%d mislukt=%d", slug, stored, failed))
	}
	return stored, failed, nil
}
