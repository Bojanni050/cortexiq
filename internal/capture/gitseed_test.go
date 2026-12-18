package capture

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seedConfig(t *testing.T, dir string, cfg Config) {
	t.Helper()
	cfg.Enabled = true
	if err := SaveConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
}

func commitFile(t *testing.T, root, name, msg string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(msg+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, root, "add", name)
	gitCmd(t, root, "commit", "-q", "-m", msg)
	return strings.TrimSpace(gitCmd(t, root, "rev-parse", "HEAD"))
}

func TestSeedGitLogInitialAndIncremental(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)
	commitFile(t, root, "b.txt", "tweede commit")
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true})
	p := &fakePoster{}

	stored, failed, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p})
	if err != nil || failed != 0 || stored != 2 {
		t.Fatalf("first seed: stored=%d failed=%d err=%v", stored, failed, err)
	}
	if len(p.posts) != 2 {
		t.Fatalf("posts=%d, want 2", len(p.posts))
	}
	for _, e := range p.posts {
		if e.Namespace != "/projects/myrepo" {
			t.Errorf("namespace=%q", e.Namespace)
		}
		if !strings.HasPrefix(e.ExternalKey, "gitlog:myrepo:") {
			t.Errorf("external key=%q", e.ExternalKey)
		}
		if len(e.Tags) != 2 || e.Tags[0] != "git" || e.Tags[1] != "seed" {
			t.Errorf("tags=%v", e.Tags)
		}
	}
	if !strings.Contains(p.posts[1].Content, "tweede commit") {
		t.Errorf("content=%q", p.posts[1].Content)
	}

	// A second run sends nothing: the seeded set makes it idempotent.
	stored, failed, err = SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p})
	if err != nil || stored != 0 || failed != 0 || len(p.posts) != 2 {
		t.Fatalf("second seed: stored=%d failed=%d err=%v posts=%d", stored, failed, err, len(p.posts))
	}

	// A new commit is picked up on the next run.
	sha3 := commitFile(t, root, "c.txt", "derde commit")
	stored, _, err = SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p})
	if err != nil || stored != 1 || len(p.posts) != 3 {
		t.Fatalf("third seed: stored=%d err=%v posts=%d", stored, err, len(p.posts))
	}
	if p.posts[2].ExternalKey != "gitlog:myrepo:"+sha3 {
		t.Errorf("key=%q, want sha %s", p.posts[2].ExternalKey, sha3)
	}
}

func TestSeedGitLogLargerLimitSeedsOlderCommits(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)
	commitFile(t, root, "b.txt", "tweede commit")
	commitFile(t, root, "c.txt", "derde commit")
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true})
	p := &fakePoster{}

	// A first run with limit 1 sees only the newest commit. A later run with
	// a larger limit must still seed the older ones: the head check may never
	// skip a run.
	stored, _, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Limit: 1, Poster: p})
	if err != nil || stored != 1 {
		t.Fatalf("limited seed: stored=%d err=%v", stored, err)
	}
	stored, _, err = SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Limit: 50, Poster: p})
	if err != nil || stored != 2 || len(p.posts) != 3 {
		t.Fatalf("wider seed: stored=%d err=%v posts=%d", stored, err, len(p.posts))
	}
}

func TestSeedGitLogAmendSeedsNewSha(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true})
	p := &fakePoster{}
	if _, _, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p}); err != nil {
		t.Fatal(err)
	}

	gitCmd(t, root, "commit", "-q", "--amend", "-m", "aangepaste melding")
	stored, _, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p})
	if err != nil || stored != 1 || len(p.posts) != 2 {
		t.Fatalf("after amend: stored=%d err=%v posts=%d", stored, err, len(p.posts))
	}
	if !strings.Contains(p.posts[1].Content, "aangepaste melding") {
		t.Errorf("content=%q", p.posts[1].Content)
	}
}

func TestSeedGitLogConflictCountsAsSeeded(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true})
	p := &fakePoster{refuse: func(n int, e Episode) (Result, error) {
		return Result{Status: 409}, nil
	}}

	stored, failed, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p})
	if err != nil || failed != 0 || stored != 1 {
		t.Fatalf("409 seed: stored=%d failed=%d err=%v", stored, failed, err)
	}
	// The 409 marked the commit as seeded, so a rerun with a poster that
	// accepts everything sends nothing.
	p2 := &fakePoster{}
	stored, _, err = SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p2})
	if err != nil || stored != 0 || len(p2.posts) != 0 {
		t.Fatalf("rerun after 409: stored=%d err=%v posts=%d", stored, err, len(p2.posts))
	}
}

func TestSeedGitLogDryRunSendsAndRemembersNothing(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true})
	var out strings.Builder

	stored, failed, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, DryRun: &out})
	if err != nil || failed != 0 || stored != 1 {
		t.Fatalf("dry run: stored=%d failed=%d err=%v", stored, failed, err)
	}
	if !strings.Contains(out.String(), `"gitlog:myrepo:`) {
		t.Errorf("dry-run output=%q", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "gitlog-myrepo.json")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote state: %v", err)
	}
}

func TestSeedGitLogOutsideRepoFails(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true})
	plain := filepath.Join(t.TempDir(), "geen-repo")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: plain, Poster: &fakePoster{}}); err == nil {
		t.Fatal("expected an error outside a git repository")
	}
}

func TestSeedGitLogSkipsDisallowedProject(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)
	dir := t.TempDir()
	seedConfig(t, dir, Config{AllowAll: true, Exclude: []string{"myrepo"}})
	p := &fakePoster{}

	stored, failed, err := SeedGitLog(context.Background(), GitSeedOptions{Dir: dir, Cwd: root, Poster: p})
	if err != nil || stored != 0 || failed != 0 || len(p.posts) != 0 {
		t.Fatalf("excluded seed: stored=%d failed=%d err=%v posts=%d", stored, failed, err, len(p.posts))
	}
}
