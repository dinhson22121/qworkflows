package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type modelView struct {
	Name   string
	Total  string
	Agents string
	Bar    string
}

type agentRowView struct {
	Type    string
	Team    string
	Model   string
	Task    string
	Project string
	Source  string
	Age     string
	Tokens  string
}

func modelViews(page web.Page, models []application.ModelUsage) []modelView {
	views := make([]modelView, 0, len(models))
	for _, m := range models {
		views = append(views, modelView{
			Name:   familyLabel(m.Family),
			Total:  page.Num(m.Tokens),
			Agents: page.T(keyModelsAgents, m.Agents, m.Percent, page.Money(m.Cost)),
			Bar:    "ov-bar-fill " + familyClass(m.Family) + " " + pctClass(m.Percent),
		})
	}
	return views
}

func agentRowViews(page web.Page, agents []application.AgentRow) []agentRowView {
	views := make([]agentRowView, 0, len(agents))
	for _, a := range agents {
		views = append(views, agentRowView{
			Type:    a.Type,
			Team:    teamLabel(page, a.Team),
			Model:   firstNonEmpty(familyLabel(a.Family), a.Model),
			Task:    a.Task,
			Project: a.Project,
			Source:  sourceLabel(page, a.Source),
			Age:     page.Dur(a.Duration),
			Tokens:  page.Num(a.Tokens),
		})
	}
	return views
}
