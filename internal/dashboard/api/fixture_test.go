package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const xssPayload = "<script>alert(1)</script>"

var testNow = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

type fakeOverview struct {
	overview  application.Overview
	gotNow    time.Time
	callCount int
}

func (f *fakeOverview) Execute(now time.Time) application.Overview {
	f.callCount++
	f.gotNow = now
	return f.overview
}

func richOverview() application.Overview {
	return application.Overview{
		RunningCount:    7,
		LeadCount:       2,
		SubagentCount:   5,
		WaitingAgentIDs: []string{"agent-1"},
		UnpricedModels:  []string{"gemini-4-neon", "custom-model"},
		Desks: []application.FloorDesk{
			{Slot: 0, Zone: "studio", ID: "agent-1", Type: "lead", IsLead: true, Family: "opus", Model: "claude-opus-4-6", Activity: application.Activity{Kind: "waiting", Since: testNow}},
			{Slot: 2, Zone: "bay", ID: "agent-2", Type: "general-purpose", Family: "haiku", Model: "claude-haiku-4-5", Activity: application.Activity{Kind: "testing", Since: testNow.Add(-20 * time.Second)}},
		},
		OverflowAgents: 1,
		Sources: []application.DataSource{
			{Name: "Claude Code", Kind: application.SourceKindClaude, Path: "~/.claude/projects", Available: true, LastActivity: testNow.Add(-5 * time.Second)},
			{Name: "agy", Kind: application.SourceKindAgy, Path: "~/.gemini/antigravity-cli", Available: false},
			{Name: "box-1", Kind: application.SourceKindSandbox, Path: "~/.qworkflows/sandboxes/box-1", Available: true, LastActivity: testNow.Add(-2 * time.Minute)},
		},
		Companion: application.Companion{
			State:     application.CompanionWatching,
			Situation: application.SituationWorking,
			Watching:  2,
		},
		Projects: []application.RecentProject{
			{Name: "linhtinh", LastActivity: testNow.Add(-5 * time.Minute), LatestLeadID: "agent-1"},
			{Name: xssPayload, LastActivity: testNow.Add(-15 * time.Minute), LatestLeadID: "agent-2"},
		},
	}
}

func mustBundle(t *testing.T) *i18n.Bundle {
	t.Helper()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	return bundle
}

func mustRenderer(t *testing.T) *web.Renderer {
	t.Helper()
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}
	return renderer
}

type fakeWaitingLeads []WaitingLead

func (f fakeWaitingLeads) WaitingLeads(_ *http.Request) []WaitingLead {
	return f
}

func newTestHandler(t *testing.T, usecase OverviewUseCase) http.Handler {
	t.Helper()
	return newTestHandlerWithLeads(t, usecase, nil)
}

func newTestHandlerWithLeads(t *testing.T, usecase OverviewUseCase, leads WaitingLeadLister) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, Deps{
		Overview: usecase,
		Leads:    leads,
		Renderer: mustRenderer(t),
		Bundle:   mustBundle(t),
		Now:      func() time.Time { return testNow },
	})
	return mux
}

func get(t *testing.T, handler http.Handler, target string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
