package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceAgentView struct {
	Href        string
	Activity    activityView
	Type        string
	Family      string
	Task        string
	Tokens      string
	TokensTitle string
	ChipClass   string
	Search      string
	Selected    bool
}

func workspaceAgentViews(page web.Page, agents []application.WorkspaceAgent, now time.Time) []workspaceAgentView {
	views := make([]workspaceAgentView, 0, len(agents))
	for _, agent := range agents {
		activity := activityOf(page, agent.Activity, now)
		family := modelFamilyLabel(page, agent.Model, agent.Family)
		views = append(views, workspaceAgentView{
			Href:        agentSelectHref(agent.ID),
			Activity:    activity,
			Type:        typeLabel(page, agent.Type),
			Family:      family,
			Task:        agent.Task,
			Tokens:      page.Compact(agent.Tokens),
			TokensTitle: page.Num(agent.Tokens),
			ChipClass:   chipClass(agent.Family),
			Search:      joinNonEmpty(" ", activity.Label, activity.Detail, agent.Type, agent.Task, agent.Family, agent.Model, family, agent.ID),
			Selected:    agent.Selected,
		})
	}
	return views
}
