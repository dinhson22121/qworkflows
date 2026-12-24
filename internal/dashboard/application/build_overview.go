package application

import (
	"sort"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	maxFloorDesks     = 6
	studioDeskCount   = 2
	minFullRowProject = 3
	maxRecentProjects = 6
	zoneLeadStudio    = "studio"
	zoneSubagentBay   = "bay"
)

type BuildOverview struct {
	Agents  AgentLister
	Prices  domain.PriceList
	Sources SourceInspector
}

func (b BuildOverview) Execute(now time.Time) Overview {
	all := b.Agents.Execute(now)
	running := filterAgents(all, isRunning)
	leads, subs, waitingIDs := countRunningKinds(running)
	desks, overflow := assignFloorDesks(running)
	return Overview{
		RunningCount:    len(running),
		LeadCount:       leads,
		SubagentCount:   subs,
		WaitingAgentIDs: waitingIDs,
		UnpricedModels:  findUnpricedModels(all, b.Prices),
		Desks:           desks,
		OverflowAgents:  overflow,
		Sources:         buildSourceStatuses(b.Sources, all),
		Companion:       buildCompanion(running, all, now),
		Projects:        buildRecentProjects(all),
	}
}

func countRunningKinds(running []agentsapp.Summary) (leads, subs int, waitingIDs []string) {
	for _, agent := range running {
		if agent.Kind == agentsapp.KindLead {
			leads++
		} else {
			subs++
		}
		if agent.Activity.Kind == agentsapp.ActivityWaiting {
			waitingIDs = append(waitingIDs, agent.ID)
		}
	}
	return leads, subs, waitingIDs
}

func findUnpricedModels(all []agentsapp.Summary, prices domain.PriceList) []string {
	seen := make(map[string]struct{})
	for _, agent := range all {
		model := strings.TrimSpace(agent.Model)
		if model == "" || prices.Has(model) {
			continue
		}
		seen[model] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for model := range seen {
		out = append(out, model)
	}
	sort.Strings(out)
	return out
}

func assignFloorDesks(running []agentsapp.Summary) ([]FloorDesk, int) {
	var leads, subs []agentsapp.Summary
	for _, agent := range running {
		if agent.Kind == agentsapp.KindLead {
			leads = append(leads, agent)
		} else {
			subs = append(subs, agent)
		}
	}
	slots := make([]*agentsapp.Summary, maxFloorDesks)
	var extra []agentsapp.Summary
	for i := range leads {
		if i < studioDeskCount {
			slots[i] = &leads[i]
		} else {
			extra = append(extra, leads[i])
		}
	}
	for i := range subs {
		if idx := studioDeskCount + i; idx < maxFloorDesks {
			slots[idx] = &subs[i]
		} else {
			extra = append(extra, subs[i])
		}
	}
	for i := range extra {
		for s := range slots {
			if slots[s] == nil {
				slots[s] = &extra[i]
				break
			}
		}
	}
	desks := make([]FloorDesk, 0, min(len(running), maxFloorDesks))
	for slot, agent := range slots {
		if agent == nil {
			continue
		}
		zone := zoneSubagentBay
		if slot < studioDeskCount {
			zone = zoneLeadStudio
		}
		desks = append(desks, FloorDesk{
			Slot:     slot,
			Zone:     zone,
			ID:       agent.ID,
			Type:     agentType(*agent),
			IsLead:   agent.Kind == agentsapp.KindLead,
			Family:   agent.ModelFamily,
			Model:    agent.Model,
			Activity: agent.Activity,
		})
	}
	return desks, max(len(running)-maxFloorDesks, 0)
}

func buildSourceStatuses(inspector SourceInspector, all []agentsapp.Summary) []DataSource {
	if inspector == nil {
		return []DataSource{}
	}
	sources := inspector.Sources()
	if len(sources) == 0 {
		return []DataSource{}
	}
	latest := latestActivityBySource(all)
	out := make([]DataSource, len(sources))
	for i, src := range sources {
		src.LastActivity = latest[sourceKey(src.Kind, src.Name)]
		out[i] = src
	}
	return out
}

func latestActivityBySource(all []agentsapp.Summary) map[string]time.Time {
	latest := make(map[string]time.Time)
	for _, agent := range all {
		key := agentSourceKey(agent)
		if agent.LastActivity.After(latest[key]) {
			latest[key] = agent.LastActivity
		}
	}
	return latest
}

func agentSourceKey(agent agentsapp.Summary) string {
	if agent.Tool == agentsapp.ToolAgy {
		return sourceKey(SourceKindAgy, "")
	}
	if strings.TrimSpace(agent.Sandbox) != "" {
		return sourceKey(SourceKindSandbox, agent.Sandbox)
	}
	return sourceKey(SourceKindClaude, "")
}

func sourceKey(kind, name string) string {
	if kind == SourceKindSandbox {
		return kind + ":" + name
	}
	return kind
}

func buildRecentProjects(all []agentsapp.Summary) []RecentProject {
	type acc struct {
		lastActivity time.Time
		leadID       string
		leadAt       time.Time
		anyID        string
		anyAt        time.Time
	}
	byProject := make(map[string]*acc)
	for _, agent := range all {
		name := strings.TrimSpace(agent.Project)
		if name == "" {
			continue
		}
		entry, ok := byProject[name]
		if !ok {
			entry = &acc{}
			byProject[name] = entry
		}
		if agent.LastActivity.After(entry.lastActivity) {
			entry.lastActivity = agent.LastActivity
		}
		if agent.Kind == agentsapp.KindLead && (entry.leadID == "" || agent.LastActivity.After(entry.leadAt)) {
			entry.leadID = agent.ID
			entry.leadAt = agent.LastActivity
		}
		if entry.anyID == "" || agent.LastActivity.After(entry.anyAt) {
			entry.anyID = agent.ID
			entry.anyAt = agent.LastActivity
		}
	}
	projects := make([]RecentProject, 0, len(byProject))
	for name, entry := range byProject {
		latestID := entry.leadID
		if latestID == "" {
			latestID = entry.anyID
		}
		projects = append(projects, RecentProject{
			Name:         name,
			LastActivity: entry.lastActivity,
			LatestLeadID: latestID,
		})
	}
	sort.Slice(projects, func(i, j int) bool {
		if !projects[i].LastActivity.Equal(projects[j].LastActivity) {
			return projects[i].LastActivity.After(projects[j].LastActivity)
		}
		return projects[i].Name < projects[j].Name
	})
	if len(projects) >= maxRecentProjects {
		projects = projects[:maxRecentProjects]
	} else if len(projects) > minFullRowProject {
		projects = projects[:minFullRowProject]
	}
	return projects
}
