package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type modelView struct {
	Name       string
	Total      string
	TotalTitle string
	Agents     string
	Bar        string
}

type agentRowView struct {
	Href        string
	Type        string
	Activity    activityView
	Since       string
	Model       string
	ModelID     string
	Task        string
	Project     string
	Source      string
	Age         string
	Tokens      string
	TokensTitle string
}

func modelViews(page web.Page, models []application.ModelUsage) []modelView {
	views := make([]modelView, 0, len(models))
	for _, m := range models {
		views = append(views, modelView{
			Name:       familyLabel(m.Family),
			Total:      page.Compact(m.Tokens),
			TotalTitle: page.Num(m.Tokens),
			Agents:     page.T(keyModelsAgents, page.Count(m.Agents, keyCountAgentOne, keyCountAgentOther), m.Percent, approxCost(page, m.Tokens, m.Cost)),
			Bar:        "ov-bar-fill " + familyClass(m.Family) + " " + pctClass(m.Percent),
		})
	}
	return views
}

func agentRowViews(page web.Page, agents []application.AgentRow, now time.Time) []agentRowView {
	views := make([]agentRowView, 0, len(agents))
	for _, a := range agents {
		href := ""
		if a.ID != "" {
			href = agentHref(a.ID)
		}
		views = append(views, agentRowView{
			Href:        href,
			Type:        typeLabel(page, a.Type),
			Activity:    activityOf(page, a.Activity, now),
			Since:       sinceMillis(a.Started),
			Model:       agentModelLabel(page, a.Model, a.Family),
			ModelID:     a.Model,
			Task:        a.Task,
			Project:     a.Project,
			Source:      sourceLabel(page, a.Source),
			Age:         page.Dur(a.Duration),
			Tokens:      page.Compact(a.Tokens),
			TokensTitle: page.Num(a.Tokens),
		})
	}
	return views
}
