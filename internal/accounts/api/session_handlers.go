package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	err := h.deps.EndSession.Execute(h.cookies.sessionToken(r))
	h.cookies.clearSession(w)
	if errors.Is(err, domain.ErrSessionStoreUnavailable) {
		slog.Error("logout: revoke session failed", "err", err)
		http.Error(w, "logout failed", http.StatusInternalServerError)
		return
	}
	if err != nil {
		slog.Debug("logout without a usable session", "err", err)
	}
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

func (h *handler) setLanguage(w http.ResponseWriter, r *http.Request) {
	if lang, ok := i18n.Parse(r.PathValue("code")); ok {
		h.cookies.setLanguage(w, lang)
	}
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}
