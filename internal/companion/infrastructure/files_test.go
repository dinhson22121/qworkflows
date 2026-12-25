package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

func TestCompanionFilesRefuseLinksFoldersAndUnwritablePlaces(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	state := domain.LedgerState{Day: "2026-12-25", Used: 1}
	for name, path := range map[string]string{"link": link, "folder": dir, "below a file": filepath.Join(target, "x")} {
		if err := NewFileLedger(path).Save(context.Background(), state); err == nil {
			t.Errorf("%s: ledger written", name)
		}
		if _, err := NewFileLedger(path).Load(context.Background()); err == nil {
			t.Errorf("%s: ledger read", name)
		}
		if err := NewFileNotesStore(path).Save(context.Background(), domain.Notes{Text: "x"}); err == nil {
			t.Errorf("%s: notes written", name)
		}
		if _, err := NewFileNotesStore(path).Load(context.Background()); err == nil {
			t.Errorf("%s: notes read", name)
		}
	}
}

func TestOversizedNotesAreNotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(path, []byte(strings.Repeat("a", maxNotesBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := NewFileNotesStore(path).Load(context.Background()); err == nil {
		t.Fatal("oversized notes were read")
	}
}

func TestARelativeBinaryIsResolvedBeforeTheFolderChanges(t *testing.T) {
	model, err := NewClaudeCLIModel(ClaudeCLIModelConfig{Bin: "./claude", Model: "m"})

	if err != nil || !filepath.IsAbs(model.bin) {
		t.Fatalf("bin = %q err = %v", model.bin, err)
	}
}

func TestWritingAClosedFileAndACancelledSaveFail(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writeTempFile(file, file.Name(), []byte("x")); err == nil {
		t.Fatal("a closed file was written")
	}
	if err := writeTempFile(file, filepath.Join(t.TempDir(), "gone"), nil); err == nil {
		t.Fatal("a missing file was made private")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := NewFileNotesStore(filepath.Join(t.TempDir(), "notes"))
	if store.Save(ctx, domain.Notes{}) == nil {
		t.Fatal("cancelled save ran")
	}
	if _, err := store.Load(ctx); err == nil {
		t.Fatal("cancelled load ran")
	}
}

func TestNoTemporaryFolderMeansNoRun(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	model, err := NewClaudeCLIModel(ClaudeCLIModelConfig{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := model.Complete(context.Background(), application.ModelRequest{}); err == nil {
		t.Fatal("ran without its own folder")
	}
}
