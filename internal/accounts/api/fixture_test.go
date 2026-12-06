package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/accounts/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	testSecret    = "0123456789abcdef0123456789abcdef"
	testAuthURL   = "https://idp.test/auth"
	testOwner     = "owner@example.com"
	testOwnerName = "Owner"
)

var (
	testNow         = time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	errFakeExchange = errors.New("exchange failed")
)

type fakeIdentity struct {
	claims      application.IDTokenClaims
	exchangeErr error
}

func (f *fakeIdentity) AuthCodeURL(state, nonce, codeChallenge string) string {
	return testAuthURL + "?state=" + state + "&nonce=" + nonce + "&code_challenge=" + codeChallenge
}

func (f *fakeIdentity) Exchange(_ context.Context, _, _ string) (application.IDTokenClaims, error) {
	return f.claims, f.exchangeErr
}

type sequenceTokens struct {
	values []string
}

func (s *sequenceTokens) Random() (string, error) {
	if len(s.values) == 0 {
		return "", errors.New("no tokens left")
	}
	value := s.values[0]
	s.values = s.values[1:]
	return value, nil
}

type fixture struct {
	identity    *fakeIdentity
	codec       *infrastructure.HMACSessionCodec
	mux         *http.ServeMux
	root        http.Handler
	loginName   string
	sessionName string
	secure      bool
}

func newFixture(t *testing.T, secure bool, allowed ...string) *fixture {
	t.Helper()
	identity := &fakeIdentity{claims: validClaims()}
	codec, err := infrastructure.NewHMACSessionCodec([]byte(testSecret))
	if err != nil {
		t.Fatalf("new codec: %v", err)
	}
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		t.Fatalf("new renderer: %v", err)
	}
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	clock := application.Clock(func() time.Time { return testNow })
	deps := Deps{
		StartLogin:    application.NewStartLogin(identity, &sequenceTokens{values: []string{"state-1", "nonce-1", "verifier-1"}}),
		CompleteLogin: application.NewCompleteLogin(identity, domain.NewAllowlist(allowed), codec, clock),
		CurrentUser:   application.NewCurrentUser(codec, clock),
		CookieSecure:  secure,
		Renderer:      renderer,
		Bundle:        bundle,
	}
	mux := http.NewServeMux()
	Register(mux, deps)
	fx := &fixture{identity: identity, codec: codec, mux: mux, secure: secure, loginName: "qw_login", sessionName: "qw_session"}
	if secure {
		fx.loginName = "__Host-qw_login"
		fx.sessionName = "__Host-qw_session"
	}
	fx.root = RequireAuth(deps)(mux)
	return fx
}

func validClaims() application.IDTokenClaims {
	return application.IDTokenClaims{Subject: "sub-1", Email: testOwner, EmailVerified: true, Name: testOwnerName, Nonce: "nonce-1"}
}

func (fx *fixture) serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func newRequest(method, target string, cookies ...*http.Cookie) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return req
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
