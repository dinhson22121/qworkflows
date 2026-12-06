package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceAgentView struct {
	Href      string
	Team      string
	Type      string
	Family    string
	Task      string
	Tokens    string
	ChipClass string
	Search    string
	Selected  bool
}

func workspaceAgentViews(page web.Page, agents []application.WorkspaceAgent) []workspaceAgentView {
	views := make([]workspaceAgentView, 0, len(agents))
	for _, agent := range agents {
		views = append(views, workspaceAgentView{
			Href:      agentSelectHref(agent.ID),
			Team:      teamLabel(page, agent.Team),
			Type:      agent.Type,
			Family:    familyLabel(agent.Family),
			Task:      agent.Task,
			Tokens:    tokenShort(agent.Tokens),
			ChipClass: chipClass(agent.Family),
			Search:    joinNonEmpty(" ", agent.Team, agent.Type, agent.Task, agent.Family, agent.ID),
			Selected:  agent.Selected,
		})
	}
	return views
}
