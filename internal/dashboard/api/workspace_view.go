package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceView struct {
	web.Page
	Head    workspaceHeadView
	Graph   workspaceGraphView
	Radar   radarView
	Panel   panelView
	Filters workspaceFilters
}

type filterOption struct {
	Value string
	Label string
}

type workspaceFilters struct {
	Statuses []filterOption
	Families []filterOption
}

func newWorkspaceView(page web.Page, ws application.Workspace, chat ChatPanelResult, selected string) workspaceView {
	return workspaceView{
		Page:    page,
		Head:    workspaceHeadViews(page, ws),
		Graph:   workspaceGraphViews(page, ws.Graph, chat),
		Radar:   newRadarView(page, ws.Graph, chat, selected),
		Filters: workspaceFilterOptions(page),
	}
}

func workspaceFilterOptions(page web.Page) workspaceFilters {
	statuses := []filterOption{{Value: toneWorking, Label: page.T(wsKeyFilterTone + toneWorking)}, {Value: toneThinking, Label: page.T(wsKeyFilterTone + toneThinking)}, {Value: toneReplied, Label: page.T(wsKeyFilterTone + toneReplied)}}
	families := make([]filterOption, 0, len(filterFamilies))
	for _, family := range filterFamilies {
		families = append(families, filterOption{Value: family, Label: familyLabel(family)})
	}
	return workspaceFilters{Statuses: statuses, Families: families}
}
