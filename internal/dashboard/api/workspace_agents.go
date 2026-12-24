package api

import (
	"net/url"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceAgentView struct {
	Href        string
	Activity    activityView
	Type        string
	Family      string
	ModelID     string
	Task        string
	Tokens      string
	TokensTitle string
	ChipClass   string
	Search      string
	Selected    bool
}

func workspaceAgentViews(page web.Page, agents []application.WorkspaceAgent, now time.Time, leadByCLI map[string]string, selectedLeadID string) []workspaceAgentView {
	views := make([]workspaceAgentView, 0, len(agents))
	for _, agent := range agents {
		activity := activityOf(page, agent.Activity, now)
		family := agentModelLabel(page, agent.Model, agent.Family)
		href := agentSelectHref(agent.ID)
		selected := selectedLeadID == "" && agent.Selected
		if leadID, ok := leadByCLI[agent.ID]; ok {
			href = workspacePath + "?" + queryLead + "=" + url.QueryEscape(leadID)
			selected = selectedLeadID != "" && selectedLeadID == leadID
		}
		views = append(views, workspaceAgentView{
			Href:        href,
			Activity:    activity,
			Type:        typeLabel(page, agent.Type),
			Family:      family,
			ModelID:     agent.Model,
			Task:        agent.Task,
			Tokens:      page.Compact(agent.Tokens),
			TokensTitle: page.Num(agent.Tokens),
			ChipClass:   chipClass(agent.Family),
			Search:      joinNonEmpty(" ", activity.Label, activity.Detail, agent.Type, agent.Task, agent.Family, agent.Model, family, agent.ID),
			Selected:    selected,
		})
	}
	return views
}
