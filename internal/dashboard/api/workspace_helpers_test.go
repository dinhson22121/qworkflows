package api

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestTopFamilyNoteIsEmptyWithoutFamily(t *testing.T) {
	if got := topFamilyNote(mustWorkspacePage(t), application.WorkspaceKPIs{TopPercent: 40}); got != "" {
		t.Errorf("topFamilyNote = %q, want empty", got)
	}
}

func TestFeedTimeShowsClockTodayAndDateTimeEarlier(t *testing.T) {
	page := mustWorkspacePage(t)
	now := time.Date(2026, 4, 15, 16, 0, 0, 0, time.Local)
	today := time.Date(2026, 4, 15, 9, 30, 0, 0, time.Local)
	yesterday := time.Date(2026, 4, 14, 21, 15, 0, 0, time.Local)

	if got, want := feedTime(page, today, now), page.Clock(today); got != want {
		t.Errorf("today feedTime = %q, want %q", got, want)
	}
	if got, want := feedTime(page, yesterday, now), page.DateTime(yesterday); got != want {
		t.Errorf("yesterday feedTime = %q, want %q", got, want)
	}
}

func TestAgentAndStreamURLsEscapeIDs(t *testing.T) {
	if got := agentSelectHref("a b&c"); got != "/workspace?agent=a+b%26c" {
		t.Errorf("agentSelectHref = %q", got)
	}
	if got := messagesURL("a b"); got != "/api/agents/a%20b/messages" {
		t.Errorf("messagesURL = %q", got)
	}
	if got := streamURL("a&b"); got != "/api/events?agent=a%26b" {
		t.Errorf("streamURL = %q", got)
	}
}

func TestValidAgentIDAcceptsOnlySafeIdentifiers(t *testing.T) {
	cases := map[string]string{
		"agent-1":                "agent-1",
		"dev.lead_01":            "dev.lead_01",
		"":                       "",
		"has space":              "",
		"<script>":               "",
		strings.Repeat("a", 128): strings.Repeat("a", 128),
		strings.Repeat("a", 129): "",
	}
	for input, want := range cases {
		if got := validAgentID(input); got != want {
			t.Errorf("validAgentID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFilterOptionsCoverStatusesAndFamilies(t *testing.T) {
	options := workspaceFilterOptions(mustWorkspacePage(t))

	if len(options.Statuses) != 3 || options.Statuses[0].Value != toneWorking {
		t.Errorf("statuses = %+v", options.Statuses)
	}
	if len(options.Families) != len(filterFamilies) || options.Families[0].Label != "Opus" {
		t.Errorf("families = %+v", options.Families)
	}
}

func TestWorkspaceGraphShowsLeadWaitingForApproval(t *testing.T) {
	page := mustWorkspacePage(t)
	graph := application.Graph{Leads: []application.GraphLead{{ID: "cli-1", Type: "lead", Family: "opus", Activity: application.Activity{Kind: "editing"}}}}

	view := workspaceGraphViews(page, graph, ChatPanelResult{WaitingCLI: map[string]bool{"cli-1": true}})

	if got := view.Leads[0].State; !strings.Contains(got, page.T(keyActivityPrefix+activityWait)) {
		t.Fatalf("lead meta = %q, want waiting state", got)
	}
}

func TestCompanionShowsLeadWaitingForApprovalFirst(t *testing.T) {
	page := testPage(t, i18n.EN)
	chat := ChatPanelResult{
		WaitingCLI:       map[string]bool{"cli-1": true},
		LeadByCLISession: map[string]string{"cli-1": "lead-1"},
	}
	companion := application.Companion{State: application.CompanionWatching, Situation: application.SituationWorking, Watching: 3}

	view := companionViewFor(page, companion, chat)

	if view.Situation != string(application.SituationWaiting) || view.BubbleHref != "/workspace?lead=lead-1" {
		t.Fatalf("view = %+v, want waiting lead link", view)
	}
	if view.Watching != page.Count(3, wsKeyCompanionWatch+"one", wsKeyCompanionWatch+"other") {
		t.Fatalf("watching = %q", view.Watching)
	}
}

func TestCompanionKeepsAgentStateWithoutWaitingLead(t *testing.T) {
	page := testPage(t, i18n.EN)
	companion := application.Companion{State: application.CompanionBusy, Situation: application.SituationWorking}

	view := companionViewFor(page, companion, ChatPanelResult{})

	if view.Situation != string(application.SituationWorking) || view.BubbleHref != "" {
		t.Fatalf("view = %+v, want agent state", view)
	}
}

func TestConsoleViewsShowSeconds(t *testing.T) {
	page := testPage(t, i18n.EN)
	at := time.Date(2026, 12, 24, 9, 5, 7, 0, time.Local)

	views := consoleViews(page, []application.ConsoleLine{{At: at, Type: "lead", Detail: "run tests"}})

	if !strings.Contains(views[0].Text, "[09:05:07]") {
		t.Fatalf("console line = %q, want seconds in the time", views[0].Text)
	}
}

func TestConsoleViewsUseLocalTime(t *testing.T) {
	page := testPage(t, i18n.EN)
	original := time.Local
	time.Local = time.FixedZone("UTC+7", 7*3600)
	t.Cleanup(func() { time.Local = original })
	at := time.Date(2026, 12, 24, 2, 5, 7, 0, time.UTC)

	views := consoleViews(page, []application.ConsoleLine{{At: at, Type: "lead", Detail: "run tests"}})

	if !strings.Contains(views[0].Text, "[09:05:07]") {
		t.Fatalf("console line = %q, want local time 09:05:07", views[0].Text)
	}
}
