package api

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestTreeAndRadarFindAnAgentByTheSameWords(t *testing.T) {
	page := testPage(t, i18n.EN)
	activity := application.Activity{Kind: "testing", Detail: "vitest run part0"}

	for _, running := range []bool{true, false} {
		node := graphNodeFor(page, "agent-1", "general-purpose", "claude-sonnet-5-6", "sonnet", 10, activity, running, false, graphRect{})
		card := radarAgentFor(page, "agent-1", "general-purpose", "claude-sonnet-5-6", "sonnet", 10, activity, running, false)

		if node.ID != "agent-1" || node.Search != card.Search {
			t.Fatalf("running %v: tree %q, radar %q", running, node.Search, card.Search)
		}
	}
}
