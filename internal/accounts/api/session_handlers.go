package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	h.cookies.clearSession(w)
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}

func (h *handler) setLanguage(w http.ResponseWriter, r *http.Request) {
	if lang, ok := i18n.Parse(r.PathValue("code")); ok {
		h.cookies.setLanguage(w, lang)
	}
	http.Redirect(w, r, loginPath, http.StatusSeeOther)
}
