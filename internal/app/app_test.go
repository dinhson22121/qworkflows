package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

const testBaseURL = "http://127.0.0.1:8090"

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	handler, err := New(config.Config{
		BaseURL:            testBaseURL,
		SessionSecret:      strings.Repeat("s", 32),
		GoogleClientID:     "client-id",
		GoogleClientSecret: "client-secret",
		AllowedEmails:      []string{"dev@example.com"},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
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
		{name: "same origin passes the origin check", origin: testBaseURL, wantStatus: http.StatusMethodNotAllowed},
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
	if _, err := New(config.Config{BaseURL: testBaseURL, SessionSecret: "short"}); err == nil {
		t.Fatal("New() error = nil, want short secret error")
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
