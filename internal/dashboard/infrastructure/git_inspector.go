package infrastructure

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	defaultStatusTTL  = 30 * time.Second
	gitCommand        = "git"
	ghCommand         = "gh"
	cacheKeySeparator = "\x00"
)

var _ application.BranchInspector = (*GitInspector)(nil)

type GitInspector struct {
	runner      CommandRunner
	ghAvailable func() bool
	statuses    *ttlCache[application.BranchStatus]
	branches    *ttlCache[string]
}

func NewGitInspector(runner CommandRunner, ghAvailable func() bool, ttl time.Duration, clock func() time.Time) *GitInspector {
	if ghAvailable == nil {
		ghAvailable = isGhInstalled
	}
	if ttl <= 0 {
		ttl = defaultStatusTTL
	}
	if clock == nil {
		clock = time.Now
	}
	return &GitInspector{
		runner:      runner,
		ghAvailable: ghAvailable,
		statuses:    newTTLCache[application.BranchStatus](ttl, clock),
		branches:    newTTLCache[string](ttl, clock),
	}
}

func isGhInstalled() bool {
	_, err := exec.LookPath(ghCommand)
	return err == nil
}

func (g *GitInspector) Inspect(ctx context.Context, cwd, branch string) application.BranchStatus {
	if !isAbsoluteDir(cwd) {
		return unknownStatus()
	}
	key := cwd + cacheKeySeparator + branch
	if status, ok := g.statuses.get(key); ok {
		return status
	}
	status := g.inspect(ctx, cwd, branch)
	g.statuses.put(key, status)
	return status
}

func (g *GitInspector) CurrentBranch(ctx context.Context, cwd string) string {
	if !isAbsoluteDir(cwd) {
		return ""
	}
	if branch, ok := g.branches.get(cwd); ok {
		return branch
	}
	branch := g.readCurrentBranch(ctx, cwd)
	g.branches.put(cwd, branch)
	return branch
}

func (g *GitInspector) readCurrentBranch(ctx context.Context, cwd string) string {
	out, err := g.runner.Run(ctx, cwd, gitCommand, gitCurrentBranchArgs...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (g *GitInspector) inspect(ctx context.Context, cwd, branch string) application.BranchStatus {
	status := g.readWorktree(ctx, cwd)
	if !g.ghAvailable() {
		status.CI = application.CISkipped
		return status
	}
	if !domain.ValidBranch(branch) {
		return status
	}
	return g.readPullRequest(ctx, cwd, branch, status)
}

func (g *GitInspector) readWorktree(ctx context.Context, cwd string) application.BranchStatus {
	status := unknownStatus()
	out, err := g.runner.Run(ctx, cwd, gitCommand, gitRevParseArgs...)
	if err != nil {
		return status
	}
	info, ok := parseWorktree(out, cwd)
	if !ok {
		return status
	}
	return applyWorktree(status, info)
}

func (g *GitInspector) readPullRequest(ctx context.Context, cwd, branch string, status application.BranchStatus) application.BranchStatus {
	out, err := g.runner.Run(ctx, cwd, ghCommand, "pr", "view", branch, "--json", prViewFields)
	if err != nil {
		return status
	}
	pr, err := parsePullRequest(out)
	if err != nil {
		return status
	}
	status.PRNumber = pr.Number
	status.Merged = pr.State == stateMerged
	status.CI = ciFromChecks(pr.StatusCheckRollup)
	return status
}

func unknownStatus() application.BranchStatus {
	return application.BranchStatus{CI: application.CIUnknown}
}

func isAbsoluteDir(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
