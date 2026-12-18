package capture

import (
	"os/exec"
	"path/filepath"
	"strings"
)

// GitProjectRoot returns the root of the git repository dir belongs to, or
// ok=false when dir is not inside a repository or git cannot answer.
//
// The resolution is worktree-aware: it reads the *common* git dir, so a
// linked worktree resolves to the main worktree's root and therefore shares
// its project name. A subdirectory of a repo resolves to the repo root too.
// Unlike a plain --show-toplevel this keeps one project per repository
// instead of one per checkout.
func GitProjectRoot(dir string) (root string, ok bool) {
	if dir == "" {
		return "", false
	}
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
	if err != nil {
		return "", false
	}
	common := strings.TrimSpace(string(out))
	if common == "" {
		return "", false
	}
	if filepath.Base(common) == ".git" {
		// Normal repo or linked worktree: the common dir is <root>/.git.
		return filepath.Dir(common), true
	}
	// Bare repo or a separate git dir: fall back to the working tree root.
	if out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output(); err == nil {
		if top := strings.TrimSpace(string(out)); top != "" {
			return top, true
		}
	}
	return common, true
}

// ProjectSlug names the project a directory belongs to. Inside a git repo
// that is the repository root's name, so subdirectories and linked worktrees
// share one namespace; outside a repo it falls back to the directory name
// itself, which keeps capture working for plain folders.
func ProjectSlug(cwd string) string {
	if root, ok := GitProjectRoot(cwd); ok && root != "" {
		return Slug(root)
	}
	return Slug(cwd)
}
