package api

import (
	"fmt"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type kpiView struct {
	Label      string
	Value      string
	ValueTitle string
	Note       string
}

func kpiViews(page web.Page, k application.KPIs, rng application.Range) []kpiView {
	return []kpiView{
		{
			Label: page.T(keyKPIRunning),
			Value: page.Num(int64(k.RunningAgents)),
			Note:  page.T(keyKPIRunningNote, page.Count(k.Leads, keyCountLeadOne, keyCountLeadOther), page.Count(k.Subagents, keyCountSubOne, keyCountSubOther)),
		},
		{
			Label: page.T(keyKPITeams),
			Value: fmt.Sprintf("%d / %d", k.StaffedTeams, k.TotalTeams),
			Note:  teamsNote(page, k.EmptyTeams),
		},
		{
			Label:      page.T(kpiTokensKey(rng)),
			Value:      page.Compact(k.Tokens),
			ValueTitle: page.Num(k.Tokens),
			Note:       page.T(keyKPITokensTop, familyLabel(k.TopFamily), k.TopFamilyPercent),
		},
		{
			Label: page.T(keyKPISessions),
			Value: page.Num(int64(k.Sessions)),
			Note:  page.Count(k.Projects, keyCountProjOne, keyCountProjOther),
		},
	}
}

func kpiTokensKey(rng application.Range) string {
	switch rng {
	case application.RangeToday:
		return keyKPITokensToday
	case application.RangeWeek:
		return keyKPITokensWeek
	default:
		return keyKPITokens
	}
}

func teamsNote(page web.Page, empty []string) string {
	if len(empty) == 0 {
		return page.T(keyKPITeamsFull)
	}
	names := make([]string, 0, len(empty))
	for _, team := range empty {
		names = append(names, teamLabel(page, team))
	}
	return page.T(keyKPITeamsEmpty, strings.Join(names, listSeparator))
}
