package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	apiPathPrefix   = "/api/"
	eventStreamType = "text/event-stream"
)

var publicRoutePatterns = []string{
	"GET /login",
	"GET /health",
	"GET /static/",
	"GET /favicon.svg",
	"GET /favicon.ico",
	"GET /auth/google",
	"GET /auth/google/callback",
	"POST /auth/logout",
	"GET /auth/lang/{code}",
	"GET /auth/theme/{mode}",
}

type sessionContextKey struct{}

func RequireAuth(deps Deps, mux *http.ServeMux) func(http.Handler) http.Handler {
	cookies := cookieSet{secure: deps.CookieSecure}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, pattern := mux.Handler(r); slices.Contains(publicRoutePatterns, pattern) {
				next.ServeHTTP(w, r)
				return
			}
			session, err := deps.CurrentUser.Execute(cookies.sessionToken(r))
			if err != nil {
				rejectSession(w, r, cookies, err)
				return
			}
			ctx, release, err := deps.CurrentUser.Scope(r.Context(), session)
			if err != nil {
				rejectSession(w, r, cookies, err)
				return
			}
			defer release()
			ctx = context.WithValue(ctx, sessionContextKey{}, session)
			ctx = web.WithAccount(ctx, web.Account{Name: session.Name, Email: session.Email})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func rejectSession(w http.ResponseWriter, r *http.Request, cookies cookieSet, err error) {
	if errors.Is(err, domain.ErrSessionStoreUnavailable) {
		slog.Error("session store unavailable", "err", err)
		http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	cookies.clearSession(w)
	rejectUnauthenticated(w, r)
}

func SessionFrom(ctx context.Context) (domain.Session, bool) {
	session, ok := ctx.Value(sessionContextKey{}).(domain.Session)
	return session, ok
}

func rejectUnauthenticated(w http.ResponseWriter, r *http.Request) {
	if wantsLoginRedirect(r) {
		http.Redirect(w, r, loginPath, http.StatusSeeOther)
		return
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

func wantsLoginRedirect(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		!strings.Contains(r.Header.Get("Accept"), eventStreamType) &&
		!strings.HasPrefix(r.URL.Path, apiPathPrefix)
}
