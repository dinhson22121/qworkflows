package api

import (
	"log"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func (h handler) overview(w http.ResponseWriter, r *http.Request) {
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, overviewTitleKey, overviewBodyClass, overviewScripts...).WithNav("overview")
	var chat ChatPanelResult
	if h.deps.Chat != nil {
		var err error
		chat, err = h.deps.Chat.RenderPanel(r, page, "", true)
		if err != nil {
			log.Printf("overview chat panel: %v", err)
		}
	}
	overview := h.deps.Overview.Execute(now)
	h.deps.Renderer.Render(w, http.StatusOK, overviewTemplate, newOverviewView(page, overview, chat, now))
}
