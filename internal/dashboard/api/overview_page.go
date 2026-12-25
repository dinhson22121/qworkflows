package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func (h handler) overview(w http.ResponseWriter, r *http.Request) {
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, overviewTitleKey, overviewBodyClass, overviewScripts...).WithNav("overview")
	var waitingLeads []WaitingLead
	if h.deps.Leads != nil {
		waitingLeads = h.deps.Leads.WaitingLeads(r)
	}
	overview := h.deps.Overview.Execute(now)
	view := newOverviewView(page, overview, waitingLeads, r.URL.Query().Get(queryWork), now)
	view.Companion.Character = h.deps.Character
	h.deps.Renderer.Render(w, http.StatusOK, overviewTemplate, view)
}
