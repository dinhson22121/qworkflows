package api

import (
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	queryRange  = "range"
	queryBudget = "budget"
	rangeToday  = "today"
)

var overviewRanges = map[string]int{rangeToday: 1, "7d": 7, "30d": 30}

func (h handler) overview(w http.ResponseWriter, r *http.Request) {
	now := h.deps.Now()
	page := web.NewPage(h.deps.Bundle, r, overviewTitleKey, overviewBodyClass, overviewScripts...).WithNav("overview")
	var waitingLeads []WaitingLead
	if h.deps.Leads != nil {
		waitingLeads = h.deps.Leads.WaitingLeads(r)
	}
	days, known := overviewRanges[r.URL.Query().Get(queryRange)]
	if !known {
		days = overviewRanges[rangeToday]
	}
	overview := h.deps.Overview.Execute(application.OverviewQuery{Days: days}, now)
	view := newOverviewView(page, overview, waitingLeads, now)
	view.Insight.Saved = budgetOutcome(page, r.URL.Query().Get(queryBudget))
	view.Companion.Character = h.deps.Character
	h.deps.Renderer.Render(w, http.StatusOK, overviewTemplate, view)
}
