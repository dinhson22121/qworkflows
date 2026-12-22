package api

import (
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceKPIView struct {
	Label      string
	Value      string
	ValueTitle string
	Note       string
	Bar        string
}

func workspaceKPIViews(page web.Page, ws application.Workspace) []workspaceKPIView {
	k := ws.KPIs
	kpis := []workspaceKPIView{
		{
			Label: page.T(wsKeyKPIRunning),
			Value: page.Num(int64(k.RunningAgents)),
			Note:  page.T(wsKeyKPIRunningNote, page.Count(k.Leads, keyCountLeadOne, keyCountLeadOther), page.Count(k.Subagents, keyCountSubOne, keyCountSubOther)),
		},
		{
			Label:      page.T(wsKeyKPITokens),
			Value:      page.Compact(k.TokensToday),
			ValueTitle: page.Num(k.TokensToday),
			Note:       topFamilyNote(page, k),
			Bar:        fillClass(k.TopPercent),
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

func limitKPIViews(page web.Page, limits application.Limits) []workspaceKPIView {
	var kpis []workspaceKPIView
	if limit := limits.FiveHour; limit != nil {
		kpis = append(kpis, limitKPIView(page.T(wsKeyLimit5), page.T(wsKeyReset5, page.Dur(limit.ResetsIn)), limit.Percent))
	}
	if limit := limits.SevenDay; limit != nil {
		kpis = append(kpis, limitKPIView(page.T(wsKeyLimit7), page.T(wsKeyReset7, page.DateTime(limit.ResetsAt)), limit.Percent))
	}
	return kpis
}

func limitKPIView(label, note string, percent int) workspaceKPIView {
	return workspaceKPIView{Label: label, Value: fmt.Sprintf("%d%%", percent), Note: note, Bar: fillClass(percent)}
}
