package api

import (
	"net/url"
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	toneWorking   = "working"
	toneThinking  = "thinking"
	toneReplied   = "replied"
	activityWait  = "waiting"
	activityThink = "thinking"
	activityDone  = "replied"
)

type workspaceAgentView struct {
	Href        string
	Activity    activityView
	Type        string
	Family      string
	ModelLabel  string
	ModelID     string
	Task        string
	Tokens      string
	TokensTitle string
	Tone        string
	Search      string
	Selected    bool
}

func workspaceAgentViews(page web.Page, agents []application.WorkspaceAgent, now time.Time, chat ChatPanelResult, panel chatChoice) []workspaceAgentView {
	views := make([]workspaceAgentView, 0, len(agents))
	for _, agent := range agents {
		activity := activityOf(page, agent.Activity, now)
		tone := activityTone(agent.Activity.Kind)
		if chat.WaitingCLI[agent.ID] {
			activity.Label = page.T(keyActivityPrefix + activityWait)
			tone = toneThinking
		}
		family := agentModelLabel(page, agent.Model, agent.Family)
		views = append(views, workspaceAgentView{
			Href:        workspaceHref(agent.ID, chat.LeadByCLISession),
			Activity:    activity,
			Type:        typeLabel(page, agent.Type),
			Family:      agent.Family,
			ModelLabel:  family,
			ModelID:     agent.Model,
			Task:        agent.Task,
			Tokens:      page.T(wsKeyAgentTokens, page.Compact(agent.Tokens)),
			TokensTitle: page.Num(agent.Tokens),
			Tone:        tone,
			Search:      joinNonEmpty(" ", activity.Label, activity.Detail, agent.Type, agent.Task, agent.Family, agent.Model, family, agent.ID),
			Selected:    panel.marks(agent, chat.LeadByCLISession),
		})
	}
	return views
}

type chatChoice struct {
	open           bool
	selectedLeadID string
}

func (c chatChoice) marks(agent application.WorkspaceAgent, leadByCLI map[string]string) bool {
	if !c.open {
		return false
	}
	if leadID, ok := leadByCLI[agent.ID]; ok {
		return c.selectedLeadID != "" && c.selectedLeadID == leadID
	}
	return c.selectedLeadID == "" && agent.Selected
}

func workspaceHref(id string, leadByCLI map[string]string) string {
	if leadID, ok := leadByCLI[id]; ok {
		return workspacePath + "?" + queryLead + "=" + url.QueryEscape(leadID)
	}
	return agentSelectHref(id)
}

func activityTone(kind string) string {
	switch kind {
	case activityThink, activityWait:
		return toneThinking
	case activityDone:
		return toneReplied
	default:
		return toneWorking
	}
}
