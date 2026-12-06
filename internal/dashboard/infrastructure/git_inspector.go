package infrastructure

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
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
	ttl         time.Duration
	clock       func() time.Time
	mu          sync.Mutex
	cache       map[string]cachedStatus
}

type cachedStatus struct {
	status    application.BranchStatus
	expiresAt time.Time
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
		ttl:         ttl,
		clock:       clock,
		cache:       make(map[string]cachedStatus),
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
	if status, ok := g.cached(key); ok {
		return status
	}
	status := g.inspect(ctx, cwd, branch)
	g.store(key, status)
	return status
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

func (g *GitInspector) cached(key string) (application.BranchStatus, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.cache[key]
	if !ok || !g.clock().Before(entry.expiresAt) {
		return application.BranchStatus{}, false
	}
	return entry.status, true
}

func (g *GitInspector) store(key string, status application.BranchStatus) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.clock()
	for existing, entry := range g.cache {
		if !now.Before(entry.expiresAt) {
			delete(g.cache, existing)
		}
	}
	g.cache[key] = cachedStatus{status: status, expiresAt: now.Add(g.ttl)}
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
