package infrastructure

import (
	"testing"
)

func TestParseWorktreeDetectsLinkedWorktreeWithRelativeAndAbsolutePaths(t *testing.T) {
	tests := []struct {
		name       string
		out        string
		cwd        string
		wantLinked bool
		wantTop    string
	}{
		{name: "main checkout relative dirs", out: ".git\n.git\n/repo\n", cwd: "/repo", wantLinked: false, wantTop: "/repo"},
		{name: "linked worktree absolute dirs", out: "/repo/.git/worktrees/wt\n/repo/.git\n/wt\n", cwd: "/wt", wantLinked: true, wantTop: "/wt"},
		{name: "linked worktree relative git dir", out: "../.git/worktrees/wt\n../.git\n/wt\n", cwd: "/wt/sub", wantLinked: true, wantTop: "/wt"},
		{name: "trailing newline trimmed", out: ".git\n.git\n/repo\n\n", cwd: "/repo", wantLinked: false, wantTop: "/repo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, ok := parseWorktree([]byte(tt.out), tt.cwd)

			if !ok {
				t.Fatalf("parseWorktree() ok = false")
			}
			if info.linked != tt.wantLinked || info.toplevel != tt.wantTop {
				t.Errorf("info = %+v, want linked=%v top=%q", info, tt.wantLinked, tt.wantTop)
			}
		})
	}
}

func TestParseWorktreeRejectsUnexpectedLineCount(t *testing.T) {
	if _, ok := parseWorktree([]byte(".git\n"), "/repo"); ok {
		t.Error("parseWorktree() ok = true for two lines, want false")
	}
}
