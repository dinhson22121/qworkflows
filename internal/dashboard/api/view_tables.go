package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type modelView struct {
	Name       string
	Total      string
	TotalTitle string
	Bar        string
	Agents     string
}

func modelViews(page web.Page, models []application.ModelUsage) []modelView {
	views := make([]modelView, 0, len(models))
	for _, m := range models {
		views = append(views, modelView{
			Name:       familyLabel(m.Family),
			Total:      page.Compact(m.Tokens),
			TotalTitle: page.Num(m.Tokens),
			Bar:        "ov-bar-fill " + familyClass(m.Family) + " " + pctClass(m.Percent),
			Agents:     page.T(keyModelsAgents, page.Count(m.Agents, keyCountAgentOne, keyCountAgentOther), m.Percent),
		})
	}
	return views
}
