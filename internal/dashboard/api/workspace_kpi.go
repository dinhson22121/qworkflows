package api

import (
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type workspaceHeadView struct {
	TokensLabel string
	TokensValue string
	TokensTitle string
	TokensNote  string
	ActiveLabel string
	Limits      []string
}

func workspaceHeadViews(page web.Page, ws application.Workspace) workspaceHeadView {
	k := ws.KPIs
	return workspaceHeadView{
		TokensLabel: page.T(wsKeyHeadTokens),
		TokensValue: page.Compact(k.TokensToday),
		TokensTitle: page.Num(k.TokensToday),
		TokensNote:  topFamilyNote(page, k),
		ActiveLabel: page.T(wsKeyHeadActive, k.RunningAgents),
		Limits:      limitLines(page, ws.Limits),
	}
}

func topFamilyNote(page web.Page, k application.WorkspaceKPIs) string {
	if k.TopFamily == "" {
		return ""
	}
	return page.T(wsKeyHeadTokensNote, k.TopPercent, familyLabel(k.TopFamily))
}

func limitLines(page web.Page, limits application.Limits) []string {
	var lines []string
	if limit := limits.FiveHour; limit != nil {
		lines = append(lines, page.T(wsKeyHeadLimit, page.T(wsKeyLimit5), limit.Percent))
	}
	if limit := limits.SevenDay; limit != nil {
		lines = append(lines, page.T(wsKeyHeadLimit, page.T(wsKeyLimit7), limit.Percent))
	}
	return lines
}
