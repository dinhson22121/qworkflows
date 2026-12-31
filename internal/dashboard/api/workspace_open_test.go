package api

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func openGraphLead(running bool, kind string) application.Graph {
	return application.Graph{Leads: []application.GraphLead{{
		ID:       "lead-open",
		Type:     "lead",
		Family:   "opus",
		Activity: application.Activity{Kind: kind, Detail: "Bash npm test"},
		Running:  running,
	}}}
}

func TestTreeShowsOpenLeadAsIdleWithoutRunningMarks(t *testing.T) {
	page := testPage(t, i18n.EN)

	view := workspaceGraphViews(page, openGraphLead(false, "editing"), ChatPanelResult{})

	node := view.Leads[0].graphNodeView
	if node.State != page.T(wsKeyGraphIdle) {
		t.Errorf("state = %q, want the idle text", node.State)
	}
	if node.Class != "is-finished" || node.Tone != toneReplied {
		t.Errorf("class = %q tone = %q, want is-finished and replied", node.Class, node.Tone)
	}
	if strings.Contains(node.Search, "Bash npm test") {
		t.Errorf("search %q carries tool detail of an idle lead", node.Search)
	}
}

func TestTreeKeepsWaitingTextForOpenLeadThatAsked(t *testing.T) {
	page := testPage(t, i18n.EN)

	view := workspaceGraphViews(page, openGraphLead(false, "editing"), ChatPanelResult{WaitingCLI: map[string]bool{"lead-open": true}})

	node := view.Leads[0].graphNodeView
	if node.State != page.T(keyActivityPrefix+activityWait) {
		t.Errorf("state = %q, want the waiting text", node.State)
	}
	if node.Tone != activityTone(activityWait) || node.Class != "is-finished" {
		t.Errorf("tone = %q class = %q", node.Tone, node.Class)
	}
}

func TestTreeRunningLeadKeepsActivityAndRunningClass(t *testing.T) {
	page := testPage(t, i18n.EN)

	view := workspaceGraphViews(page, openGraphLead(true, "editing"), ChatPanelResult{})

	node := view.Leads[0].graphNodeView
	if node.State != page.T(keyActivityPrefix+"editing") || node.Class != "is-running" {
		t.Errorf("state = %q class = %q", node.State, node.Class)
	}
	if node.Tone != activityTone("editing") {
		t.Errorf("tone = %q", node.Tone)
	}
}

func TestIdleStateFitsTheTreeNodeInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.EN, i18n.VI} {
		page := testPage(t, lang)
		if got := utf8.RuneCountInString(page.T(wsKeyGraphIdle)); got > graphMaxStateRunes {
			t.Errorf("%v: idle state is %d runes, node fits %d", lang, got, graphMaxStateRunes)
		}
	}
}

func findRadarAgent(t *testing.T, view radarView, id string) radarAgentView {
	t.Helper()
	for _, card := range view.Canvases[0].Cards {
		if card.Agent.ID == id {
			return card.Agent
		}
	}
	t.Fatalf("radar has no card for %s", id)
	return radarAgentView{}
}

func TestRadarShowsOpenLeadAsIdleAndFilterAsReplied(t *testing.T) {
	page := testPage(t, i18n.EN)

	view := newRadarView(page, openGraphLead(false, "editing"), ChatPanelResult{}, "")

	card := findRadarAgent(t, view, "lead-open")
	if card.State != page.T(wsKeyGraphIdle) || card.Filter != toneReplied || card.Tone != radarToneIdle || card.Tool != "" {
		t.Errorf("card = %+v", card)
	}
}

func TestRadarKeepsWaitingForOpenLeadThatAsked(t *testing.T) {
	page := testPage(t, i18n.EN)

	view := newRadarView(page, openGraphLead(false, "editing"), ChatPanelResult{WaitingCLI: map[string]bool{"lead-open": true}}, "")

	card := findRadarAgent(t, view, "lead-open")
	if card.State != page.T(keyActivityPrefix+activityWait) || card.Tone != radarToneWaiting || card.Filter != activityTone(activityWait) {
		t.Errorf("card = %+v", card)
	}
}

func TestRadarRunningLeadKeepsWorkingTone(t *testing.T) {
	page := testPage(t, i18n.EN)

	view := newRadarView(page, openGraphLead(true, "editing"), ChatPanelResult{}, "lead-open")

	card := findRadarAgent(t, view, "lead-open")
	if card.Tone != radarToneWorking || card.Tool != "Bash npm test" || !card.Selected {
		t.Errorf("card = %+v", card)
	}
}
