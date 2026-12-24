package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func serveWithHeaders(t *testing.T, hsts bool) http.Header {
	t.Helper()
	handler := SecurityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), hsts)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Header()
}

func TestSecurityHeadersSendsHSTSOnlyForHTTPS(t *testing.T) {
	if got := serveWithHeaders(t, true).Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Fatalf("HSTS = %q, want max-age=31536000 without includeSubDomains", got)
	}
	if got := serveWithHeaders(t, false).Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("HSTS over plain HTTP = %q, want none", got)
	}
}

func TestOriginOfDropsDefaultPorts(t *testing.T) {
	tests := map[string]string{
		"https://example.com:443/chat": "https://example.com",
		"http://localhost:80/x":        "http://localhost",
		"https://example.com:8443/":    "https://example.com:8443",
		"http://[::1]:80/":             "http://[::1]",
	}
	for raw, want := range tests {
		if got, ok := OriginOf(raw); !ok || got != want {
			t.Errorf("OriginOf(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}
