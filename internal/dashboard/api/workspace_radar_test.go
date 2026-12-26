package api

import (
	"strings"
	"testing"
)

func radarPage(t *testing.T, target, lang string) string {
	t.Helper()
	handler := newWorkspaceTestHandler(t, &fakeWorkspace{ws: richWorkspace()})
	rec := get(t, handler, target, map[string]string{"Accept-Language": lang})
	return rec.Body.String()
}

func TestRadarLinksEveryAgentForThePanel(t *testing.T) {
	body := radarPage(t, "/workspace?agent=agent-1", "en")

	for _, id := range []string{"lead-1", "agent-1", "agent-2", "agent-3"} {
		if !strings.Contains(body, `data-agent-id="`+id+`" href="/workspace?agent=`+id+`"`) {
			t.Fatalf("radar has no link for %s", id)
		}
	}
	if !strings.Contains(body, `href="/workspace?agent=agent-1" aria-current="true"`) {
		t.Fatal("chosen agent is not marked")
	}
	if strings.Contains(body, `href="/workspace?agent=agent-2" aria-current`) {
		t.Fatal("another agent is marked")
	}
}

func TestRadarShowsStateToolAndBothViewsWithoutInlineStyle(t *testing.T) {
	body := radarPage(t, "/workspace", "vi")

	for _, want := range []string{"Đang nghĩ", "Chạy test", `data-graph-choice="tree"`, `class="ws-graph-svg"`, "radar-wide", "radar-narrow", "radar-line is-working radar-g0", `marker-end="url(#radar-wide-arrow0)"`, `class="radar-spark radar-g0"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q", want)
		}
	}
	if strings.Contains(body, "style=") {
		t.Fatal("inline style breaks the content policy")
	}
}

func TestRadarCardsShowTheTaskOfEachAgent(t *testing.T) {
	ws := richWorkspace()
	ws.Graph.Leads[0].Task = "Fix the coupon rounding"
	ws.Graph.Leads[0].Subagents[0].Task = "Check the totals"
	body := getWorkspaceWithHeaders(t, ws, "/workspace", nil, englishHeaders)

	for _, want := range []string{`<span class="radar-task">Fix the coupon rounding</span>`, `<span class="radar-task">Check the totals</span>`} {
		if !strings.Contains(body, want) {
			t.Errorf("radar missing %s", want)
		}
	}
}
