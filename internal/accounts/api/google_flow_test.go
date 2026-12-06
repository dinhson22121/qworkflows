package api

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	loginCookieMaxAgeSeconds = 10 * 60
	sessionMaxAgeSeconds     = 7 * 24 * 60 * 60
)

func startLogin(t *testing.T, fx *fixture) *http.Cookie {
	t.Helper()
	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google"))
	if rec.Code != http.StatusFound {
		t.Fatalf("start status = %d, want 302", rec.Code)
	}
	cookie := cookieNamed(rec, fx.loginName)
	if cookie == nil {
		t.Fatal("login cookie not set on start")
	}
	return cookie
}

func TestStartGoogleRedirectsWithPKCEAndSetsLoginCookie(t *testing.T) {
	fx := newFixture(t, false)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google"))

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	location := rec.Header().Get("Location")
	if !strings.HasPrefix(location, testAuthURL+"?state=state-1&nonce=nonce-1&code_challenge=") {
		t.Fatalf("location = %q", location)
	}
	cookie := cookieNamed(rec, "qw_login")
	if cookie == nil {
		t.Fatal("login cookie missing")
	}
	if strings.Contains(cookie.Value, "verifier-1") {
		t.Fatal("login cookie must not carry the code verifier in clear text")
	}
	assertCookieAttributes(t, cookie, cookieExpectation{maxAge: loginCookieMaxAgeSeconds, secure: false})
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
}

func TestStartGoogleUsesHostPrefixedCookiesWhenSecure(t *testing.T) {
	fx := newFixture(t, true)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google"))

	cookie := cookieNamed(rec, "__Host-qw_login")
	if cookie == nil {
		t.Fatal("__Host-qw_login cookie missing in secure mode")
	}
	assertCookieAttributes(t, cookie, cookieExpectation{maxAge: loginCookieMaxAgeSeconds, secure: true})
}

func TestGoogleCallbackIssuesSessionCookieAndClearsLoginCookie(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	login := startLogin(t, fx)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback?state=state-1&code=code-1", login))

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("status = %d location = %q, want 303 /", rec.Code, rec.Header().Get("Location"))
	}
	session := cookieNamed(rec, "qw_session")
	if session == nil {
		t.Fatal("session cookie missing")
	}
	assertCookieAttributes(t, session, cookieExpectation{maxAge: sessionMaxAgeSeconds, secure: false})
	if cleared := cookieNamed(rec, "qw_login"); cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("login cookie not cleared: %+v", cleared)
	}
	claims, err := fx.codec.Decode(session.Value, testNow)
	if err != nil || claims.Email != testOwner || claims.Name != testOwnerName {
		t.Fatalf("issued session = %+v err = %v", claims, err)
	}
	if want := testNow.Add(domain.SessionTTL); !claims.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", claims.ExpiresAt, want)
	}
}

func TestGoogleCallbackFailureCasesRenderFailedMessage(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		mutate     func(fx *fixture)
		dropLogin  bool
		wantStatus int
	}{
		{name: "missing login cookie", query: "?state=state-1&code=code-1", dropLogin: true, wantStatus: http.StatusBadRequest},
		{name: "provider error", query: "?error=access_denied", wantStatus: http.StatusBadRequest},
		{name: "state mismatch", query: "?state=forged&code=code-1", wantStatus: http.StatusUnauthorized},
		{name: "nonce mismatch", query: "?state=state-1&code=code-1", mutate: func(fx *fixture) { fx.identity.claims.Nonce = "other" }, wantStatus: http.StatusUnauthorized},
		{name: "unverified email", query: "?state=state-1&code=code-1", mutate: func(fx *fixture) { fx.identity.claims.EmailVerified = false }, wantStatus: http.StatusUnauthorized},
		{name: "exchange failure", query: "?state=state-1&code=code-1", mutate: func(fx *fixture) { fx.identity.exchangeErr = errFakeExchange }, wantStatus: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false, testOwner)
			login := startLogin(t, fx)
			if tt.mutate != nil {
				tt.mutate(fx)
			}
			var cookies []*http.Cookie
			if !tt.dropLogin {
				cookies = append(cookies, login)
			}

			cookies = append(cookies, &http.Cookie{Name: i18n.CookieName, Value: "en"})

			rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback"+tt.query, cookies...))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if !strings.Contains(rec.Body.String(), "Sign-in failed. Please try again.") {
				t.Fatal("expected the generic failed-login message")
			}
			if cookieNamed(rec, "qw_session") != nil {
				t.Fatal("no session cookie may be issued on failure")
			}
		})
	}
}

func TestGoogleCallbackRejectsUnsignedLoginCookie(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	planted := base64.RawURLEncoding.EncodeToString([]byte(`{"s":"state-1","n":"nonce-1","v":"verifier-1"}`))

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback?state=state-1&code=code-1", &http.Cookie{Name: fx.loginName, Value: planted}))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an unsigned login cookie", rec.Code)
	}
	if cookieNamed(rec, fx.sessionName) != nil {
		t.Fatal("no session cookie may be issued for a planted login cookie")
	}
}

func TestGoogleCallbackRendersDeniedScreenWithEscapedEmail(t *testing.T) {
	fx := newFixture(t, false, testOwner)
	login := startLogin(t, fx)
	fx.identity.claims.Email = "<b>x</b>@evil.test"

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/google/callback?state=state-1&code=code-1", login))

	body := rec.Body.String()
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if !strings.Contains(body, "&lt;b&gt;x&lt;/b&gt;@evil.test") {
		t.Fatal("denied email must be HTML-escaped in the body")
	}
	if strings.Contains(body, "<b>x</b>@evil.test") {
		t.Fatal("raw email markup leaked into the body")
	}
	if cookieNamed(rec, "qw_session") != nil {
		t.Fatal("no session cookie may be issued for a denied email")
	}
}

type cookieExpectation struct {
	maxAge int
	secure bool
}

func assertCookieAttributes(t *testing.T, cookie *http.Cookie, want cookieExpectation) {
	t.Helper()
	if !cookie.HttpOnly {
		t.Errorf("%s: HttpOnly = false", cookie.Name)
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("%s: SameSite = %v, want Lax", cookie.Name, cookie.SameSite)
	}
	if cookie.Secure != want.secure {
		t.Errorf("%s: Secure = %v, want %v", cookie.Name, cookie.Secure, want.secure)
	}
	if cookie.MaxAge != want.maxAge {
		t.Errorf("%s: MaxAge = %d, want %d", cookie.Name, cookie.MaxAge, want.maxAge)
	}
	if cookie.Path != "/" {
		t.Errorf("%s: Path = %q, want /", cookie.Name, cookie.Path)
	}
}
