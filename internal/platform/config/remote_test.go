package config

import (
	"path/filepath"
	"testing"
)

func remoteEnv(overrides map[string]string) map[string]string {
	base := map[string]string{"QW_REMOTE_ADDR": ":8443", "QW_REMOTE_URL": "https://home.example.net"}
	for k, v := range overrides {
		base[k] = v
	}
	return withEnv(base)
}

func TestRemoteSettingsOffWhenUnset(t *testing.T) {
	cfg, err := FromEnv(envFrom(requiredEnv()), "/home/dev")

	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	if cfg.Remote.Enabled() {
		t.Fatalf("remote enabled without settings: %+v", cfg.Remote)
	}
}

func TestRemoteSettingsParseHostPortAndDefaultDir(t *testing.T) {
	cfg, err := FromEnv(envFrom(remoteEnv(nil)), "/home/dev")

	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	got := cfg.Remote
	if got.Addr != ":8443" || got.Host != "home.example.net" || got.Port != "" {
		t.Fatalf("remote = %+v", got)
	}
	if want := filepath.Join("/home/dev", ".qworkflows", "remote"); got.Dir != want {
		t.Fatalf("Dir = %q, want %q", got.Dir, want)
	}
	if got.Origin() != "https://home.example.net" {
		t.Fatalf("Origin() = %q", got.Origin())
	}
}

func TestRemoteSettingsAcceptsIPAndPortAndCustomDir(t *testing.T) {
	cases := []struct {
		url, host, port, origin string
	}{
		{"https://203.0.113.7", "203.0.113.7", "", "https://203.0.113.7"},
		{"https://[2001:db8::1]:9443", "2001:db8::1", "9443", "https://[2001:db8::1]:9443"},
		{"https://Home-Box.local:443", "home-box.local", "", "https://home-box.local"},
		{"https://qworkflows", "qworkflows", "", "https://qworkflows"},
	}
	for _, tc := range cases {
		cfg, err := FromEnv(envFrom(remoteEnv(map[string]string{"QW_REMOTE_URL": tc.url, "QW_REMOTE_DIR": "/srv/r"})), "/home/dev")

		if err != nil {
			t.Fatalf("%s: FromEnv() error = %v", tc.url, err)
		}
		if cfg.Remote.Host != tc.host || cfg.Remote.Port != tc.port || cfg.Remote.Origin() != tc.origin || cfg.Remote.Dir != "/srv/r" {
			t.Fatalf("%s: remote = %+v origin=%s", tc.url, cfg.Remote, cfg.Remote.Origin())
		}
	}
}

func TestRemoteSettingsRejectsInvalidCombinations(t *testing.T) {
	cases := map[string]map[string]string{
		"addr without url":    {"QW_REMOTE_URL": ""},
		"url without addr":    {"QW_REMOTE_ADDR": ""},
		"public base url":     {"QW_BASE_URL": "https://qw.example.net"},
		"wildcard local addr": {"QW_ADDR": ":8090", "QW_BASE_URL": "http://127.0.0.1:8090"},
		"bad listen addr":     {"QW_REMOTE_ADDR": "8443"},
		"non numeric listen":  {"QW_REMOTE_ADDR": ":https"},
		"http scheme":         {"QW_REMOTE_URL": "http://home.example.net"},
		"path":                {"QW_REMOTE_URL": "https://home.example.net/x"},
		"query":               {"QW_REMOTE_URL": "https://home.example.net?x=1"},
		"user info":           {"QW_REMOTE_URL": "https://u@home.example.net"},
		"loopback host":       {"QW_REMOTE_URL": "https://127.0.0.1:8443"},
		"localhost":           {"QW_REMOTE_URL": "https://localhost"},
		"invalid label":       {"QW_REMOTE_URL": "https://bad_name.example"},
		"bad port":            {"QW_REMOTE_URL": "https://home.example.net:99999"},
		"empty label":         {"QW_REMOTE_URL": "https://home..example.net"},
		"unspecified ip":      {"QW_REMOTE_URL": "https://0.0.0.0"},
	}
	for name, overrides := range cases {
		_, err := FromEnv(envFrom(remoteEnv(overrides)), "/home/dev")

		if err == nil {
			t.Fatalf("%s: FromEnv() accepted %v", name, overrides)
		}
	}
}

func TestRemoteSettingsAllowsWriteTmuxBesideRemote(t *testing.T) {
	cfg, err := FromEnv(envFrom(remoteEnv(map[string]string{"QW_TMUX": "write"})), "/home/dev")

	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	if !cfg.Remote.Enabled() || cfg.TmuxMode != TmuxWrite {
		t.Fatalf("remote=%+v tmux=%s", cfg.Remote, cfg.TmuxMode)
	}
}
