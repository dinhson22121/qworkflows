package infrastructure

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgyWorkspacesReadsRowsAfterAnOversizedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	oversized := `{"junk":"` + strings.Repeat("x", maxHistoryLineBytes+10) + `"}`
	content := `{"conversationId":"c1","workspace":"/w/one"}` + "\n" +
		oversized + "\n" +
		`{"conversationId":"c2","workspace":"/w/two"}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	workspaces := &AgyWorkspaces{HistoryPath: path}

	if got := workspaces.Workspace("c1"); got != "/w/one" {
		t.Fatalf("Workspace(c1) = %q, want /w/one", got)
	}
	if got := workspaces.Workspace("c2"); got != "/w/two" {
		t.Fatalf("Workspace(c2) = %q, want the row after the oversized line", got)
	}
}
