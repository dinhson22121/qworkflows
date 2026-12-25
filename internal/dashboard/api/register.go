package api

import (
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routeOverview     = "GET /{$}"
	routeSaveBudget   = "POST /budget"
	routeBudgetNotes  = "GET /api/budget"
	overviewTemplate  = "overview.html"
	overviewTitleKey  = "overview.title"
	overviewBodyClass = "overview-body"
	sessionScript     = "session.js"
	patchScript       = "patch.js"
	liveScript        = "live.js"
)

var overviewScripts = []string{sessionScript, patchScript, liveScript, "companion-motion.js", "companion-pose.js", "companion-clips.js", "companion-director.js", "companion-reach.js", "companion3d.js", "companion.js", "overview.js"}

type OverviewUseCase interface {
	Execute(query application.OverviewQuery, now time.Time) application.Overview
}

type SetBudgetUseCase interface {
	Execute(usd float64, tokens int64) error
}

type CheckBudgetUseCase interface {
	Execute(now time.Time) application.BudgetStatus
}

type WaitingLead struct {
	LeadID       string
	CLISessionID string
}

type WaitingLeadLister interface {
	WaitingLeads(r *http.Request) []WaitingLead
}

type Deps struct {
	Overview OverviewUseCase
	Budget   SetBudgetUseCase
	Check    CheckBudgetUseCase
	Leads    WaitingLeadLister
	Renderer *web.Renderer
	Bundle   *i18n.Bundle
	Now      func() time.Time

	Character CompanionCharacter
}

type handler struct {
	deps Deps
}

func Register(mux *http.ServeMux, deps Deps) {
	h := handler{deps: withDefaults(deps)}
	mux.HandleFunc(routeOverview, h.overview)
	mux.HandleFunc(routeSaveBudget, h.saveBudget)
	mux.HandleFunc(routeBudgetNotes, h.budgetNotes)
}

func withDefaults(deps Deps) Deps {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return deps
}
