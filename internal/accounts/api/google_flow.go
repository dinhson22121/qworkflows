package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

const (
	queryState    = "state"
	queryCode     = "code"
	dashboardPath = "/"
)

func (h *handler) startGoogle(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	authURL, attempt, err := h.deps.StartLogin.Execute()
	if err != nil {
		slog.Error("start google login", "err", err)
		h.renderLogin(w, r, http.StatusInternalServerError, noticeFailed, "")
		return
	}
	sealed, err := h.deps.LoginAttempts.SealLogin(attempt)
	if err != nil {
		slog.Error("seal login attempt", "err", err)
		h.renderLogin(w, r, http.StatusInternalServerError, noticeFailed, "")
		return
	}
	h.cookies.setLogin(w, sealed)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *handler) googleCallback(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	attempt, hasAttempt := h.openLoginAttempt(r)
	h.cookies.clearLogin(w)
	query := r.URL.Query()
	if !hasAttempt || query.Has(queryError) {
		h.renderLogin(w, r, http.StatusBadRequest, noticeFailed, "")
		return
	}
	token, _, err := h.deps.CompleteLogin.Execute(r.Context(), attempt, query.Get(queryState), query.Get(queryCode))
	if err != nil {
		h.failLogin(w, r, err)
		return
	}
	h.cookies.setSession(w, token)
	http.Redirect(w, r, dashboardPath, http.StatusSeeOther)
}

func (h *handler) openLoginAttempt(r *http.Request) (domain.LoginAttempt, bool) {
	attempt, err := h.deps.LoginAttempts.OpenLogin(h.cookies.loginToken(r))
	if err != nil {
		return domain.LoginAttempt{}, false
	}
	return attempt, true
}

func (h *handler) failLogin(w http.ResponseWriter, r *http.Request, err error) {
	var notAllowed domain.NotAllowedError
	if errors.As(err, &notAllowed) {
		slog.Info("google login denied: email not allowlisted")
		h.renderLogin(w, r, http.StatusForbidden, noticeDenied, notAllowed.Email)
		return
	}
	slog.Warn("google login failed", "err", err)
	h.renderLogin(w, r, http.StatusUnauthorized, noticeFailed, "")
}
