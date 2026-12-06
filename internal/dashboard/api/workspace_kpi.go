package api

import (
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceKPIView struct {
	Label string
	Value string
	Note  string
	Bar   string
}

func workspaceKPIViews(page web.Page, ws application.Workspace) []workspaceKPIView {
	k := ws.KPIs
	kpis := []workspaceKPIView{
		{
			Label: page.T(wsKeyKPIRunning),
			Value: page.Num(int64(k.RunningAgents)),
			Note:  page.T(wsKeyKPIRunningNote, k.Leads, k.Subagents, k.QgateRuns),
		},
		{
			Label: page.T(wsKeyKPITokens),
			Value: page.Num(k.TokensToday),
			Note:  topFamilyNote(page, k),
			Bar:   fillClass(k.TopPercent),
		},
	}
	return append(kpis, limitKPIViews(page, ws.Limits)...)
}

func topFamilyNote(page web.Page, k application.WorkspaceKPIs) string {
	if k.TopFamily == "" {
		return ""
	}
	return page.T(wsKeyKPITokensNote, familyLabel(k.TopFamily), k.TopPercent)
}

func limitKPIViews(page web.Page, limits *application.Limits) []workspaceKPIView {
	if limits == nil {
		return nil
	}
	return []workspaceKPIView{
		{
			Label: page.T(wsKeyLimit5),
			Value: fmt.Sprintf("%d%%", limits.FiveHourPercent),
			Note:  page.T(wsKeyReset5, page.Dur(limits.FiveHourResets)),
			Bar:   fillClass(limits.FiveHourPercent),
		},
		{
			Label: page.T(wsKeyLimit7),
			Value: fmt.Sprintf("%d%%", limits.SevenDayPercent),
			Note:  page.T(wsKeyReset7, page.DateTime(limits.SevenDayResets)),
			Bar:   fillClass(limits.SevenDayPercent),
		},
	}
}
