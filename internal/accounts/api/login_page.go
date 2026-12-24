package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	loginTemplate    = "login.html"
	loginBodyClass   = "login-page"
	loginPath        = "/login"
	homePath         = "/"
	queryError       = "error"
	queryErrorDenied = "denied"
	noticeDenied     = "denied"
	noticeFailed     = "failed"
	noticeExpired    = "expired"
)

var supportedLanguages = []i18n.Lang{i18n.VI, i18n.EN}

type loginView struct {
	web.Page
	Notice string
	Email  string
	Langs  []languageOption
}

type languageOption struct {
	Code   string
	Active bool
}

func (h *handler) loginPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get(queryError) == queryErrorDenied {
		h.renderLogin(w, r, http.StatusOK, noticeDenied, "")
		return
	}
	h.renderLogin(w, r, http.StatusOK, "", "")
}

func (h *handler) renderLogin(w http.ResponseWriter, r *http.Request, status int, notice, email string) {
	view := loginView{
		Page:   web.NewPage(h.deps.Bundle, r, "login.title", loginBodyClass),
		Notice: notice,
		Email:  email,
		Langs:  languageOptions(r),
	}
	h.deps.Renderer.Render(w, status, loginTemplate, view)
}

func languageOptions(r *http.Request) []languageOption {
	active := i18n.FromRequest(r)
	options := make([]languageOption, 0, len(supportedLanguages))
	for _, lang := range supportedLanguages {
		options = append(options, languageOption{Code: string(lang), Active: lang == active})
	}
	return options
}
