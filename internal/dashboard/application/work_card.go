package application

import (
	"cmp"
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

type cardMetrics struct {
	tokens   int64
	cost     float64
	duration time.Duration
	partial  bool
}

func buildClaudeCard(group workGroup, status BranchStatus, items []qgatedomain.WorkItem, prices priceTable) WorkCard {
	ticket := domain.TicketKey(group.Branch)
	metrics := metricsOf(group.Agents, prices)
	return WorkCard{
		Key:        firstNonEmpty(ticket, group.Branch, group.Project),
		Project:    group.Project,
		Source:     SourceClaudeCode,
		Title:      firstNonEmpty(group.Branch, group.Project),
		Branch:     group.Branch,
		Running:    true,
		Stages:     stagesFor(ticket, status, items),
		Place:      placeOf(status),
		Path:       pathOf(status, group.Cwd),
		PRNumber:   status.PRNumber,
		Tokens:     metrics.tokens,
		Cost:       metrics.cost,
		AgentCount: len(group.Agents),
		Duration:   metrics.duration,
		Partial:    metrics.partial,
		Segments:   segmentsOf(group.Agents, metrics.tokens, prices),
		Roles:      rolesOf(group.Agents, prices),
	}
}

func metricsOf(agents []agentsapp.Summary, prices priceTable) cardMetrics {
	var metrics cardMetrics
	for _, agent := range agents {
		metrics.tokens += agent.Tokens.Total()
		metrics.cost += agentCost(agent, prices)
		metrics.duration = max(metrics.duration, agent.Duration)
		metrics.partial = metrics.partial || agent.Partial
	}
	return metrics
}

func segmentsOf(agents []agentsapp.Summary, cardTokens int64, prices priceTable) []Segment {
	totals := tokensPerFamily(agents)
	segments := make([]Segment, 0, len(familyOrder))
	for _, family := range familyOrder {
		tokens := totals[family]
		if tokens == 0 {
			continue
		}
		segments = append(segments, Segment{
			Family:  family,
			Tokens:  tokens,
			Percent: domain.Percent(tokens, cardTokens),
			Cost:    prices.cost(family, tokens),
		})
	}
	return segments
}

func rolesOf(agents []agentsapp.Summary, prices priceTable) []Role {
	roles := make([]Role, 0, len(agents))
	for _, agent := range agents {
		roles = append(roles, roleOf(agent, prices))
	}
	slices.SortStableFunc(roles, compareRoles)
	return roles
}

func roleOf(agent agentsapp.Summary, prices priceTable) Role {
	return Role{
		Team:      agent.Team,
		Family:    agent.ModelFamily,
		Model:     agent.Model,
		AgentType: agent.AgentType,
		Tokens:    agent.Tokens.Total(),
		Cost:      agentCost(agent, prices),
		Duration:  agent.Duration,
		Partial:   agent.Partial,
	}
}

func compareRoles(a, b Role) int {
	leadA, leadB := a.Team == agentsdomain.TeamLead, b.Team == agentsdomain.TeamLead
	if leadA != leadB {
		if leadA {
			return -1
		}
		return 1
	}
	if byTeam := strings.Compare(a.Team, b.Team); byTeam != 0 {
		return byTeam
	}
	return cmp.Compare(b.Duration, a.Duration)
}

func placeOf(status BranchStatus) string {
	if status.Worktree {
		return placeWorktree
	}
	return placeDirectory
}

func pathOf(status BranchStatus, cwd string) string {
	if status.Worktree {
		return status.WorktreePath
	}
	return cwd
}
