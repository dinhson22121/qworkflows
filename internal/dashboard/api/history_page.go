package api

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	routeHistory       = "GET /history"
	routeHistoryExport = "GET /history/export.csv"
	historyPath        = "/history"
	historyExportPath  = "/history/export.csv"
	historyTemplate    = "history.html"
	historyTitleKey    = "history.title"
	historyBodyClass   = "history-body"
	historyScript      = "history.js"
	historyCSVFilename = "qworkflows-history.csv"
)

type HistoryUseCase interface {
	Execute(filter application.HistoryFilter, now time.Time) application.HistoryPage
	ExportCSV(w io.Writer, filter application.HistoryFilter, now time.Time) error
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
	mux.HandleFunc(routeHistoryExport, h.exportCSV)
}

func (h historyHandler) history(w http.ResponseWriter, r *http.Request) {
	now := h.deps.Now()
	filter := parseHistoryFilter(r.URL.Query())
	result := h.deps.History.Execute(filter, now)
	page := web.NewPage(h.deps.Bundle, r, historyTitleKey, historyBodyClass, patchScript, liveScript, historyScript).WithNav("history")
	h.deps.Renderer.Render(w, http.StatusOK, historyTemplate, newHistoryView(page, result, now))
}

func (h historyHandler) exportCSV(w http.ResponseWriter, r *http.Request) {
	filter := parseHistoryFilter(r.URL.Query())
	var buf bytes.Buffer
	if err := h.deps.History.ExportCSV(&buf, filter, h.deps.Now()); err != nil {
		log.Printf("history export csv: %v", err)
		http.Error(w, "export failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+historyCSVFilename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func parseHistoryFilter(q url.Values) application.HistoryFilter {
	limit, _ := strconv.Atoi(q.Get("limit"))
	return application.HistoryFilter{
		Query:    q.Get("q"),
		Status:   q.Get("status"),
		Type:     q.Get("type"),
		Model:    q.Get("model"),
		Source:   q.Get("source"),
		Project:  q.Get("project"),
		Limit:    limit,
		Selected: q.Get("selected"),
		Open:     q["open"],
	}
}

func historyQueryValues(f application.HistoryFilter) url.Values {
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
	if f.Model != "" {
		v.Set("model", f.Model)
	}
	if f.Source != "" {
		v.Set("source", f.Source)
	}
	if f.Project != "" {
		v.Set("project", f.Project)
	}
	return v
}

func historyExportHref(f application.HistoryFilter) string {
	encoded := historyQueryValues(f).Encode()
	if encoded == "" {
		return historyExportPath
	}
	return historyExportPath + "?" + encoded
}

func historyHref(f application.HistoryFilter, selected string, limit int, open []string) string {
	v := historyQueryValues(f)
	if limit > application.HistoryDefaultLimit {
		v.Set("limit", strconv.Itoa(limit))
	}
	if selected != "" {
		v.Set("selected", selected)
	}
	for _, id := range open {
		v.Add("open", id)
	}
	encoded := v.Encode()
	if encoded == "" {
		return historyPath
	}
	return historyPath + "?" + encoded
}

func toggleOpenID(open []string, id string) []string {
	if slices.Contains(open, id) {
		out := make([]string, 0, len(open)-1)
		for _, item := range open {
			if item != id {
				out = append(out, item)
			}
		}
		return out
	}
	return append(slices.Clone(open), id)
}
