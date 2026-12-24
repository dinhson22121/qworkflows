package api

import (
	"context"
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
	gotRange  application.Range
	gotNow    time.Time
	callCount int
}

func (f *fakeOverview) Execute(_ context.Context, rng application.Range, now time.Time) application.Overview {
	f.callCount++
	f.gotRange = rng
	f.gotNow = now
	return f.overview
}

func richOverview() application.Overview {
	return application.Overview{
		Range: application.RangeLive,
		KPIs: application.KPIs{
			RunningAgents:    8,
			Leads:            1,
			Subagents:        5,
			WorkInProgress:   3,
			WaitingForUser:   1,
			Tokens:           73200,
			TopFamily:        "opus",
			TopFamilyPercent: 68,
			Sessions:         1,
			Projects:         3,
		},
		Rooms: []application.Room{
			{Name: "TM-17", Project: "thiepmoi", Agents: []application.AgentCard{
				{ID: "agent-1", Type: "lead", Family: "opus", Task: xssPayload, Project: "thiepmoi", Source: "claude_code", Duration: 2*time.Hour + 14*time.Minute, Tokens: 31200},
			}},
			{Name: "TM-18", Project: "thiepmoi", Agents: []application.AgentCard{
				{ID: "agent-2", Type: "general-purpose", Family: "haiku", Task: "Sinh code", Duration: 18 * time.Minute, Tokens: 4200},
			}},
			{Name: "demo", Project: "demo", Agents: []application.AgentCard{
				{ID: "", Type: "test agent", Family: "sonnet", Task: "Chạy test", Source: "claude_code", Duration: 4 * time.Minute, Tokens: 5400},
			}},
		},
		Models: []application.ModelUsage{
			{Family: "opus", Tokens: 50000, Agents: 2, Percent: 68, Cost: 1.9},
			{Family: "sonnet", Tokens: 15000, Agents: 1, Percent: 21, Cost: 0.21},
			{Family: "haiku", Tokens: 8200, Agents: 1, Percent: 11, Cost: 0.06},
		},
		TotalTokens: 73200,
		Work: []application.WorkCard{
			{
				Key: "TM-17", Project: "thiepmoi", Sources: []string{"claude_code"}, Title: xssPayload,
				Branch: xssPayload, Running: true,
				Stages: []application.Stage{
					{Key: "code", State: application.StageDone},
					{Key: "ci", State: application.StageDone},
					{Key: "merge", State: application.StageNow},
				},
				Place: "git-worktree · đang dùng · PR #9", Path: "~/wt/TM-17",
				Tokens: 50900, Cost: 1.72, AgentCount: 4, Duration: 2*time.Hour + 14*time.Minute, Partial: true,
				Segments: []application.Segment{
					{Family: "opus", Tokens: 43600, Percent: 86, Cost: 1.66},
					{Family: "haiku", Tokens: 7300, Percent: 14, Cost: 0.06},
				},
				Roles: []application.Role{
					{IsLead: true, Family: "opus", AgentType: "lead", Tokens: 31200, Cost: 1.19, Duration: 2 * time.Hour},
					{AgentType: "GitHub Actions", Duration: time.Minute},
				},
			},
			{
				Key: "TM-18", Project: "thiepmoi", Sources: []string{"claude_code"}, Title: "TM-18-x",
				Stages: []application.Stage{
					{Key: "code", State: application.StageDone},
					{Key: "ci", State: application.StageFailed},
					{Key: "merge", State: application.StageSkipped},
				},
				Place: "directory", Path: "~/thiepmoi", Branch: "TM-18-x",
				Tokens: 11800, Cost: 0.32, AgentCount: 2, Duration: 4 * time.Minute,
				Segments: []application.Segment{{Family: "sonnet", Tokens: 11800, Percent: 100, Cost: 0.32}},
			},
		},
		Agents: []application.AgentRow{
			{ID: "agent-1", Type: "lead", Activity: application.Activity{Kind: "waiting", Since: testNow}, Family: "opus", Task: "Điều phối", Project: "thiepmoi", Source: "claude_code", Duration: time.Minute, Tokens: 31200},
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

func newTestHandler(t *testing.T, usecase OverviewUseCase) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, Deps{
		Overview: usecase,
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
