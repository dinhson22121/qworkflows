package api

import (
	"context"
	"net/http"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routeOverview     = "GET /{$}"
	overviewTemplate  = "overview.html"
	overviewTitleKey  = "overview.title"
	overviewBodyClass = "overview-body"
	liveScript        = "live.js"
	queryRange        = "range"
)

type OverviewUseCase interface {
	Execute(ctx context.Context, rng application.Range, now time.Time) application.Overview
}

type Deps struct {
	Overview OverviewUseCase
	Renderer *web.Renderer
	Bundle   *i18n.Bundle
	Now      func() time.Time
}

type handler struct {
	deps Deps
}

func Register(mux *http.ServeMux, deps Deps) {
	h := handler{deps: withDefaults(deps)}
	mux.HandleFunc(routeOverview, h.overview)
}

func withDefaults(deps Deps) Deps {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	return deps
}
