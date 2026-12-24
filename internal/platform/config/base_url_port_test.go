package config

import "testing"

func TestNormalizeBaseURLDropsDefaultPorts(t *testing.T) {
	tests := map[string]string{
		"https://Example.com:443":  "https://example.com",
		"http://localhost:80":      "http://localhost",
		"https://example.com:8443": "https://example.com:8443",
	}
	for raw, want := range tests {
		got, err := normalizeBaseURL(raw)
		if err != nil || got != want {
			t.Errorf("normalizeBaseURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}
