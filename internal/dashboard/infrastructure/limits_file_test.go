package infrastructure

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestLimitsFileRoundTripLeavesOnlyOnePrivateFile(t *testing.T) {
	file := LimitsFile{Path: filepath.Join(t.TempDir(), "new", "limits.json")}
	want := domain.UsageLimits{FiveHour: &domain.LimitWindow{UsedPercent: 23.5, ResetsAt: time.Unix(1_800_000_000, 0).UTC()}}

	for range 2 {
		if err := file.Save(want); err != nil {
			t.Fatal(err)
		}
	}

	got, err := file.Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Load() = %+v, %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Dir(file.Path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v, %v", entries, err)
	}
	if info, err := os.Stat(file.Path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
}

func TestLimitsFileReportsMissingAndInvalidFiles(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalid, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{filepath.Join(dir, "missing.json"), invalid} {
		if _, err := (LimitsFile{Path: path}).Load(); err == nil {
			t.Errorf("Load(%s) error = nil", filepath.Base(path))
		}
	}
}

func TestLimitsFileSaveFailsWhenTheFolderCannotBeCreated(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := (LimitsFile{Path: filepath.Join(blocker, "limits.json")}).Save(domain.UsageLimits{}); err == nil {
		t.Error("Save() error = nil")
	}
}
