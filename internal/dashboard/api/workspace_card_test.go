package api

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

func TestTheCompanionCardHasNoMessageArea(t *testing.T) {
	body := getWorkspaceWith(t, application.Workspace{}, workspacePath, nil)

	for _, gone := range []string{"data-message", "data-talk", "/static/chat.js", "/static/lead_message.js", "/static/companion_talk.js"} {
		if strings.Contains(body, gone) {
			t.Errorf("workspace page still has %q", gone)
		}
	}
}

func TestEveryWorkspaceCardCanBeEnlarged(t *testing.T) {
	body := getWorkspaceWith(t, application.Workspace{}, workspacePath, nil)

	for _, name := range []string{"agents", "graph", "feed", "console", "companion"} {
		if !strings.Contains(body, `data-enlarge-card="`+name+`"`) {
			t.Errorf("card %s cannot be enlarged", name)
		}
	}
	if got := strings.Count(body, "data-enlarge aria-pressed"); got != 5 {
		t.Errorf("enlarge buttons = %d, want 5", got)
	}
	if script := strings.Index(body, "/static/enlarge.js"); script < 0 || script > strings.Index(body, "/static/workspace.js") {
		t.Error("enlarge.js must load before workspace.js so Escape sees an open menu")
	}
}
