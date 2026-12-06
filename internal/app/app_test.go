package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

const testBaseURL = "http://127.0.0.1:8090"

func validConfig(t *testing.T) config.Config {
	t.Helper()
	return config.Config{
		BaseURL:            testBaseURL,
		SessionSecret:      strings.Repeat("s", 32),
		GoogleClientID:     "client-id",
		GoogleClientSecret: "client-secret",
		AllowedEmails:      []string{"dev@example.com"},
		RevocationsFile:    filepath.Join(t.TempDir(), "revocations.jsonl"),
	}
}

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	application, err := New(validConfig(t))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return application.Handler
}

func TestNewServesHealthWithSecurityHeaders(t *testing.T) {
	handler := newTestHandler(t)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("Content-Security-Policy header missing")
	}
	if rec.Body.String() != `{"status":"ok"}` {
		t.Errorf("body = %q", rec.Body.String())
	}
}

func TestNewRejectsUnsafeRequestsFromForeignOrigin(t *testing.T) {
	tests := []struct {
		name       string
		origin     string
		wantStatus int
	}{
		{name: "foreign origin is forbidden", origin: "http://evil.example", wantStatus: http.StatusForbidden},
		{name: "same origin passes the origin check and an unmatched method is treated as protected", origin: testBaseURL, wantStatus: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newTestHandler(t)
			req := httptest.NewRequest(http.MethodPost, "/health", nil)
			req.Header.Set("Origin", tt.origin)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestNewRejectsShortSessionSecret(t *testing.T) {
	cfg := validConfig(t)
	cfg.SessionSecret = "short"

	if _, err := New(cfg); err == nil {
		t.Fatal("New() error = nil, want short secret error")
	}
}

func TestNewFailsFastOnMissingGoogleCredentialsOrAllowlist(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*config.Config)
		wantErr string
	}{
		{name: "empty google client id", mutate: func(c *config.Config) { c.GoogleClientID = "" }, wantErr: "GOOGLE_CLIENT_ID"},
		{name: "empty google client secret", mutate: func(c *config.Config) { c.GoogleClientSecret = "" }, wantErr: "GOOGLE_CLIENT_SECRET"},
		{name: "empty allowlist", mutate: func(c *config.Config) { c.AllowedEmails = nil }, wantErr: "QW_ALLOWED_EMAILS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig(t)
			tt.mutate(&cfg)

			_, err := New(cfg)

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("New() error = %v, want mention of %s", err, tt.wantErr)
			}
		})
	}
}

func TestNewFailsFastWhenRevocationsFileCannotBeOpened(t *testing.T) {
	cfg := validConfig(t)
	cfg.RevocationsFile = t.TempDir()

	_, err := New(cfg)

	if err == nil || !strings.Contains(err.Error(), "session revocations") {
		t.Fatalf("New() error = %v, want session revocations failure", err)
	}
}

func TestProtectedRoutesRedirectToLoginWhileLoginAndHealthStayPublic(t *testing.T) {
	handler := newTestHandler(t)
	tests := []struct {
		path       string
		wantStatus int
	}{
		{"/", http.StatusSeeOther},
		{"/login", http.StatusOK},
		{"/health", http.StatusOK},
		{"/static/app.css", http.StatusOK},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

		if rec.Code != tt.wantStatus {
			t.Errorf("GET %s status = %d, want %d", tt.path, rec.Code, tt.wantStatus)
		}
	}
}

func TestLogoutFromForeignOriginIsForbidden(t *testing.T) {
	handler := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestRunBackgroundStartsTasksUntilContextIsCancelled(t *testing.T) {
	started := make(chan struct{})
	application := &App{background: []func(context.Context){func(ctx context.Context) {
		close(started)
		<-ctx.Done()
	}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	application.RunBackground(ctx)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("background task did not start")
	}
}

func TestAgentRoutesRequireAuthentication(t *testing.T) {
	handler := newTestHandler(t)
	for _, path := range []string{"/api/events", "/api/agents/x/messages"} {
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s status = %d, want 401", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/agents/x", nil))
	if rec.Code != http.StatusSeeOther {
		t.Errorf("GET /agents/x status = %d, want 303", rec.Code)
	}
}
