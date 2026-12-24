package web

import (
	"net/http"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	notFoundTemplate  = "not_found.html"
	notFoundTitleKey  = "error.not_found.title"
	notFoundBodyClass = "error-body"
)

func RenderNotFound(renderer *Renderer, bundle *i18n.Bundle, w http.ResponseWriter, r *http.Request) {
	if renderer == nil || bundle == nil || isNonHTMLPath(r.URL.Path) {
		http.NotFound(w, r)
		return
	}
	page := NewPage(bundle, r, notFoundTitleKey, notFoundBodyClass).WithNav("")
	renderer.Render(w, http.StatusNotFound, notFoundTemplate, page)
}

func isNonHTMLPath(path string) bool {
	return strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/static/")
}
