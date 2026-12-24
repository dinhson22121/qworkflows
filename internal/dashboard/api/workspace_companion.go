package api

import (
	"strconv"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type companionView struct {
	StateLabel string
	Bubble     string
	BubbleHref string
	BubbleLink string
	Name       string
}

func companionViewFor(page web.Page, companion application.Companion, leadByCLI map[string]string) companionView {
	view := companionView{
		StateLabel: page.T(wsKeyCompanionState + string(companion.State)),
		Name:       page.T(wsKeyCompanionName),
	}
	view.Bubble = companionMessage(page, companion)
	if companion.State == application.CompanionNeeds {
		view.BubbleHref = workspaceHref(companion.Agent.ID, leadByCLI)
		view.BubbleLink = page.T(wsKeyCompanionOpen)
	}
	return view
}

func companionMessage(page web.Page, companion application.Companion) string {
	key := wsKeyCompanionLines + string(companion.Situation) + "." + strconv.Itoa(companion.Variant)
	switch companion.Situation {
	case application.SituationWaiting, application.SituationFinished:
		return page.T(key, agentDisplayName(page, companion.Agent))
	case application.SituationWorking:
		return page.T(key, agentDisplayName(page, companion.Agent), lowerFirst(page.T(keyActivityPrefix+companion.Agent.Activity.Kind)))
	default:
		return page.T(key)
	}
}

func agentDisplayName(page web.Page, agent application.WorkspaceAgent) string {
	return strings.TrimSpace(typeLabel(page, agent.Type) + " " + agentModelLabel(page, agent.Model, agent.Family))
}

func lowerFirst(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	return strings.ToLower(string(runes[0])) + string(runes[1:])
}
