package config

import (
	"errors"
	"os"
	"path/filepath"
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
	if got := FindEnvFile(work, home); got != HomeEnvFile(home) {
		t.Fatalf("got %q", got)
	}
	local := filepath.Join(work, ".env")
	if err := os.WriteFile(local, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := FindEnvFile(work, home); got != local {
		t.Fatalf("got %q", got)
	}
}
