package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func (h handler) overview(w http.ResponseWriter, r *http.Request) {
	rng := application.ParseRange(r.URL.Query().Get(queryRange))
	overview := h.deps.Overview.Execute(r.Context(), rng, h.deps.Now())
	page := web.NewPage(h.deps.Bundle, r, overviewTitleKey, overviewBodyClass, liveScript).WithNav("overview")
	h.deps.Renderer.Render(w, http.StatusOK, overviewTemplate, newOverviewView(page, overview, rng))
}
