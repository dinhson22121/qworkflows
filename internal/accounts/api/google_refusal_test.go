package api

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	expiredNoticeEN = "This sign-in link expired or was opened from another address."
	failedNoticeEN  = "Sign-in failed. Please try again."
)

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func assertSingleLogLine(t *testing.T, logs *bytes.Buffer, wantMessage string) {
	t.Helper()
	if wantMessage == "" {
		if logs.Len() != 0 {
			t.Fatalf("expected no log line, got %q", logs.String())
		}
		return
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], `msg="`+wantMessage+`"`) {
		t.Fatalf("log = %q, want one line with message %q", logs.String(), wantMessage)
	}
}

func signedInCookie(t *testing.T, fx *fixture) *http.Cookie {
	t.Helper()
	login := startLogin(t, fx)
	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback?state=state-1&code=code-1", login))
	session := cookieNamed(rec, fx.sessionName)
	if session == nil {
		t.Fatal("session cookie missing after sign-in")
	}
	return session
}

func noLoginCookie(*testing.T, *fixture) []*http.Cookie {
	return nil
}

func unsignedLoginCookie(*testing.T, *fixture) []*http.Cookie {
	planted := base64.RawURLEncoding.EncodeToString([]byte(`{"s":"state-1","n":"nonce-1","v":"verifier-1"}`))
	return []*http.Cookie{{Name: "qw_login", Value: planted}}
}

func sessionOnlyCookie(t *testing.T, fx *fixture) []*http.Cookie {
	return []*http.Cookie{signedInCookie(t, fx)}
}

func assertWithoutAttemptResponse(t *testing.T, fx *fixture, rec *httptest.ResponseRecorder, wantStatus int, wantNotice string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d", rec.Code, wantStatus)
	}
	if wantStatus == http.StatusSeeOther && rec.Header().Get("Location") != "/" {
		t.Fatalf("location = %q, want /", rec.Header().Get("Location"))
	}
	if wantNotice != "" && !strings.Contains(rec.Body.String(), wantNotice) {
		t.Fatal("expected the expired-login notice")
	}
	if wantNotice != "" && strings.Contains(rec.Body.String(), failedNoticeEN) {
		t.Fatal("expired login must not show the generic failure")
	}
	if wantStatus != http.StatusSeeOther && cookieNamed(rec, fx.sessionName) != nil {
		t.Fatal("no session cookie may be issued without a login attempt")
	}
}

func TestGoogleCallbackWithoutUsableAttempt(t *testing.T) {
	tests := []struct {
		name       string
		cookies    func(t *testing.T, fx *fixture) []*http.Cookie
		wantStatus int
		wantNotice string
		wantLog    string
	}{
		{name: "missing login cookie renders expired notice", cookies: noLoginCookie, wantStatus: http.StatusBadRequest, wantNotice: expiredNoticeEN, wantLog: "login cookie missing"},
		{name: "unsigned login cookie renders expired notice", cookies: unsignedLoginCookie, wantStatus: http.StatusBadRequest, wantNotice: expiredNoticeEN, wantLog: "login attempt expired or invalid"},
		{name: "valid session redirects to dashboard without a log line", cookies: sessionOnlyCookie, wantStatus: http.StatusSeeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false, testOwner)
			logs := captureLogs(t)
			cookies := append(tt.cookies(t, fx), &http.Cookie{Name: i18n.CookieName, Value: "en"})

			rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback?state=state-1&code=code-1", cookies...))

			assertWithoutAttemptResponse(t, fx, rec, tt.wantStatus, tt.wantNotice)
			assertSingleLogLine(t, logs, tt.wantLog)
		})
	}
}

func TestGoogleCallbackProviderErrorLogsOnlySafeCode(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		wantCode string
	}{
		{name: "lowercase code is logged", query: "?error=access_denied", wantCode: "access_denied"},
		{name: "unsafe free text is not logged", query: "?error=bad%20code%20leak", wantCode: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false, testOwner)
			login := startLogin(t, fx)
			logs := captureLogs(t)

			rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback"+tt.query, login, &http.Cookie{Name: i18n.CookieName, Value: "en"}))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if !strings.Contains(rec.Body.String(), failedNoticeEN) {
				t.Fatal("provider error must render the generic failure")
			}
			assertSingleLogLine(t, logs, "provider returned an error")
			logged := logs.String()
			if tt.wantCode == "" && strings.Contains(logged, "code=") {
				t.Fatalf("unsafe provider code must not be logged: %q", logged)
			}
			if tt.wantCode != "" && !strings.Contains(logged, "code="+tt.wantCode) {
				t.Fatalf("log = %q, want code=%s", logged, tt.wantCode)
			}
			if strings.Contains(logged, "leak") {
				t.Fatalf("provider free text leaked into log: %q", logged)
			}
		})
	}
}
