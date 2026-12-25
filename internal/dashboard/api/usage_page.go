package api

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routeUsage     = "GET /usage"
	usagePath      = "/usage"
	usageTemplate  = "usage.html"
	usageTitleKey  = "usage.title"
	usageBodyClass = "usage-body"
)

var usageScripts = []string{sessionScript, patchScript, liveScript, "usage.js"}

type UsageUseCase interface {
	Execute(query application.UsageQuery, now time.Time) application.UsageReport
}

type UsageDeps struct {
	Usage    UsageUseCase
	Renderer *web.Renderer
	Bundle   *i18n.Bundle
	Now      func() time.Time
}

type usageHandler struct {
	deps UsageDeps
}

func RegisterUsage(mux *http.ServeMux, deps UsageDeps) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	h := usageHandler{deps: deps}
	mux.HandleFunc(routeUsage, h.usage)
}

func (h usageHandler) usage(w http.ResponseWriter, r *http.Request) {
	report := h.deps.Usage.Execute(parseUsageQuery(r.URL.Query()), h.deps.Now())
	page := web.NewPage(h.deps.Bundle, r, usageTitleKey, usageBodyClass, usageScripts...).WithNav("usage")
	h.deps.Renderer.Render(w, http.StatusOK, usageTemplate, newUsageView(page, report))
}

func parseUsageQuery(q url.Values) application.UsageQuery {
	days, _ := strconv.Atoi(q.Get("days"))
	return application.UsageQuery{Days: days, Day: q.Get("day")}
}
