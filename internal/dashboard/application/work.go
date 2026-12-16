package application

import (
	"context"
	"slices"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type workGroup struct {
	Sandbox      string
	Project      string
	Branch       string
	Cwd          string
	Agents       []agentsapp.Summary
	LastActivity time.Time
}

func claudeWorkCards(ctx context.Context, branches BranchInspector, prices domain.PriceList, all []agentsapp.Summary) []WorkCard {
	groups := activeGroups(all)
	slices.SortStableFunc(groups, func(a, b workGroup) int {
		return b.LastActivity.Compare(a.LastActivity)
	})
	cards := make([]WorkCard, 0, len(groups))
	for index, group := range groups {
		status := inspectGroup(ctx, branches, group, index)
		cards = append(cards, buildClaudeCard(group, status, prices))
	}
	return cards
}

func inspectGroup(ctx context.Context, branches BranchInspector, group workGroup, index int) BranchStatus {
	if index >= maxInspectedCards || group.Sandbox != "" {
		return BranchStatus{}
	}
	return branches.Inspect(ctx, group.Cwd, group.Branch)
}

func activeGroups(all []agentsapp.Summary) []workGroup {
	active := make([]workGroup, 0)
	for _, group := range groupByKey(all) {
		if slices.ContainsFunc(group.Agents, isRunning) {
			active = append(active, group)
		}
	}
	return active
}

func groupByKey(all []agentsapp.Summary) []workGroup {
	branchByID := branchesByID(all)
	indexByKey := make(map[string]int)
	groups := make([]workGroup, 0)
	for _, agent := range all {
		branch := effectiveBranch(agent, branchByID)
		key := groupKey(agent.Sandbox, agent.Project, branch)
		index, seen := indexByKey[key]
		if !seen {
			index = len(groups)
			indexByKey[key] = index
			groups = append(groups, workGroup{Sandbox: agent.Sandbox, Project: agent.Project, Branch: branch})
		}
		groups[index].Agents = append(groups[index].Agents, agent)
	}
	for index, group := range groups {
		groups[index] = summarizeGroup(group)
	}
	return groups
}

func branchesByID(all []agentsapp.Summary) map[string]string {
	branches := make(map[string]string, len(all))
	for _, agent := range all {
		branches[agent.ID] = agent.Branch
	}
	return branches
}

func effectiveBranch(agent agentsapp.Summary, branchByID map[string]string) string {
	if agent.Branch != "" {
		return agent.Branch
	}
	return branchByID[agent.ParentID]
}

func groupKey(sandbox, project, branch string) string {
	return sandbox + groupKeySeparator + project + groupKeySeparator + firstNonEmpty(domain.TicketKey(branch), branch)
}

func summarizeGroup(group workGroup) workGroup {
	group.Cwd = representativeCwd(group.Agents)
	group.LastActivity = latestActivity(group.Agents)
	return group
}

func representativeCwd(agents []agentsapp.Summary) string {
	for _, agent := range agents {
		if agent.Kind == agentsapp.KindLead {
			return agent.Cwd
		}
	}
	if len(agents) == 0 {
		return ""
	}
	return agents[0].Cwd
}

func latestActivity(agents []agentsapp.Summary) time.Time {
	var latest time.Time
	for _, agent := range agents {
		if agent.LastActivity.After(latest) {
			latest = agent.LastActivity
		}
	}
	return latest
}
