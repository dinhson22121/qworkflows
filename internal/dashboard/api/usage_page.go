package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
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
	usageDayKey    = "usage.day_format"
)

type UsageUseCase interface {
	Execute(requestedDays int, now time.Time) application.UsageReport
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
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	report := h.deps.Usage.Execute(days, h.deps.Now())
	page := web.NewPage(h.deps.Bundle, r, usageTitleKey, usageBodyClass).WithNav("usage")
	h.deps.Renderer.Render(w, http.StatusOK, usageTemplate, newUsageView(page, report))
}

type usageRangeOption struct {
	Label  string
	Href   string
	Active bool
}

type usageDayView struct {
	Label       string
	FullDate    string
	Tokens      string
	TokensTitle string
	Cost        string
	BarClass    string
}

type usageProjectView struct {
	Name        string
	Agents      string
	Tokens      string
	TokensTitle string
	Cost        string
}

type usageAgentView struct {
	Href        string
	Type        string
	Team        string
	Model       string
	Project     string
	Tokens      string
	TokensTitle string
	Cost        string
}

type usageView struct {
	web.Page
	Ranges           []usageRangeOption
	TotalTokens      string
	TotalTokensTitle string
	TotalCost        string
	TotalAgents      string
	AvgTokens        string
	AvgTokensTitle   string
	AvgCost          string
	HasUsage         bool
	Daily            []usageDayView
	Models           []modelView
	Projects         []usageProjectView
	TopAgents        []usageAgentView
	UnpricedNote     string
}

func newUsageView(page web.Page, report application.UsageReport) usageView {
	return usageView{
		Page:             page,
		Ranges:           usageRangeOptions(page, report.AvailableRanges, report.Days),
		TotalTokens:      page.Compact(report.TotalTokens),
		TotalTokensTitle: page.Num(report.TotalTokens),
		TotalCost:        page.Money(report.TotalCost),
		TotalAgents:      page.Num(int64(report.TotalAgents)),
		AvgTokens:        page.Compact(report.AvgTokensPerDay),
		AvgTokensTitle:   page.Num(report.AvgTokensPerDay),
		AvgCost:          page.Money(report.AvgCostPerDay),
		HasUsage:         report.TotalTokens > 0 || report.TotalCost > 0,
		Daily:            usageDayViews(page, report.Daily),
		Models:           modelViews(page, report.Models),
		Projects:         usageProjectViews(page, report.Projects),
		TopAgents:        usageAgentViews(page, report.TopAgents),
		UnpricedNote:     unpricedNote(page, report.UnpricedModels),
	}
}

func unpricedNote(page web.Page, models []string) string {
	if len(models) == 0 {
		return ""
	}
	return page.T("usage.unpriced_note", strings.Join(models, ", "))
}

func usageRangeOptions(page web.Page, available []int, active int) []usageRangeOption {
	opts := make([]usageRangeOption, 0, len(available))
	for _, d := range available {
		opts = append(opts, usageRangeOption{
			Label:  page.T("usage.range.days", d),
			Href:   fmt.Sprintf("%s?days=%d", usagePath, d),
			Active: d == active,
		})
	}
	return opts
}

func usageDayViews(page web.Page, days []application.UsageDay) []usageDayView {
	out := make([]usageDayView, 0, len(days))
	for _, d := range days {
		out = append(out, usageDayView{
			Label:       d.Date.Format(page.T(usageDayKey)),
			FullDate:    page.Date(d.Date),
			Tokens:      page.Compact(d.Tokens),
			TokensTitle: page.Num(d.Tokens),
			Cost:        page.Money(d.Cost),
			BarClass:    "ov-bar-fill fam-opus " + pctClass(d.Percent),
		})
	}
	return out
}

func usageProjectViews(page web.Page, projects []application.UsageProject) []usageProjectView {
	out := make([]usageProjectView, 0, len(projects))
	for _, p := range projects {
		name := p.Name
		if p.IsOther {
			name = page.T("usage.projects.other")
		}
		out = append(out, usageProjectView{
			Name:        name,
			Agents:      page.Num(int64(p.Agents)),
			Tokens:      page.Compact(p.Tokens),
			TokensTitle: page.Num(p.Tokens),
			Cost:        page.Money(p.Cost),
		})
	}
	return out
}

func usageAgentViews(page web.Page, agents []application.UsageAgent) []usageAgentView {
	out := make([]usageAgentView, 0, len(agents))
	for _, a := range agents {
		href := ""
		if a.ID != "" {
			href = agentHref(a.ID)
		}
		out = append(out, usageAgentView{
			Href:        href,
			Type:        a.Type,
			Team:        teamLabel(page, a.Team),
			Model:       modelFamilyLabel(page, a.Model, a.Family),
			Project:     a.Project,
			Tokens:      page.Compact(a.Tokens),
			TokensTitle: page.Num(a.Tokens),
			Cost:        page.Money(a.Cost),
		})
	}
	return out
}
