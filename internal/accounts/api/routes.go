package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type Deps struct {
	StartLogin    *application.StartLogin
	CompleteLogin *application.CompleteLogin
	CurrentUser   *application.CurrentUser
	EndSession    *application.EndSession
	LoginAttempts application.LoginAttemptCodec
	CookieSecure  bool
	Renderer      *web.Renderer
	Bundle        *i18n.Bundle
}

type handler struct {
	deps    Deps
	cookies cookieSet
}

func Register(mux *http.ServeMux, deps Deps) {
	h := &handler{deps: deps, cookies: cookieSet{secure: deps.CookieSecure}}
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("GET /auth/google", h.startGoogle)
	mux.HandleFunc("GET /auth/google/callback", h.googleCallback)
	mux.HandleFunc("POST /auth/logout", h.logout)
	mux.HandleFunc("GET /auth/lang/{code}", h.setLanguage)
	mux.HandleFunc("GET /auth/theme/{mode}", h.setTheme)
	mux.HandleFunc("GET /api/session", h.sessionProbe)
}

func (h *handler) sessionProbe(w http.ResponseWriter, _ *http.Request) {
	noStore(w)
	w.WriteHeader(http.StatusNoContent)
}

func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
}
