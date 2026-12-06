package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func buildKPIs(overview Overview, running []agentsapp.Summary, inProgress []qgatedomain.WorkItem) KPIs {
	leads, subagents := countKinds(running)
	staffed, total, empty := teamCoverage(overview.Rooms)
	family, percent := dominantFamily(overview.Models)
	return KPIs{
		RunningAgents:    len(running) + len(inProgress),
		Leads:            leads,
		Subagents:        subagents,
		QgateRuns:        len(inProgress),
		StaffedTeams:     staffed,
		TotalTeams:       total,
		EmptyTeams:       empty,
		Tokens:           overview.TotalTokens,
		TopFamily:        family,
		TopFamilyPercent: percent,
		Sessions:         leads,
		Projects:         countDistinctProjects(running),
	}
}

func countKinds(agents []agentsapp.Summary) (leads, subagents int) {
	for _, agent := range agents {
		switch agent.Kind {
		case string(agentsdomain.KindLead):
			leads++
		case string(agentsdomain.KindSubagent):
			subagents++
		}
	}
	return leads, subagents
}

func teamCoverage(rooms []Room) (staffed, total int, empty []string) {
	empty = []string{}
	for _, room := range rooms {
		if room.Team == agentsdomain.TeamOther {
			continue
		}
		total++
		if room.Count > 0 {
			staffed++
		} else {
			empty = append(empty, room.Team)
		}
	}
	return staffed, total, empty
}

func dominantFamily(models []ModelUsage) (string, int) {
	var top ModelUsage
	for _, model := range models {
		if model.Tokens > top.Tokens {
			top = model
		}
	}
	return top.Family, top.Percent
}

func countDistinctProjects(agents []agentsapp.Summary) int {
	projects := make(map[string]struct{}, len(agents))
	for _, agent := range agents {
		projects[agent.Project] = struct{}{}
	}
	return len(projects)
}
