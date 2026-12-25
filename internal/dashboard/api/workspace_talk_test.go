package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestWorkspaceCardCarriesTheTalkParts(t *testing.T) {
	body := getWorkspaceWith(t, application.Workspace{}, workspacePath, nil)

	for _, want := range []string{"data-talk-stage", "data-talk-bubble hidden", "data-talk-announce", `aria-live="polite"`, "data-talk-draft hidden", "data-talk-toggle", "data-talk-list", "data-talk-tokens hidden", "data-talk-limit hidden", "data-message-hint", "/static/companion_talk.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("workspace page lacks %q", want)
		}
	}
}

func TestOtherCompanionCardsHaveNoTalkParts(t *testing.T) {
	view := newCompanionCard(testPage(t, i18n.EN), application.Companion{}, ChatPanelResult{}, "", true)

	if view.Message != nil {
		t.Fatal("only the workspace card talks")
	}
}

func TestTalkSentencesAreTranslated(t *testing.T) {
	for _, lang := range []i18n.Lang{i18n.VI, i18n.EN} {
		var labels map[string]string
		if err := json.Unmarshal([]byte(newMessageView(testPage(t, lang)).Labels), &labels); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"ws.talk.name", "ws.talk.hint", "ws.talk.tokens", "ws.talk.replace", "chat.error.companion_busy", "chat.error.companion_off"} {
			if labels[key] == "" || labels[key] == key {
				t.Errorf("%s label %q = %q", lang, key, labels[key])
			}
		}
	}
}
