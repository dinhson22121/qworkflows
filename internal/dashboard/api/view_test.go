package api

import (
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestOverviewViewWaitingAndUnpricedSummaries(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := application.Overview{
		RunningCount:   0,
		UnpricedModels: []string{"m1", "m2", "m3", "m4"},
	}
	view := newOverviewView(page, ov, nil, testNow)

	if view.StateChip != "Idle" || view.HasRunning {
		t.Errorf("idle state = %+v", view)
	}
	if !view.UnpricedWarn || view.UnpricedValue != "4 models" || view.UnpricedNote != "m1, m2, m3 +1 more" {
		t.Errorf("unpriced = %q / %q / %v", view.UnpricedValue, view.UnpricedNote, view.UnpricedWarn)
	}
	if view.WaitingHref != "" {
		t.Errorf("waiting href = %q, want empty", view.WaitingHref)
	}
}

func TestOverviewViewWaitingDeduplicatesSameLeadAcrossBothSources(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := application.Overview{
		RunningCount:    2,
		WaitingAgentIDs: []string{"cli-1", "cli-2"},
	}
	leads := []WaitingLead{
		{LeadID: "lead-a", CLISessionID: "cli-1"},
		{LeadID: "lead-b", CLISessionID: ""},
	}
	view := newOverviewView(page, ov, leads, testNow)

	if view.WaitingValue != "3 waiting" {
		t.Fatalf("WaitingValue = %q, want 3 waiting (cli-1 counted once)", view.WaitingValue)
	}
	if view.WaitingHref != "/chat?lead=lead-a" {
		t.Errorf("WaitingHref = %q, want /chat?lead=lead-a", view.WaitingHref)
	}
}

func TestOverviewViewSourceLastSyncProjectDatesAndEmptySubagentType(t *testing.T) {
	viPage := testPage(t, i18n.VI)
	ov := application.Overview{
		Desks: []application.FloorDesk{
			{Slot: 2, ID: "sub-1", Type: "", Family: "haiku", Model: "claude-haiku-4-5", Activity: application.Activity{Kind: "testing"}},
		},
		Sources: []application.DataSource{
			{Name: "Claude Code", Kind: application.SourceKindClaude, Path: "~/.claude/projects", Available: true, LastActivity: testNow.Add(-12 * time.Second)},
			{Name: "agy", Kind: application.SourceKindAgy, Path: "~/.gemini/antigravity-cli", Available: false},
		},
		Projects: []application.RecentProject{
			{Name: "my repo", LastActivity: testNow, LatestLeadID: "lead-7"},
		},
	}
	view := newOverviewView(viPage, ov, nil, testNow)

	if len(view.Desks) != 1 || view.Desks[0].Type != "Đa năng" {
		t.Errorf("empty subagent type = %+v, want Đa năng", view.Desks)
	}
	if !strings.Contains(view.Projects[0].LastActive, viPage.DateTime(testNow)) {
		t.Errorf("VI project date = %q, want locale datetime %q", view.Projects[0].LastActive, viPage.DateTime(testNow))
	}
	if len(view.Sources) != 2 || !view.Sources[0].Available || view.Sources[1].Available {
		t.Errorf("Sources = %+v", view.Sources)
	}
}
