package api

import (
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
	view := newOverviewView(page, ov, ChatPanelResult{}, testNow)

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

func TestOverviewViewSourceLastSyncAndProjectLinks(t *testing.T) {
	page := testPage(t, i18n.EN)
	ov := application.Overview{
		Sources: []application.DataSource{
			{Name: "Claude Code", Kind: application.SourceKindClaude, Path: "~/.claude/projects", Available: true, LastActivity: testNow.Add(-12 * time.Second)},
			{Name: "agy", Kind: application.SourceKindAgy, Path: "~/.gemini/antigravity-cli", Available: false},
		},
		Projects: []application.RecentProject{
			{Name: "my repo", LastActivity: testNow, LatestLeadID: "lead-7"},
		},
	}
	view := newOverviewView(page, ov, ChatPanelResult{}, testNow)

	if view.LastSync != "Last activity · 12s ago" {
		t.Errorf("LastSync = %q", view.LastSync)
	}
	if len(view.Sources) != 2 || !view.Sources[0].Available || view.Sources[1].Available {
		t.Errorf("Sources = %+v", view.Sources)
	}
	if len(view.Projects) != 1 || view.Projects[0].ChatHref != "/chat?agent=lead-7" || view.Projects[0].HistoryHref != "/history?project=my+repo" {
		t.Errorf("Projects = %+v", view.Projects)
	}
}
