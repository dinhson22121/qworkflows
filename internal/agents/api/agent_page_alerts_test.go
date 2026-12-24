package api

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestAgentPageLoadsAlertsScriptForTheSidebarButton(t *testing.T) {
	detail := testDetail()
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/agents/agent-1")

	if !strings.Contains(rec.Body.String(), "alerts.js") {
		t.Fatal("agent page does not load alerts.js; the alerts button would be dead")
	}
}
