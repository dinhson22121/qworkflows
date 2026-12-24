package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func TestWriteEnvFileCreatesAPrivateFileThatOnlyNeedsTheGoogleValues(t *testing.T) {
	home := t.TempDir()
	path, err := WriteEnvFile(home)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != privateFileMode {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	values, err := LoadDotEnv(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := FromEnv(Lookup(values, noEnv), home); err == nil {
		t.Fatal("want an error while the Google values are empty")
	}
	values["GOOGLE_CLIENT_ID"] = "id"
	values["GOOGLE_CLIENT_SECRET"] = "value"
	values["QW_ALLOWED_EMAILS"] = "dev@example.com"
	cfg, err := FromEnv(Lookup(values, noEnv), home)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".qworkflows", "data", "leadchat-audit.jsonl")
	if cfg.AuditLogPath != want {
		t.Fatalf("audit log = %q, want %q", cfg.AuditLogPath, want)
	}
}

func TestWriteEnvFileKeepsAnExistingFile(t *testing.T) {
	home := t.TempDir()
	path, err := WriteEnvFile(home)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if _, err := WriteEnvFile(home); !errors.Is(err, ErrEnvFileExists) {
		t.Fatalf("err = %v", err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("the existing file changed")
	}
}

func TestWriteEnvFileGeneratesANewSecretEachTime(t *testing.T) {
	secrets := map[string]bool{}
	for range 2 {
		path, err := WriteEnvFile(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		values, err := LoadDotEnv(path)
		if err != nil {
			t.Fatal(err)
		}
		secrets[values["QW_SESSION_SECRET"]] = true
	}
	if len(secrets) != 2 {
		t.Fatal("the session secret repeats")
	}
}

func TestWriteEnvFileReportsAnUnusableHome(t *testing.T) {
	home := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(home, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteEnvFile(home); err == nil {
		t.Fatal("want an error")
	}
}

func TestFindEnvFilePrefersTheWorkingFolder(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	got, err := FindEnvFile(work, home)
	if err != nil || got != HomeEnvFile(home) {
		t.Fatalf("got %q, %v", got, err)
	}
	local := writeLocalEnv(t, work, 0o600)
	got, err = FindEnvFile(work, home)
	if err != nil || got != local {
		t.Fatalf("got %q, %v", got, err)
	}
}

func writeLocalEnv(t *testing.T, work string, mode os.FileMode) string {
	t.Helper()
	local := filepath.Join(work, ".env")
	if err := os.WriteFile(local, nil, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(local, mode); err != nil {
		t.Fatal(err)
	}
	return local
}

func TestFindEnvFileRefusesALocalFileThatOthersCanRead(t *testing.T) {
	work := t.TempDir()
	local := writeLocalEnv(t, work, 0o644)
	_, err := FindEnvFile(work, t.TempDir())
	if err == nil {
		t.Fatal("want an error")
	}
	if !strings.Contains(err.Error(), local) || !strings.Contains(err.Error(), "chmod 600 "+local) {
		t.Fatalf("error does not name the file and the fix: %v", err)
	}
}

func TestFindEnvFileRefusesGroupOrOtherBits(t *testing.T) {
	for _, mode := range []os.FileMode{0o640, 0o604, 0o660} {
		work := t.TempDir()
		writeLocalEnv(t, work, mode)
		if _, err := FindEnvFile(work, t.TempDir()); err == nil {
			t.Fatalf("mode %v: want an error", mode)
		}
	}
}

func TestFindEnvFileRefusesASymbolicLink(t *testing.T) {
	work, elsewhere := t.TempDir(), t.TempDir()
	target := writeLocalEnv(t, elsewhere, 0o600)
	if err := os.Symlink(target, filepath.Join(work, ".env")); err != nil {
		t.Fatal(err)
	}
	if _, err := FindEnvFile(work, t.TempDir()); err == nil {
		t.Fatal("want an error")
	}
}

func TestFindEnvFileRefusesAFolderNamedEnv(t *testing.T) {
	work := t.TempDir()
	if err := os.Mkdir(filepath.Join(work, ".env"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := FindEnvFile(work, t.TempDir()); err == nil {
		t.Fatal("want an error")
	}
}

func TestReadableByOthersReportsGroupAndOtherReadBits(t *testing.T) {
	home := t.TempDir()
	path := HomeEnvFile(home)
	if ReadableByOthers(path) {
		t.Fatal("a missing file is not readable by others")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !ReadableByOthers(path) {
		t.Fatal("want true for mode 0644")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if ReadableByOthers(path) {
		t.Fatal("want false for mode 0600")
	}
}
