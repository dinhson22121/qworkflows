package app

import (
	"os"
	"path/filepath"
	"testing"

	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

func TestSourceInspectorListsConfiguredSourcesAndSandboxes(t *testing.T) {
	root := t.TempDir()
	transcripts := filepath.Join(root, "projects")
	sandboxes := filepath.Join(root, "sandboxes")
	if err := os.MkdirAll(transcripts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sandboxes, "box-b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(sandboxes, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := sourceInspector{cfg: config.Config{
		TranscriptsDir: transcripts,
		AgyDir:         filepath.Join(root, "missing-agy"),
		SandboxesDir:   sandboxes,
	}}.Sources()

	if len(got) != 3 {
		t.Fatalf("len(sources) = %d, want 3: %+v", len(got), got)
	}
	if got[0].Kind != dashboardapp.SourceKindClaude || !got[0].Available {
		t.Errorf("claude source = %+v", got[0])
	}
	if got[1].Kind != dashboardapp.SourceKindAgy || got[1].Available {
		t.Errorf("agy source = %+v", got[1])
	}
	if got[2].Kind != dashboardapp.SourceKindSandbox || got[2].Name != "box-b" || !got[2].Available {
		t.Errorf("sandbox source = %+v", got[2])
	}
}

func TestShortenHomePath(t *testing.T) {
	if got := shortenHomePath("/Users/alice/.claude/projects", "/Users/alice"); got != "~/.claude/projects" {
		t.Errorf("got %q", got)
	}
	if got := shortenHomePath("/Users/alice", "/Users/alice"); got != "~" {
		t.Errorf("got %q", got)
	}
	if got := shortenHomePath("/var/data", "/Users/alice"); got != "/var/data" {
		t.Errorf("got %q", got)
	}
}
