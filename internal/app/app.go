package app

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func New(cfg config.Config) (http.Handler, error) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", web.HealthHandler)
	mux.Handle("GET /static/", web.StaticHandler())
	var handler http.Handler = mux
	handler = web.RequireSameOrigin(cfg.BaseURL, handler)
	handler = web.SecurityHeaders(handler)
	return handler, nil
}
