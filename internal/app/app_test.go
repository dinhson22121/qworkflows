package app

import (
	"context"
	accountsdomain "github.com/dinhson22121/qworkflows/internal/accounts/domain"
	accountsinfra "github.com/dinhson22121/qworkflows/internal/accounts/infrastructure"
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
	cfg := validConfig(t)
	cfg.AuditLogPath = filepath.Join(t.TempDir(), "audit.jsonl")
	application, err := New(cfg)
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

	wait := application.RunBackground(ctx)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("background task did not start")
	}
	if wait(20 * time.Millisecond) {
		t.Fatal("wait reported done while a task is still running")
	}
	cancel()
	if !wait(2 * time.Second) {
		t.Fatal("wait did not observe the task finishing after cancel")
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

func authedRequest(t *testing.T, path string) *http.Request {
	t.Helper()
	codec, err := accountsinfra.NewHMACSessionCodec([]byte(strings.Repeat("s", 32)), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	token, err := codec.Encode(accountsdomain.NewSession("test-session-id", "dev@example.com", "Dev", time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: "qw_session", Value: token})
	return req
}

func TestAuthenticatedUserSeesDashboardAndSecurityHeaders(t *testing.T) {
	handler := newTestHandler(t)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, authedRequest(t, "/?range=week"))

	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `id="live"`) || strings.Contains(body, " style=") {
		t.Fatalf("status=%d body=%.200s", rec.Code, body)
	}
	if strings.Contains(body, "qgate") || rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("dashboard mentions qgate or misses the CSP header")
	}
}

func TestAuthenticatedUserCanOpenUnknownAgentGets404(t *testing.T) {
	handler := newTestHandler(t)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, authedRequest(t, "/agents/nope"))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestWorkspaceRouteRendersForAuthenticatedUserWithoutLimitsKPIs(t *testing.T) {
	handler := newTestHandler(t)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, authedRequest(t, "/workspace?agent=bad%20id"))

	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `id="agent-search"`) || strings.Contains(body, " style=") {
		t.Fatalf("status=%d body=%.200s", rec.Code, body)
	}
}

func TestLeadChatRoutesRequireAuthenticationAndRenderForUser(t *testing.T) {
	handler := newTestHandler(t)

	anon := httptest.NewRecorder()
	handler.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/api/leads", nil))
	authed := httptest.NewRecorder()
	handler.ServeHTTP(authed, authedRequest(t, "/api/leads"))
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, authedRequest(t, "/chat?new=1"))

	if anon.Code == http.StatusOK || authed.Code != http.StatusOK || page.Code != http.StatusOK {
		t.Fatalf("anon=%d authed=%d page=%d", anon.Code, authed.Code, page.Code)
	}
	if !strings.Contains(page.Body.String(), `id="chat-start"`) {
		t.Fatal("/chat?new=1 must render the start form")
	}
	legacy := httptest.NewRecorder()
	handler.ServeHTTP(legacy, authedRequest(t, "/workspace?panel=chat&new=1"))
	if legacy.Code != http.StatusSeeOther || legacy.Header().Get("Location") != "/workspace?new=1" {
		t.Fatalf("legacy chat link status=%d loc=%q", legacy.Code, legacy.Header().Get("Location"))
	}
}

func TestSessionProbeAnswersOnlyForSignedInUsers(t *testing.T) {
	handler := newTestHandler(t)

	anon := httptest.NewRecorder()
	handler.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, "/api/session", nil))
	authed := httptest.NewRecorder()
	handler.ServeHTTP(authed, authedRequest(t, "/api/session"))

	if anon.Code != http.StatusUnauthorized || authed.Code != http.StatusNoContent {
		t.Fatalf("anon=%d authed=%d", anon.Code, authed.Code)
	}
}
