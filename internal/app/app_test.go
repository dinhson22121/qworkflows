package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

const testBaseURL = "http://127.0.0.1:8090"

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	handler, err := New(config.Config{BaseURL: testBaseURL})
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
