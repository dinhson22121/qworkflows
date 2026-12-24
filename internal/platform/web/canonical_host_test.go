package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const canonicalPassThroughStatus = http.StatusTeapot

type canonicalCase struct {
	name    string
	base    string
	method  string
	target  string
	host    string
	accept  string
	tls     bool
	wantURL string
}

func serveCanonical(c canonicalCase) *httptest.ResponseRecorder {
	handler := CanonicalHost(c.base, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(canonicalPassThroughStatus)
	}))
	target := c.target
	if c.tls && target[0] == '/' {
		target = "https://" + c.host + target
	}
	req := httptest.NewRequest(c.method, target, nil)
	req.Host = c.host
	if c.accept != "" {
		req.Header.Set("Accept", c.accept)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestCanonicalHostRedirectsLoopbackAliasToConfiguredOrigin(t *testing.T) {
	tests := []canonicalCase{
		{name: "localhost GET keeps path and query", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/login?lang=vi", host: "localhost:8090", wantURL: "http://127.0.0.1:8090/login?lang=vi"},
		{name: "HEAD is redirected too", base: "http://127.0.0.1:8090", method: http.MethodHead, target: "/", host: "localhost:8090", wantURL: "http://127.0.0.1:8090/"},
		{name: "uppercase host name is matched", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "LOCALHOST:8090", wantURL: "http://127.0.0.1:8090/"},
		{name: "other loopback address is redirected", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "127.0.0.2:8090", wantURL: "http://127.0.0.1:8090/"},
		{name: "escaped path is kept escaped", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/a%20b/%2Fc", host: "localhost:8090", wantURL: "http://127.0.0.1:8090/a%20b/%2Fc"},
		{name: "double slash path stays on configured origin", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "//evil.example/x", host: "localhost:8090", wantURL: "http://127.0.0.1:8090//evil.example/x"},
		{name: "IPv6 request host in brackets", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "[::1]:8090", wantURL: "http://127.0.0.1:8090/"},
		{name: "IPv6 configured origin keeps brackets", base: "http://[::1]:8090", method: http.MethodGet, target: "/x", host: "localhost:8090", wantURL: "http://[::1]:8090/x"},
		{name: "request host without port uses default port", base: "http://localhost", method: http.MethodGet, target: "/", host: "127.0.0.1", wantURL: "http://localhost/"},
		{name: "https request without port uses 443", base: "https://localhost", method: http.MethodGet, target: "/", host: "127.0.0.1", tls: true, wantURL: "https://localhost/"},
		{name: "https configured origin with explicit port", base: "https://localhost:8443", method: http.MethodGet, target: "/", host: "127.0.0.1:8443", tls: true, wantURL: "https://localhost:8443/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveCanonical(tt)

			if rec.Code != http.StatusTemporaryRedirect {
				t.Fatalf("status = %d, want 307", rec.Code)
			}
			if got := rec.Header().Get("Location"); got != tt.wantURL {
				t.Fatalf("location = %q, want %q", got, tt.wantURL)
			}
		})
	}
}

func TestCanonicalHostPassesThroughWhenRedirectNotAllowed(t *testing.T) {
	tests := []canonicalCase{
		{name: "same host and port", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "127.0.0.1:8090"},
		{name: "different port", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "localhost:8091"},
		{name: "host without port is another port", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "localhost"},
		{name: "foreign host name", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "evil.example:8090"},
		{name: "foreign host with loopback-looking port", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: "localhost.evil.example:8090"},
		{name: "POST is not redirected", base: "http://127.0.0.1:8090", method: http.MethodPost, target: "/", host: "localhost:8090"},
		{name: "PUT is not redirected", base: "http://127.0.0.1:8090", method: http.MethodPut, target: "/", host: "localhost:8090"},
		{name: "health is not redirected", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/health", host: "localhost:8090"},
		{name: "api path is not redirected", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/api/agents", host: "localhost:8090"},
		{name: "event stream is not redirected", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/events", host: "localhost:8090", accept: "text/event-stream"},
		{name: "non-loopback base never redirects", base: "https://app.example", method: http.MethodGet, target: "/", host: "localhost:443"},
		{name: "non-loopback request host with loopback base", base: "http://localhost:8090", method: http.MethodGet, target: "/", host: "192.168.1.10:8090"},
		{name: "empty request host", base: "http://127.0.0.1:8090", method: http.MethodGet, target: "/", host: ":8090"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveCanonical(tt)

			if rec.Code != canonicalPassThroughStatus {
				t.Fatalf("status = %d, want pass-through %d", rec.Code, canonicalPassThroughStatus)
			}
		})
	}
}
