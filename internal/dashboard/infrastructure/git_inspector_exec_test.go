package infrastructure

import (
	"context"
	"path/filepath"
	"testing"
)

func TestGitInspectorDetectsRealLinkedWorktree(t *testing.T) {
	requireBinary(t, "git")
	repo := t.TempDir()
	initRepo(t, repo)
	worktree := addLinkedWorktree(t, repo, "TM-21-feature")
	inspector := NewGitInspector(ExecRunner{}, neverGh, 0, nil)

	linked := inspector.Inspect(context.Background(), worktree, "TM-21-feature")
	main := inspector.Inspect(context.Background(), repo, "TM-21-feature")

	if !linked.Worktree || filepath.Base(linked.WorktreePath) != "wt" {
		t.Errorf("linked status = %+v", linked)
	}
	if main.Worktree || main.CI != "skipped" {
		t.Errorf("main status = %+v", main)
	}
}
