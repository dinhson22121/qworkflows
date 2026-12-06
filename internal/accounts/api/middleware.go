package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

const (
	healthPath      = "/health"
	apiPathPrefix   = "/api/"
	eventStreamType = "text/event-stream"
)

var publicPathPrefixes = []string{"/static/", "/auth/"}

type sessionContextKey struct{}

func RequireAuth(deps Deps) func(http.Handler) http.Handler {
	cookies := cookieSet{secure: deps.CookieSecure}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isPublicPath(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			session, err := deps.CurrentUser.Execute(cookies.sessionToken(r))
			if err != nil {
				cookies.clearSession(w)
				rejectUnauthenticated(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionContextKey{}, session)))
		})
	}
}

func SessionFrom(ctx context.Context) (domain.Session, bool) {
	session, ok := ctx.Value(sessionContextKey{}).(domain.Session)
	return session, ok
}

func isPublicPath(path string) bool {
	if path == loginPath || path == healthPath {
		return true
	}
	for _, prefix := range publicPathPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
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
