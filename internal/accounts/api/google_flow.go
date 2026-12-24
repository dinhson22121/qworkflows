package api

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

const (
	queryState           = "state"
	queryCode            = "code"
	dashboardPath        = "/"
	reasonCookieMissing  = "login cookie missing"
	reasonAttemptInvalid = "login attempt expired or invalid"
	reasonProviderError  = "provider returned an error"
)

var providerErrorCode = regexp.MustCompile(`^[a-z_]{1,40}$`)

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
	attempt, refusal := h.openLoginAttempt(r)
	h.cookies.clearLogin(w)
	query := r.URL.Query()
	if query.Has(queryError) {
		logProviderError(query.Get(queryError))
		h.renderLogin(w, r, http.StatusBadRequest, noticeFailed, "")
		return
	}
	if refusal != "" {
		h.rejectWithoutAttempt(w, r, refusal)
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

func (h *handler) openLoginAttempt(r *http.Request) (domain.LoginAttempt, string) {
	sealed := h.cookies.loginToken(r)
	if sealed == "" {
		return domain.LoginAttempt{}, reasonCookieMissing
	}
	attempt, err := h.deps.LoginAttempts.OpenLogin(sealed)
	if err != nil {
		return domain.LoginAttempt{}, reasonAttemptInvalid
	}
	return attempt, ""
}

func (h *handler) rejectWithoutAttempt(w http.ResponseWriter, r *http.Request, reason string) {
	if _, err := h.deps.CurrentUser.Execute(h.cookies.sessionToken(r)); err == nil {
		http.Redirect(w, r, dashboardPath, http.StatusSeeOther)
		return
	}
	slog.Warn(reason)
	h.renderLogin(w, r, http.StatusBadRequest, noticeExpired, "")
}

func logProviderError(code string) {
	if !providerErrorCode.MatchString(code) {
		slog.Warn(reasonProviderError)
		return
	}
	slog.Warn(reasonProviderError, "code", code)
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
