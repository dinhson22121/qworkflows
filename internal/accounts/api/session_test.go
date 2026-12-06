package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

func (fx *fixture) sessionCookie(t *testing.T, email string, issuedAt time.Time) *http.Cookie {
	t.Helper()
	token, err := fx.codec.Encode(domain.NewSession(testSessionID, email, "Name", issuedAt))
	if err != nil {
		t.Fatalf("encode session: %v", err)
	}
	return &http.Cookie{Name: fx.sessionName, Value: token}
}

func TestLogoutClearsSessionCookieAndRedirectsToLogin(t *testing.T) {
	fx := newFixture(t, true)

	rec := fx.serve(fx.root, newRequest(http.MethodPost, "/auth/logout", fx.sessionCookie(t, testOwner, testNow)))

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("status = %d location = %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
	}
	cleared := cookieNamed(rec, fx.sessionName)
	if cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Fatalf("session cookie not cleared: %+v", cleared)
	}
}

func TestLogoutRevokesSessionSoOldCookieStopsAuthenticating(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	fx.mount(http.MethodGet, "/dashboard", "private")
	cookie := fx.sessionCookie(t, testOwner, testNow)
	if before := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", cookie)); before.Code != http.StatusOK {
		t.Fatalf("pre-logout status = %d, want 200", before.Code)
	}

	fx.serve(fx.root, newRequest(http.MethodPost, "/auth/logout", cookie))
	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", cookie))

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("replayed cookie status = %d location = %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRequireAuthRejectsSessionWhoseEmailIsNoLongerAllowlisted(t *testing.T) {
	fx := newFixture(t, false, "someone-else@example.com")
	fx.mount(http.MethodGet, "/dashboard", "private")

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", fx.sessionCookie(t, testOwner, testNow)))

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("status = %d location = %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRequireAuthDecidesPublicAccessByMatchedRoute(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{name: "login is public", method: http.MethodGet, path: "/login", wantStatus: http.StatusOK},
		{name: "google start is public", method: http.MethodGet, path: "/auth/google", wantStatus: http.StatusFound},
		{name: "lang switch is public", method: http.MethodGet, path: "/auth/lang/en", wantStatus: http.StatusSeeOther},
		{name: "unknown auth path is protected", method: http.MethodGet, path: "/auth/x", wantStatus: http.StatusSeeOther},
		{name: "callback with trailing slash is protected", method: http.MethodGet, path: "/auth/google/callback/", wantStatus: http.StatusSeeOther},
		{name: "lang switch with extra segment is protected", method: http.MethodGet, path: "/auth/lang/vi/x", wantStatus: http.StatusSeeOther},
		{name: "logout by get is protected", method: http.MethodGet, path: "/auth/logout", wantStatus: http.StatusSeeOther},
		{name: "unmatched path falls to protected catch-all", method: http.MethodGet, path: "/missing", wantStatus: http.StatusSeeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false, testOwner)
			fx.mount(http.MethodGet, "/", "catch-all")
			fx.mount(http.MethodGet, "/dashboard", "private")

			rec := fx.serve(fx.root, newRequest(tt.method, tt.path))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestRequireAuthAllowsProtectedRouteWithValidSessionBehindCatchAll(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	fx.mount(http.MethodGet, "/", "catch-all")
	fx.mount(http.MethodGet, "/dashboard", "private")

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", fx.sessionCookie(t, testOwner, testNow)))

	if rec.Code != http.StatusOK || rec.Body.String() != "private" {
		t.Fatalf("status = %d body = %q, want 200 private", rec.Code, rec.Body.String())
	}
}

func TestRequireAuthPassesPublicPathsWithoutSession(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		status int
	}{
		{name: "login page", method: http.MethodGet, path: "/login", status: http.StatusOK},
		{name: "health", method: http.MethodGet, path: "/health", status: http.StatusOK},
		{name: "static asset", method: http.MethodGet, path: "/static/login.css", status: http.StatusOK},
		{name: "google start", method: http.MethodGet, path: "/auth/google", status: http.StatusFound},
		{name: "language switch", method: http.MethodGet, path: "/auth/lang/en", status: http.StatusSeeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false)
			fx.mount(http.MethodGet, "/health", "ok")
			fx.mount(http.MethodGet, "/static/", "asset")

			rec := fx.serve(fx.root, newRequest(tt.method, tt.path))

			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d", rec.Code, tt.status)
			}
		})
	}
}

func TestRequireAuthRedirectsBrowserGETWithoutSession(t *testing.T) {
	fx := newFixture(t, false)
	fx.mount(http.MethodGet, "/dashboard", "private")

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard"))

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("status = %d location = %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRequireAuthReturns401ForNonBrowserRequests(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		accept string
	}{
		{name: "post without session", method: http.MethodPost, path: "/dashboard"},
		{name: "event stream", method: http.MethodGet, path: "/dashboard", accept: "text/event-stream"},
		{name: "api path", method: http.MethodGet, path: "/api/items"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false)
			fx.mount(http.MethodGet, "/dashboard", "private")
			fx.mount(http.MethodGet, "/api/items", "items")
			req := newRequest(tt.method, tt.path)
			if tt.accept != "" {
				req.Header.Set("Accept", tt.accept)
			}

			rec := fx.serve(fx.root, req)

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
	}
}

func TestRequireAuthAllowsValidSessionAndExposesSession(t *testing.T) {
	fx := newFixture(t, true, testOwner)
	fx.mountSessionEcho("/dashboard")

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", fx.sessionCookie(t, testOwner, testNow)))

	if rec.Code != http.StatusOK || rec.Body.String() != testOwner {
		t.Fatalf("status = %d body = %q, want 200 with session email", rec.Code, rec.Body.String())
	}
}

func TestRequireAuthRejectsExpiredSessionAndClearsCookie(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	fx.mount(http.MethodGet, "/dashboard", "private")
	expiredIssue := testNow.Add(-domain.SessionTTL - time.Hour)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", fx.sessionCookie(t, testOwner, expiredIssue)))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if cleared := cookieNamed(rec, fx.sessionName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expired session cookie not cleared: %+v", cleared)
	}
}

func TestRequireAuthRejectsGarbageSessionCookie(t *testing.T) {
	fx := newFixture(t, false)
	fx.mount(http.MethodGet, "/dashboard", "private")

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", &http.Cookie{Name: fx.sessionName, Value: "not-a-token"}))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
}

func TestSessionFromReportsMissingSession(t *testing.T) {
	if _, ok := SessionFrom(context.Background()); ok {
		t.Fatal("SessionFrom must report no session on a bare context")
	}
}

func TestLogoutReturns500AndClearsCookieWhenRevokeFails(t *testing.T) {
	fx := newFixtureWithRevocations(t, true, failingRevocations{revokeErr: errFakeExchange}, testOwner)

	rec := fx.serve(fx.root, newRequest(http.MethodPost, "/auth/logout", fx.sessionCookie(t, testOwner, testNow)))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if cleared := cookieNamed(rec, fx.sessionName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("session cookie not cleared: %+v", cleared)
	}
}

func TestLogoutRedirectsWithoutRevokingWhenNoSessionCookie(t *testing.T) {
	fx := newFixtureWithRevocations(t, false, failingRevocations{revokeErr: errFakeExchange}, testOwner)

	rec := fx.serve(fx.root, newRequest(http.MethodPost, "/auth/logout"))

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("status = %d location = %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
	}
}

func TestRequireAuthKeepsCookieAndReturns503WhenStoreUnavailable(t *testing.T) {
	fx := newFixtureWithRevocations(t, true, failingRevocations{isRevokedErr: errFakeExchange}, testOwner)
	fx.mount(http.MethodGet, "/dashboard", "private")

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", fx.sessionCookie(t, testOwner, testNow)))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("location = %q, want no redirect on store failure", loc)
	}
	if cookieNamed(rec, fx.sessionName) != nil {
		t.Fatal("session cookie must be kept when the store is unavailable")
	}
}

func TestRequireAuthClearsCookieForRevokedSession(t *testing.T) {
	fx := newFixture(t, true, testOwner)
	fx.mount(http.MethodGet, "/dashboard", "private")
	cookie := fx.sessionCookie(t, testOwner, testNow)
	fx.serve(fx.root, newRequest(http.MethodPost, "/auth/logout", cookie))

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/dashboard", cookie))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", rec.Code)
	}
	if cleared := cookieNamed(rec, fx.sessionName); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("revoked session cookie not cleared: %+v", cleared)
	}
}

func (fx *fixture) mount(method, path, body string) {
	fx.mux.HandleFunc(method+" "+path, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	})
}

func (fx *fixture) mountSessionEcho(path string) {
	fx.mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		session, ok := SessionFrom(r.Context())
		if !ok || !strings.EqualFold(session.Email, testOwner) {
			http.Error(w, "missing session", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(session.Email))
	})
}
