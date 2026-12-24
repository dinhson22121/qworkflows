package api

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

func TestFamilyToneMapsKnownFamiliesAndFallsBack(t *testing.T) {
	cases := map[string]string{
		"Opus":   "opus",
		" haiku": "haiku",
		"sonnet": "sonnet",
		"fable":  "fable",
		"MYTHOS": "mythos",
		"gpt":    "other",
		"":       "other",
	}
	for input, want := range cases {
		if got := familyTone(input); got != want {
			t.Errorf("familyTone(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestFamilyClassesUseToneSuffix(t *testing.T) {
	if got := chipClass("opus"); got != "chip-opus" {
		t.Errorf("chipClass = %q", got)
	}
	if got := strokeClass("haiku"); got != "stroke-haiku" {
		t.Errorf("strokeClass = %q", got)
	}
	if got := backgroundClass("unknown"); got != "bg-other" {
		t.Errorf("backgroundClass = %q", got)
	}
}

func TestFillClassClampsPercent(t *testing.T) {
	if got := fillClass(250); got != "ws-fill pct-100" {
		t.Errorf("fillClass(250) = %q", got)
	}
	if got := fillClass(-4); got != "ws-fill pct-0" {
		t.Errorf("fillClass(-4) = %q", got)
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

func TestFormatCoordRoundsToOneDecimal(t *testing.T) {
	if got := formatCoord(12.345); got != "12.3" {
		t.Errorf("formatCoord = %q", got)
	}
}

func TestGraphPlacementNeverOverlapsForCounts1To12(t *testing.T) {
	page := mustWorkspacePage(t)
	leadBox := graphBox{left: graphCenterX - 31, top: graphLeadYTop - 31, right: graphCenterX + 31, bottom: graphLeadYTop + 31}
	for count := 1; count <= graphMaxNodes; count++ {
		nodes := make([]application.GraphNode, count)
		for i := range nodes {
			nodes[i] = application.GraphNode{Type: "security-reviewer", Family: "gemini", Running: true, Activity: application.Activity{Kind: "running"}}
		}
		graph := workspaceGraphViews(page, application.Graph{LeadFamily: "opus", Nodes: nodes})
		boxes := make([]graphBox, 0, count*2)
		for i, n := range graph.Nodes {
			x, y := placeNode(i, count)
			w := pillWidth(n.Label)
			pill := graphBox{left: x - w/2, top: y - graphPillHalfH, right: x + w/2, bottom: y + graphPillHalfH}
			label := graphBox{left: x - w/2, top: y + graphTypeOffset - 10, right: x + w/2, bottom: y + graphTypeOffset + 3}
			for _, b := range []graphBox{pill, label} {
				if b.left < 0 || b.right > graphWidth || b.top < 0 || b.bottom > graphHeight {
					t.Fatalf("count=%d node=%d out of bounds: %+v", count, i, b)
				}
				if boxesOverlap(b, leadBox) {
					t.Fatalf("count=%d node=%d overlaps lead: %+v", count, i, b)
				}
				for _, prev := range boxes {
					if boxesOverlap(b, prev) {
						t.Fatalf("count=%d node=%d overlaps another box: %+v vs %+v", count, i, b, prev)
					}
				}
				boxes = append(boxes, b)
			}
		}
	}
}

func TestGraphNodeTruncatesLongNameAndKeepsFullTitle(t *testing.T) {
	view := graphNodeFor(mustWorkspacePage(t), 0, 1, application.GraphNode{
		Type:     "very-long-specialist-agent-name",
		Family:   "haiku",
		Running:  true,
		Activity: application.Activity{Kind: "running"},
	})
	if !strings.HasSuffix(view.Label, "…") {
		t.Fatalf("Label = %q, want ellipsis truncation", view.Label)
	}
	if !strings.Contains(view.Title, "very-long-specialist-agent-name") {
		t.Fatalf("Title = %q, want full type name", view.Title)
	}
	if view.NodeClass != "stroke-haiku" {
		t.Fatalf("NodeClass = %q", view.NodeClass)
	}
}

func boxesOverlap(a, b graphBox) bool {
	return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top
}

func TestWorkspaceTerminalForReturnsEmptyWithoutSelection(t *testing.T) {
	terminal := workspaceTerminalFor(mustWorkspacePage(t), application.Workspace{})
	if terminal.Active {
		t.Error("terminal active without selection")
	}
}

func TestWorkspaceTerminalForFallsBackToIDWhenAgentUnknown(t *testing.T) {
	terminal := workspaceTerminalFor(mustWorkspacePage(t), application.Workspace{SelectedID: "ghost"})
	if !terminal.Active || terminal.Title != "ghost" || terminal.Family != "" {
		t.Errorf("terminal = %+v", terminal)
	}
}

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

func TestWorkspaceAgentViewsSearchIncludesModelAndDisplayedFamily(t *testing.T) {
	page := mustWorkspacePage(t)
	views := workspaceAgentViews(page, []application.WorkspaceAgent{
		{ID: "a1", Type: "lead", Family: "opus", Model: "claude-opus-4-6", Task: "ship"},
	}, testNow, nil, "")
	if len(views) != 1 {
		t.Fatalf("len = %d, want 1", len(views))
	}
	if !strings.Contains(views[0].Search, "claude-opus-4-6") || !strings.Contains(views[0].Search, "Opus") {
		t.Fatalf("Search = %q, want model and displayed family", views[0].Search)
	}
}

func TestWorkspaceAgentViewsLinksManagedLeadSessionToLeadQuery(t *testing.T) {
	page := mustWorkspacePage(t)
	views := workspaceAgentViews(page, []application.WorkspaceAgent{
		{ID: "cli-1", Type: "lead", Family: "opus", Selected: false},
		{ID: "sub-1", Type: "tdd-guide", Family: "sonnet", Selected: true},
	}, testNow, map[string]string{"cli-1": "lead-9"}, "lead-9")
	if views[0].Href != "/workspace?lead=lead-9" || !views[0].Selected {
		t.Fatalf("managed lead row = %+v, want /workspace?lead=lead-9 selected", views[0])
	}
	if views[1].Href != "/workspace?agent=sub-1" || views[1].Selected {
		t.Fatalf("other row = %+v, want /workspace?agent=sub-1 unselected", views[1])
	}
}
