package infrastructure

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

var errTest = errors.New("boom")

const (
	testBranch      = "TM-17-live-preview"
	testTTL         = time.Minute
	gitMainOutput   = ".git\n.git\n/repo\n"
	gitLinkedOutput = "/repo/.git/worktrees/wt\n/repo/.git\n/wt\n"
	openPROutput    = `{"number":12,"state":"OPEN","statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS"}]}`
)

func alwaysGh() bool {
	return true
}

func neverGh() bool {
	return false
}

func newInspector(runner CommandRunner, ghAvailable func() bool, clock *fakeClock) *GitInspector {
	return NewGitInspector(runner, ghAvailable, testTTL, clock.Now)
}

func inspectOnce(t *testing.T, runner *fakeRunner, branch string) application.BranchStatus {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}
	dir := t.TempDir()
	return newInspector(runner, alwaysGh, clock).Inspect(context.Background(), dir, branch)
}

func TestInspectReportsLinkedWorktreeAndPullRequest(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{
		revParseCommand:       {out: []byte(gitLinkedOutput)},
		prCommand(testBranch): {out: []byte(openPROutput)},
	}}

	status := inspectOnce(t, runner, testBranch)

	want := application.BranchStatus{Worktree: true, WorktreePath: "/wt", PRNumber: 12, CI: application.CIPassing}
	if status != want {
		t.Errorf("Inspect() = %+v, want %+v", status, want)
	}
}

func TestInspectReportsMergedPullRequestWithFailingChecks(t *testing.T) {
	merged := `{"number":4,"state":"MERGED","statusCheckRollup":[{"state":"ERROR"}]}`
	runner := &fakeRunner{responses: map[string]scriptedResponse{
		revParseCommand:       {out: []byte(gitMainOutput)},
		prCommand(testBranch): {out: []byte(merged)},
	}}

	status := inspectOnce(t, runner, testBranch)

	if !status.Merged || status.PRNumber != 4 || status.CI != application.CIFailing || status.Worktree {
		t.Errorf("Inspect() = %+v", status)
	}
}

func TestInspectSkipsPullRequestLookupWhenGhMissing(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{revParseCommand: {out: []byte(gitLinkedOutput)}}}
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}

	status := newInspector(runner, neverGh, clock).Inspect(context.Background(), t.TempDir(), testBranch)

	if status.CI != application.CISkipped || status.PRNumber != 0 || !status.Worktree {
		t.Errorf("Inspect() = %+v, want skipped CI with worktree info", status)
	}
	if runner.callsContaining("gh ") != 0 {
		t.Errorf("gh was called: %v", runner.calls)
	}
}

func TestInspectNeverPassesInvalidBranchToRunner(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{revParseCommand: {out: []byte(gitMainOutput)}}}

	status := inspectOnce(t, runner, "--upload-pack=x")

	if status.CI != application.CIUnknown {
		t.Errorf("CI = %q, want unknown", status.CI)
	}
	for _, call := range runner.calls {
		if strings.Contains(call, "upload-pack") {
			t.Errorf("invalid branch reached runner: %q", call)
		}
	}
}

func TestInspectDegradesToUnknownOnRunnerErrors(t *testing.T) {
	tests := []struct {
		name      string
		responses map[string]scriptedResponse
	}{
		{
			name: "rev-parse fails and gh fails",
			responses: map[string]scriptedResponse{
				revParseCommand:       {err: errTest},
				prCommand(testBranch): {err: errTest},
			},
		},
		{
			name: "rev-parse output malformed",
			responses: map[string]scriptedResponse{
				revParseCommand:       {out: []byte("garbage")},
				prCommand(testBranch): {out: []byte("{bad json")},
			},
		},
		{
			name: "pr lookup returns no checks",
			responses: map[string]scriptedResponse{
				revParseCommand:       {out: []byte(gitMainOutput)},
				prCommand(testBranch): {out: []byte(`{"number":0,"state":"OPEN","statusCheckRollup":[]}`)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status := inspectOnce(t, &fakeRunner{responses: tt.responses}, testBranch)

			if status.Worktree || status.PRNumber != 0 || status.Merged || status.CI != application.CIUnknown {
				t.Errorf("Inspect() = %+v, want unknown", status)
			}
		})
	}
}

func TestInspectRejectsRelativeOrMissingDirectory(t *testing.T) {
	runner := &fakeRunner{responses: map[string]scriptedResponse{}}
	clock := &fakeClock{now: time.Date(2026, time.December, 6, 9, 0, 0, 0, time.UTC)}
	inspector := newInspector(runner, alwaysGh, clock)

	relative := inspector.Inspect(context.Background(), "relative/dir", testBranch)
	missing := inspector.Inspect(context.Background(), t.TempDir()+"/missing", testBranch)

	for _, status := range []application.BranchStatus{relative, missing} {
		if status.CI != application.CIUnknown || status.Worktree {
			t.Errorf("Inspect() = %+v, want zero unknown status", status)
		}
	}
	if len(runner.calls) != 0 {
		t.Errorf("runner calls = %v, want none", runner.calls)
	}
}
