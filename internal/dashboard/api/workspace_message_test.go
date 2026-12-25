package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestOnlyTheWorkspaceCompanionCardHasAMessageBox(t *testing.T) {
	page := testPage(t, i18n.EN)

	workspace := companionViewFor(page, application.Companion{}, ChatPanelResult{}).Message
	other := newCompanionCard(page, application.Companion{}, ChatPanelResult{}, "", true).Message

	if workspace == nil || other != nil {
		t.Fatalf("message box: workspace %v, other cards %v", workspace, other)
	}
}

func TestMessageBoxSaysWhoReadsItAndCarriesItsSentences(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.VI, i18n.EN} {
		page := testPage(t, lang)

		box := newMessageView(page)

		if !strings.Contains(box.Hint, page.T(wsKeyCompanionName)) {
			t.Errorf("%s hint %q does not name the companion", lang, box.Hint)
		}
		var labels map[string]string
		if err := json.Unmarshal([]byte(box.Labels), &labels); err != nil {
			t.Fatal(err)
		}
		for _, key := range messageLabelKeys {
			if labels[key] == "" || labels[key] == key {
				t.Errorf("%s label %q = %q", lang, key, labels[key])
			}
		}
	}
}

func TestWorkspacePageRendersTheMessageBoxAndItsScripts(t *testing.T) {
	body := getWorkspaceWith(t, application.Workspace{}, workspacePath, nil)

	for _, want := range []string{"data-message-box", "data-message-input", `href="/chat?new=1"`, "/static/chat.js", "/static/lead_message.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("workspace page lacks %q", want)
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
