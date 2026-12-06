package app

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func New(cfg config.Config) (http.Handler, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	bundle, err := i18n.Load()
	if err != nil {
		return nil, err
	}
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		return nil, err
	}
	accountsDeps, err := newAccountsDeps(cfg, renderer, bundle)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", web.HealthHandler)
	mux.Handle("GET /static/", web.StaticHandler())
	requireAuth := registerAccounts(mux, accountsDeps)
	var handler http.Handler = requireAuth(mux)
	handler = web.RequireSameOrigin(cfg.BaseURL, handler)
	handler = web.SecurityHeaders(handler)
	return handler, nil
}
