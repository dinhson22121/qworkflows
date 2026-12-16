package infrastructure

import (
	"context"
	"testing"
	"time"
)

const currentBranchCommand = "git symbolic-ref --quiet --short HEAD"

func TestCurrentBranchIsCachedUntilItExpires(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{currentBranchCommand: {out: []byte("feat/TM-1\n")}}}
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}
	inspector := newInspector(runner, neverGh, clock)
	dir := t.TempDir()

	first := inspector.CurrentBranch(context.Background(), dir)
	second := inspector.CurrentBranch(context.Background(), dir)

	if first != "feat/TM-1" || second != first || len(runner.calls) != 1 {
		t.Fatalf("branches = %q, %q after %d calls", first, second, len(runner.calls))
	}
	clock.now = clock.now.Add(testTTL)
	inspector.CurrentBranch(context.Background(), dir)
	if len(runner.calls) != 2 {
		t.Errorf("calls = %d, want a new lookup after the TTL", len(runner.calls))
	}
}

func TestCurrentBranchIsEmptyWhenItIsNotKnown(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{currentBranchCommand: {err: errTest}}}
	inspector := newInspector(runner, neverGh, &fakeClock{now: time.Now()})

	for _, cwd := range []string{"", "relative/dir", t.TempDir() + "/missing", t.TempDir()} {
		if got := inspector.CurrentBranch(context.Background(), cwd); got != "" {
			t.Errorf("CurrentBranch(%q) = %q, want empty", cwd, got)
		}
	}
}

func TestCurrentBranchReadsARealRepository(t *testing.T) {
	repo := t.TempDir()
	initRepo(t, repo)
	runGit(t, repo, "checkout", "-q", "-b", "feat/real")
	plain := t.TempDir()
	inspector := NewGitInspector(ExecRunner{}, neverGh, testTTL, nil)

	if got := inspector.CurrentBranch(context.Background(), repo); got != "feat/real" {
		t.Errorf("repository branch = %q", got)
	}
	if got := inspector.CurrentBranch(context.Background(), plain); got != "" {
		t.Errorf("plain folder branch = %q, want empty", got)
	}
	detached := addLinkedWorktree(t, repo, "other")
	runGit(t, detached, "checkout", "-q", "--detach")
	if got := inspector.CurrentBranch(context.Background(), detached); got != "" {
		t.Errorf("detached branch = %q, want empty", got)
	}
}
