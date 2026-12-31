package api

import (
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
)

func TestBothWorkspaceCardsCanBeEnlarged(t *testing.T) {
	body := getWorkspaceWith(t, application.Workspace{}, workspacePath, nil)

	for _, name := range []string{"graph", "panel"} {
		if !strings.Contains(body, `data-enlarge-card="`+name+`"`) {
			t.Errorf("card %s cannot be enlarged", name)
		}
	}
	if got := strings.Count(body, "data-enlarge aria-pressed"); got != 2 {
		t.Errorf("enlarge buttons = %d, want 2", got)
	}
	if script := strings.Index(body, "/static/enlarge.js"); script < 0 || script > strings.Index(body, "/static/workspace.js") {
		t.Error("enlarge.js must load before workspace.js so Escape sees an open menu")
	}
}
