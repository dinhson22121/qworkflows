package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

func TestFileNotesStoreSaveLoadPermissionsAndCap(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	path := filepath.Join(dir, "notes.txt")
	store := NewFileNotesStore(path)

	empty, err := store.Load(context.Background())
	if err != nil || empty.Text != "" {
		t.Fatalf("expected empty notes for missing file, got %+v err=%v", empty, err)
	}

	longText := strings.Repeat("a", domain.MaxNotesRunes+500)
	if err := store.Save(context.Background(), domain.NewNotes(longText, time.Now())); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat failed: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected perm 0600, got %o", info.Mode().Perm())
	}

	loaded, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len([]rune(loaded.Text)) != domain.MaxNotesRunes {
		t.Fatalf("expected %d runes, got %d", domain.MaxNotesRunes, len([]rune(loaded.Text)))
	}
}

func TestFileNotesStoreRejectsSymlinkAndOversizedFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "notes.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	store := NewFileNotesStore(link)
	if _, err := store.Load(context.Background()); err == nil {
		t.Fatalf("expected Load to reject symlink")
	}
	if err := store.Save(context.Background(), domain.NewNotes("x", time.Now())); err == nil {
		t.Fatalf("expected Save to reject symlink")
	}

	bigPath := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(bigPath, make([]byte, maxNotesBytes+10), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileNotesStore(bigPath).Load(context.Background()); err == nil {
		t.Fatalf("expected Load to reject oversized file")
	}
}
