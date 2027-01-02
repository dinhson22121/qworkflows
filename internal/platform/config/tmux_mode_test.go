package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestTmuxModeDefaultsToView(t *testing.T) {
	mode, err := ParseTmuxMode("  ")
	if err != nil || mode != TmuxView {
		t.Fatalf("mode = %q, %v", mode, err)
	}
}

func TestTmuxModeAcceptsOnlyTheThreeValues(t *testing.T) {
	for raw, want := range map[string]TmuxMode{"off": TmuxOff, " write ": TmuxWrite, "view": TmuxView} {
		if mode, err := ParseTmuxMode(raw); err != nil || mode != want {
			t.Errorf("ParseTmuxMode(%q) = %q, %v", raw, mode, err)
		}
	}
	for _, raw := range []string{"on", "WRITE", "1"} {
		if _, err := ParseTmuxMode(raw); err == nil {
			t.Errorf("ParseTmuxMode(%q) accepted", raw)
		}
	}
}

func TestFromEnvReadsTmuxModeAndFailsOnBadValue(t *testing.T) {
	values := map[string]string{"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "s", "QW_ALLOWED_EMAILS": "a@b.c", "QW_SESSION_SECRET": strings.Repeat("s", 32)}
	home := t.TempDir()
	cfg, err := FromEnv(func(key string) string { return values[key] }, home)
	if err != nil || cfg.TmuxMode != TmuxView {
		t.Fatalf("default mode = %q, %v", cfg.TmuxMode, err)
	}
	values["QW_TMUX"] = "write"
	cfg, err = FromEnv(func(key string) string { return values[key] }, filepath.Join(home, "x"))
	if err != nil || cfg.TmuxMode != TmuxWrite {
		t.Fatalf("write mode = %q, %v", cfg.TmuxMode, err)
	}
	values["QW_TMUX"] = "yes please"
	if _, err := FromEnv(func(key string) string { return values[key] }, home); err == nil {
		t.Fatal("bad QW_TMUX must stop the start")
	}
}

func TestTmuxWriteStartsOnlyOnThisMachine(t *testing.T) {
	cases := []struct {
		addr, base, mode string
		ok               bool
	}{
		{"127.0.0.1:8090", "", "write", true},
		{"[::1]:8090", "http://localhost:8090", "write", true},
		{"0.0.0.0:8090", "http://127.0.0.1:8090", "write", false},
		{":8090", "http://127.0.0.1:8090", "write", false},
		{"192.168.1.5:8090", "http://127.0.0.1:8090", "write", false},
		{"127.0.0.1:8090", "https://qw.example.test", "write", false},
		{"0.0.0.0:8090", "https://qw.example.test", "view", true},
	}
	for _, tc := range cases {
		values := map[string]string{
			"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "s", "QW_ALLOWED_EMAILS": "a@b.c",
			"QW_SESSION_SECRET": strings.Repeat("s", 32), "QW_ADDR": tc.addr, "QW_BASE_URL": tc.base, "QW_TMUX": tc.mode,
		}
		_, err := FromEnv(func(key string) string { return values[key] }, t.TempDir())
		if (err == nil) != tc.ok {
			t.Errorf("%s on %s as %s: err = %v, want ok = %v", tc.mode, tc.addr, tc.base, err, tc.ok)
		}
	}
}
