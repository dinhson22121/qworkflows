package api

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

func hubWork(key, task string) application.Work {
	return application.Work{
		Key:     key,
		Task:    task,
		Project: "linhtinh",
		Ticket:  "QES-1",
		Lead:    &application.GraphNode{ID: "cli-lead", Type: "lead", Family: "opus", Model: "claude-opus-4-6", Running: true, Activity: application.Activity{Kind: "replied"}},
		Subagents: []application.GraphNode{
			{ID: "sub-a", Type: "general-purpose", Family: "sonnet", Model: "claude-sonnet-5", Running: true, Activity: application.Activity{Kind: "testing"}},
			{ID: "sub-b", Type: "general-purpose", Family: "sonnet", Model: "claude-sonnet-5", Activity: application.Activity{Kind: "replied"}},
		},
		Steps: []application.Step{
			{At: testNow.Add(-time.Minute), Type: "lead", Kind: application.FeedStarted, Text: "plan it"},
			{At: testNow, Type: "general-purpose", Running: true, Activity: "testing", Text: "verify it"},
		},
		Console: []application.ConsoleLine{{At: testNow, Type: "general-purpose", Kind: "testing", Detail: "go test ./..."}},
	}
}

func hubOverview(works ...application.Work) application.Overview {
	ov := application.Overview{RunningCount: len(works), Hub: application.Hub{Works: works}}
	if len(works) > 0 {
		ov.Hub.Latest = works[0].Key
	}
	return ov
}

func overviewBody(t *testing.T, ov application.Overview, target string, leads ...WaitingLead) string {
	t.Helper()
	handler := newTestHandlerWithLeads(t, &fakeOverview{overview: ov}, fakeWaitingLeads(leads))
	return get(t, handler, target, map[string]string{"Accept-Language": "en"}).Body.String()
}

func assertContains(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func assertOmits(t *testing.T, body string, unwanted ...string) {
	t.Helper()
	for _, text := range unwanted {
		if strings.Contains(body, text) {
			t.Errorf("body must not contain %q", text)
		}
	}
}

func TestOverviewHubRendersTheWorkGraphStepsAndLog(t *testing.T) {
	body := overviewBody(t, hubOverview(hubWork("ticket:|QES-1", "QES-1 build the hub")), "/")

	assertContains(t, body,
		"Assistant hub", "QES-1 build the hub", "linhtinh",
		`href="/workspace?agent=cli-lead"`, `href="/workspace?agent=sub-a"`,
		"ov-graph is-row", "ov-node is-working", "ov-node is-replied", "ov-node is-finished",
		"Took on plan it", "verify it", "go test ./...",
		`href="/workspace"`, `href="/history"`, `href="/usage"`,
		"data-message-box", "data-talk-bubble", "data-talk-tokens",
		`src="/static/lead_message.js"`, `src="/static/companion_talk.js"`, `src="/static/overview_hub.js"`,
		`href="/static/workspace.css"`,
	)
	assertOmits(t, body, "floor-dark", "ov-desk", "data-enlarge", "Approvals (", "data-hub-work")
	if strings.Count(body, "data-message-box") != 1 {
		t.Error("exactly one message box expected")
	}
}

func TestOverviewHubTabsFollowTheChosenWork(t *testing.T) {
	ov := hubOverview(hubWork("a|1", "first work"), hubWork("b|2", "second work"), hubWork("c|3", "third work"))

	body := overviewBody(t, ov, "/?work=b%7C2")

	assertContains(t, body, "second work", "2 / 3", `href="/?work=a%7C1"`, `href="/?work=c%7C3"`, "data-hub-work")
	assertOmits(t, body, "first work", "third work")

	wrapped := overviewBody(t, ov, "/?work=unknown")
	assertContains(t, wrapped, "first work", "1 / 3", `href="/?work=c%7C3"`, `href="/?work=b%7C2"`)
}

func TestOverviewHubUsesAFanForManySubagentsAndCountsTheRest(t *testing.T) {
	work := hubWork("k", "busy work")
	work.Subagents = append(work.Subagents, work.Subagents...)
	work.Hidden = 3

	body := overviewBody(t, hubOverview(work), "/")

	assertContains(t, body, "ov-graph is-fan", "&#43;3 more")
}

func TestOverviewHubMarksAWaitingLeadAndLinksTheApproval(t *testing.T) {
	ov := hubOverview(hubWork("k", "needs an answer"))

	body := overviewBody(t, ov, "/", WaitingLead{LeadID: "lead-9", CLISessionID: "cli-lead"})

	assertContains(t, body, "Approvals (1)", `href="/chat?lead=lead-9"`, "Waiting for you")
}

func TestOverviewHubIdleShowsTheLastWorkAndNewLead(t *testing.T) {
	ov := application.Overview{Hub: application.Hub{Last: &application.LastWork{ID: "group:x", Task: "shipped it", Project: "linhtinh", At: testNow}}}

	body := overviewBody(t, ov, "/")

	assertContains(t, body, "Nothing is running", "shipped it", `href="/history?selected=group%3Ax"`, `href="/chat?new=1"`, "data-message-box")
	assertOmits(t, body, "ov-graph")

	empty := overviewBody(t, application.Overview{}, "/")
	assertContains(t, empty, "No work has been recorded yet")
}

func TestOverviewCompanionStatusListsRealData(t *testing.T) {
	ov := application.Overview{
		Watched:   []string{"alpha", "beta", "gamma", "delta"},
		Latest:    &application.FeedEntry{At: testNow, Type: "lead", Kind: application.FeedFinished, Text: "the last thing"},
		Companion: application.Companion{State: application.CompanionBusy, Situation: application.SituationIdle},
	}

	body := overviewBody(t, ov, "/")

	assertContains(t, body, "alpha, beta, gamma &#43;1 more", "Busy", "Done · the last thing", "data-hub-pat")
}

func TestOverviewHubSpeaksVietnamese(t *testing.T) {
	handler := newTestHandler(t, &fakeOverview{overview: hubOverview(hubWork("k", "work"))})

	body := get(t, handler, "/", map[string]string{"Accept-Language": "vi"}).Body.String()

	assertContains(t, body, "Trung tâm trợ lý", "Việc đang làm:", "Trạng thái trợ lý", "Xoa đầu")
}
