package api

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	err := h.deps.EndSession.Execute(h.cookies.sessionToken(r))
	if errors.Is(err, domain.ErrSessionStoreUnavailable) {
		slog.Error("logout: revoke session failed", "err", err)
		http.Error(w, "logout failed", http.StatusInternalServerError)
		return
	}
	if err != nil {
		slog.Debug("logout without a usable session", "err", err)
	}
	h.cookies.clearSession(w)
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

func (h *handler) setLanguage(w http.ResponseWriter, r *http.Request) {
	if lang, ok := i18n.Parse(r.PathValue("code")); ok {
		h.cookies.setLanguage(w, lang)
	}
	http.Redirect(w, r, returnPath(r), http.StatusSeeOther)
}

func (h *handler) setTheme(w http.ResponseWriter, r *http.Request) {
	if theme, ok := web.ParseTheme(r.PathValue("mode")); ok {
		h.cookies.setTheme(w, theme)
	}
	http.Redirect(w, r, returnPath(r), http.StatusSeeOther)
}

func returnPath(r *http.Request) string {
	referer, err := url.Parse(r.Referer())
	if err != nil || referer.Host != r.Host || !isLocalPath(referer.Path) {
		return homePath
	}
	path := referer.EscapedPath()
	if referer.RawQuery != "" {
		return path + "?" + referer.RawQuery
	}
	return path
}

func isLocalPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return false
	}
	return !strings.ContainsAny(path, "\\\r\n\t")
}
