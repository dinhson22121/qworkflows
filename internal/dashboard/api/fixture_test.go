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
	overview application.Overview
	query    application.OverviewQuery
}

func (f *fakeOverview) Execute(query application.OverviewQuery, _ time.Time) application.Overview {
	f.query = query
	return f.overview
}

func overviewTally(tokens int64, cost float64, unpriced int64) application.UsageTally {
	return application.UsageTally{Tokens: tokens, Cost: cost, Unpriced: unpriced}
}

func richOverview() application.Overview {
	return application.Overview{
		Days:          1,
		Ranges:        []int{1, 7, 30},
		Total:         overviewTally(811_200_000, 1482.5, 0),
		Today:         overviewTally(811_200_000, 1482.5, 0),
		BurnPerMinute: 24200,
		Trend: []application.TrendPoint{
			{At: testNow.Add(-time.Hour), Tokens: 100, Cost: 1},
			{At: testNow, Tokens: 200, Cost: 4},
		},
		Models: []application.UsageShare{
			{UsageTally: overviewTally(744_500_000, 1248, 0), Name: "Opus 5.6", Percent: 92},
			{UsageTally: overviewTally(700, 0, 700), Name: xssPayload, Percent: 8},
		},
		Top: []application.SpendGroup{{UsageTally: overviewTally(10, 842.2, 0), Name: "QES-163"}},
		Working: []application.AgentCard{
			{UsageTally: overviewTally(744_500_000, 1248, 0), ID: "lead-1", Type: "lead", Model: "claude-opus-5-6", Family: "opus", Task: xssPayload,
				Running: true, Activity: application.Activity{Kind: "testing", Detail: "go test ./..."}, FirstSeen: testNow.Add(-4 * time.Hour), LastActivity: testNow},
			{UsageTally: overviewTally(5, 0, 5), ID: "sub-2", Type: "general-purpose", Family: "other", Task: "audit",
				Activity: application.Activity{Kind: "replied", Detail: "stale detail"}, LastActivity: testNow.Add(-20 * time.Minute)},
		},
		WorkingCount: 1,
		More:         2,
		Tickets:      []string{"QES-163"},
		Sources: []application.DataSource{
			{Name: "Claude Code", Kind: application.SourceKindClaude, Path: "~/.claude/projects", Available: true, LastActivity: testNow.Add(-5 * time.Second)},
			{Name: "agy", Kind: application.SourceKindAgy, Path: "~/.gemini/antigravity-cli"},
		},
		Companion: application.Companion{State: application.CompanionBusy, Situation: application.SituationWorking},
	}
}

type fakeSetBudget struct {
	usd    float64
	tokens int64
	calls  int
	err    error
}

func (f *fakeSetBudget) Execute(usd float64, tokens int64) error {
	f.usd, f.tokens, f.calls = usd, tokens, f.calls+1
	return f.err
}

type fakeCheckBudget application.BudgetStatus

func (f fakeCheckBudget) Execute(time.Time) application.BudgetStatus {
	return application.BudgetStatus(f)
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
	return newOverviewMux(t, Deps{Overview: usecase, Leads: leads})
}

func newOverviewMux(t *testing.T, deps Deps) http.Handler {
	t.Helper()
	deps.Renderer, deps.Bundle = mustRenderer(t), mustBundle(t)
	deps.Now = func() time.Time { return testNow }
	mux := http.NewServeMux()
	Register(mux, deps)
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
