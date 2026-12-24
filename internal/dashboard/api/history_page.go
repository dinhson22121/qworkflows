package api

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routeHistory     = "GET /history"
	historyPath      = "/history"
	historyTemplate  = "history.html"
	historyTitleKey  = "history.title"
	historyBodyClass = "history-body"
)

type HistoryUseCase interface {
	Execute(filter application.HistoryFilter, now time.Time) application.HistoryPage
}

type HistoryDeps struct {
	History  HistoryUseCase
	Renderer *web.Renderer
	Bundle   *i18n.Bundle
	Now      func() time.Time
}

type historyHandler struct {
	deps HistoryDeps
}

func RegisterHistory(mux *http.ServeMux, deps HistoryDeps) {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	h := historyHandler{deps: deps}
	mux.HandleFunc(routeHistory, h.history)
}

func (h historyHandler) history(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pageNum, _ := strconv.Atoi(q.Get("page"))
	filter := application.HistoryFilter{
		Query:   q.Get("q"),
		Status:  q.Get("status"),
		Type:    q.Get("type"),
		Project: q.Get("project"),
		Page:    pageNum,
	}
	result := h.deps.History.Execute(filter, h.deps.Now())
	page := web.NewPage(h.deps.Bundle, r, historyTitleKey, historyBodyClass).WithNav("history")
	h.deps.Renderer.Render(w, http.StatusOK, historyTemplate, newHistoryView(page, result))
}

type historySelectOption struct {
	Value    string
	Label    string
	Selected bool
}

type historyRowView struct {
	Href         string
	Type         string
	Model        string
	ModelID      string
	Task         string
	Project      string
	Source       string
	Status       string
	StatusClass  string
	LastActivity string
	Duration     string
	Tokens       string
	TokensTitle  string
	Cost         string
}

type historyView struct {
	web.Page
	Query        string
	HasFilters   bool
	Statuses     []historySelectOption
	Types        []historySelectOption
	Projects     []historySelectOption
	Rows         []historyRowView
	TotalKnown   int
	TotalMatched int
	PageNum      int
	TotalPages   int
	PrevHref     string
	NextHref     string
}

func newHistoryView(page web.Page, data application.HistoryPage) historyView {
	f := data.Filter
	prevHref, nextHref := historyPagingHrefs(f, data.Page, data.TotalPages)
	return historyView{
		Page:         page,
		Query:        f.Query,
		HasFilters:   hasHistoryFilters(f),
		Statuses:     historyStatusOptions(page, f.Status),
		Types:        historyTypeOptions(page, data.Types, f.Type),
		Projects:     historyProjectOptions(page, data.Projects, f.Project),
		Rows:         historyRowViews(page, data.Rows),
		TotalKnown:   data.TotalKnown,
		TotalMatched: data.TotalMatched,
		PageNum:      data.Page,
		TotalPages:   data.TotalPages,
		PrevHref:     prevHref,
		NextHref:     nextHref,
	}
}

func hasHistoryFilters(f application.HistoryFilter) bool {
	return f.Query != "" || f.Status != "" || f.Type != "" || f.Project != ""
}

func historyStatusOptions(page web.Page, selected string) []historySelectOption {
	return []historySelectOption{
		{Value: "", Label: page.T("history.filter.all_statuses"), Selected: selected == ""},
		{Value: agentsapp.StatusRunning, Label: page.T(keyStatusRunning), Selected: selected == agentsapp.StatusRunning},
		{Value: agentsapp.StatusFinished, Label: page.T(keyStatusFinished), Selected: selected == agentsapp.StatusFinished},
	}
}

func historyTypeOptions(page web.Page, types []string, selected string) []historySelectOption {
	opts := make([]historySelectOption, 0, len(types)+1)
	opts = append(opts, historySelectOption{Value: "", Label: page.T("history.filter.all_types"), Selected: selected == ""})
	for _, kind := range types {
		opts = append(opts, historySelectOption{Value: kind, Label: typeLabel(page, kind), Selected: selected == kind})
	}
	return opts
}

func historyProjectOptions(page web.Page, projects []string, selected string) []historySelectOption {
	opts := make([]historySelectOption, 0, len(projects)+1)
	opts = append(opts, historySelectOption{Value: "", Label: page.T("history.filter.all_projects"), Selected: selected == ""})
	for _, proj := range projects {
		opts = append(opts, historySelectOption{Value: proj, Label: proj, Selected: selected == proj})
	}
	return opts
}

func historyRowViews(page web.Page, rows []application.HistoryRow) []historyRowView {
	out := make([]historyRowView, 0, len(rows))
	for _, r := range rows {
		out = append(out, historyRowViewOf(page, r))
	}
	return out
}

func historyRowViewOf(page web.Page, r application.HistoryRow) historyRowView {
	href := ""
	if r.ID != "" {
		href = agentHref(r.ID)
	}
	statusKey := keyStatusFinished
	statusClass := "ov-status"
	if r.Status == agentsapp.StatusRunning {
		statusKey = keyStatusRunning
		statusClass = "ov-status is-running"
	}
	lastAct := ""
	if !r.LastActivity.IsZero() {
		lastAct = page.DateTime(r.LastActivity)
	}
	return historyRowView{
		Href:         href,
		Type:         typeLabel(page, r.Type),
		Model:        agentModelLabel(page, r.Model, r.Family),
		ModelID:      r.Model,
		Task:         r.Task,
		Project:      r.Project,
		Source:       sourceLabel(page, r.Source),
		Status:       page.T(statusKey),
		StatusClass:  statusClass,
		LastActivity: lastAct,
		Duration:     page.Dur(r.Duration),
		Tokens:       page.Compact(r.Tokens),
		TokensTitle:  page.Num(r.Tokens),
		Cost:         costLabel(page, r.Tokens, r.Cost),
	}
}

func historyPagingHrefs(f application.HistoryFilter, pageNum, totalPages int) (string, string) {
	var prevHref, nextHref string
	if pageNum > 1 {
		prevHref = historyPageHref(f, pageNum-1)
	}
	if pageNum < totalPages {
		nextHref = historyPageHref(f, pageNum+1)
	}
	return prevHref, nextHref
}

func historyPageHref(f application.HistoryFilter, targetPage int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Status != "" {
		v.Set("status", f.Status)
	}
	if f.Type != "" {
		v.Set("type", f.Type)
	}
	if f.Project != "" {
		v.Set("project", f.Project)
	}
	if targetPage > 1 {
		v.Set("page", strconv.Itoa(targetPage))
	}
	encoded := v.Encode()
	if encoded == "" {
		return historyPath
	}
	return historyPath + "?" + encoded
}
