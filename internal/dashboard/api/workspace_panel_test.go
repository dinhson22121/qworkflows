package api

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestWorkspaceOpensNoPanelWithoutAnAgentToShow(t *testing.T) {
	view := newWorkspaceView(testPage(t, i18n.EN), application.Workspace{}, testNow, ChatPanelResult{}, true)

	if view.PanelOpen || !view.ShowSide {
		t.Fatalf("panel open = %v, side shown = %v", view.PanelOpen, view.ShowSide)
	}
}
