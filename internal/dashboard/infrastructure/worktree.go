package infrastructure

import (
	"path/filepath"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

const revParseLineCount = 3

var (
	gitRevParseArgs      = []string{"rev-parse", "--git-dir", "--git-common-dir", "--show-toplevel"}
	gitCurrentBranchArgs = []string{"symbolic-ref", "--quiet", "--short", "HEAD"}
)

type worktreeInfo struct {
	linked   bool
	toplevel string
}

func parseWorktree(out []byte, cwd string) (worktreeInfo, bool) {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != revParseLineCount {
		return worktreeInfo{}, false
	}
	gitDir := resolveAgainst(cwd, lines[0])
	commonDir := resolveAgainst(cwd, lines[1])
	return worktreeInfo{linked: gitDir != commonDir, toplevel: lines[2]}, true
}

func resolveAgainst(cwd, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	return filepath.Clean(path)
}

func applyWorktree(status application.BranchStatus, info worktreeInfo) application.BranchStatus {
	status.Worktree = info.linked
	status.WorktreePath = info.toplevel
	return status
}
