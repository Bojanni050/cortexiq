package capture

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
}

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// initRepo creates a repo with one commit and returns its root.
func initRepo(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, root, "init", "-q")
	gitCmd(t, root, "config", "user.email", "test@example.com")
	gitCmd(t, root, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("een\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, root, "add", "file.txt")
	gitCmd(t, root, "commit", "-q", "-m", "eerste commit")
}

func TestProjectSlugRepoRootAndSubdir(t *testing.T) {
	requireGit(t)
	root := filepath.Join(t.TempDir(), "myrepo")
	initRepo(t, root)

	if got := ProjectSlug(root); got != "myrepo" {
		t.Errorf("ProjectSlug(root) = %q, want myrepo", got)
	}
	sub := filepath.Join(root, "internal", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ProjectSlug(sub); got != "myrepo" {
		t.Errorf("ProjectSlug(subdir) = %q, want myrepo (one project per repo)", got)
	}
}

func TestProjectSlugLinkedWorktreeSharesMainRepo(t *testing.T) {
	requireGit(t)
	base := t.TempDir()
	root := filepath.Join(base, "myrepo")
	initRepo(t, root)
	wt := filepath.Join(base, "wt")
	gitCmd(t, root, "worktree", "add", "-q", wt, "-b", "feature")

	if got := ProjectSlug(wt); got != "myrepo" {
		t.Errorf("ProjectSlug(worktree) = %q, want myrepo (worktrees share the main repo)", got)
	}
}

func TestProjectSlugFallsBackOutsideRepo(t *testing.T) {
	requireGit(t)
	dir := filepath.Join(t.TempDir(), "loos-mapje")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := ProjectSlug(dir); got != "loos-mapje" {
		t.Errorf("ProjectSlug(non-repo) = %q, want loos-mapje", got)
	}
}
