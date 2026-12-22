package application

import (
	"maps"
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	defaultUsageDays    = 7
	maxTopUsageProjects = 10
	maxTopUsageAgents   = 10
)

var allowedUsageRanges = []int{7, 30, 90}

type UsageDay struct {
	Date    time.Time
	Tokens  int64
	Cost    float64
	Percent int
}

type UsageProject struct {
	Name    string
	IsOther bool
	Agents  int
	Tokens  int64
	Cost    float64
}

type UsageAgent struct {
	ID      string
	Type    string
	Team    string
	Family  string
	Model   string
	Project string
	Tokens  int64
	Cost    float64
}

type UsageReport struct {
	Days            int
	AvailableRanges []int
	TotalTokens     int64
	TotalCost       float64
	TotalAgents     int
	AvgTokensPerDay int64
	AvgCostPerDay   float64
	Daily           []UsageDay
	Models          []ModelUsage
	Projects        []UsageProject
	TopAgents       []UsageAgent
	UnpricedModels  []string
}

type BuildUsage struct {
	Agents      AgentLister
	Prices      domain.PriceList
	HistoryDays int
}

func (b BuildUsage) Execute(requestedDays int, now time.Time) UsageReport {
	available := availableUsageRanges(b.HistoryDays)
	days := normalizeUsageDays(requestedDays, available)
	daily, dayIndex := emptyUsageDays(days, now)

	all := b.Agents.Execute(now)
	familyTotalsMap := map[string]familyTotals{}
	projectTotals := map[string]*projectAccum{}
	topAgents := make([]UsageAgent, 0)
	activeAgents := 0

	for _, agent := range all {
		agentTokens, agentCostTotal, agentFamilies := accumulateAgentUsage(agent, dayIndex, daily, b.Prices)
		if agentTokens == 0 && agentCostTotal == 0 {
			continue
		}
		activeAgents++
		mergeFamilyTotals(familyTotalsMap, agentFamilies)
		mergeProjectUsage(projectTotals, agent.Project, agentTokens, agentCostTotal)
		topAgents = append(topAgents, UsageAgent{
			ID:      agent.ID,
			Type:    agentType(agent),
			Team:    agent.Team,
			Family:  agent.ModelFamily,
			Model:   agent.Model,
			Project: agent.Project,
			Tokens:  agentTokens,
			Cost:    agentCostTotal,
		})
	}

	totalTokens, totalCost := finishUsageDays(daily)
	return UsageReport{
		Days:            days,
		AvailableRanges: available,
		TotalTokens:     totalTokens,
		TotalCost:       totalCost,
		TotalAgents:     activeAgents,
		AvgTokensPerDay: totalTokens / int64(days),
		AvgCostPerDay:   totalCost / float64(days),
		Daily:           daily,
		Models:          buildUsageModels(familyTotalsMap, totalTokens),
		Projects:        buildUsageProjects(projectTotals),
		TopAgents:       sortAndCapUsageAgents(topAgents),
		UnpricedModels:  unpricedModels(all, dayIndex, b.Prices),
	}
}

func finishUsageDays(daily []UsageDay) (int64, float64) {
	var totalTokens, maxDayTokens int64
	var totalCost float64
	for _, d := range daily {
		totalTokens += d.Tokens
		totalCost += d.Cost
		maxDayTokens = max(maxDayTokens, d.Tokens)
	}
	for i := range daily {
		daily[i].Percent = domain.Percent(daily[i].Tokens, maxDayTokens)
	}
	return totalTokens, totalCost
}

func unpricedModels(agents []agentsapp.Summary, dayIndex map[string]int, prices domain.PriceList) []string {
	missing := map[string]struct{}{}
	for _, agent := range agents {
		for day, byRate := range agent.UsageByDay {
			if _, inWindow := dayIndex[day]; !inWindow {
				continue
			}
			for rate, usage := range byRate {
				if rate.Model != "" && usage.Total() > 0 && !prices.Has(rate.Model) {
					missing[rate.Model] = struct{}{}
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(missing))
}

type projectAccum struct {
	agents int
	tokens int64
	cost   float64
}

func availableUsageRanges(historyDays int) []int {
	if historyDays <= 0 {
		historyDays = defaultUsageDays
	}
	ranges := make([]int, 0, len(allowedUsageRanges))
	for _, r := range allowedUsageRanges {
		if r <= historyDays {
			ranges = append(ranges, r)
		}
	}
	if len(ranges) == 0 {
		return []int{historyDays}
	}
	return ranges
}

func normalizeUsageDays(requested int, available []int) int {
	if slices.Contains(available, requested) {
		return requested
	}
	return available[0]
}

func emptyUsageDays(days int, now time.Time) ([]UsageDay, map[string]int) {
	loc := now.Location()
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, loc)
	daily := make([]UsageDay, days)
	index := make(map[string]int, days)
	for i := 0; i < days; i++ {
		date := today.AddDate(0, 0, -(days - 1 - i))
		key := date.Format(agentsapp.LocalDayLayout)
		daily[i] = UsageDay{Date: date}
		index[key] = i
	}
	return daily, index
}

func accumulateAgentUsage(
	agent agentsapp.Summary,
	dayIndex map[string]int,
	daily []UsageDay,
	prices domain.PriceList,
) (int64, float64, map[string]familyTotals) {
	var totalTokens int64
	var totalCost float64
	families := map[string]familyTotals{}
	for dayKey, byRate := range agent.UsageByDay {
		idx, inWindow := dayIndex[dayKey]
		if !inWindow {
			continue
		}
		for rate, usage := range byRate {
			tokens := usage.Total()
			cost := usageCost(rate, usage, prices)
			daily[idx].Tokens += tokens
			daily[idx].Cost += cost
			totalTokens += tokens
			totalCost += cost
			fam := agentsapp.ModelFamily(rate.Model)
			ft := families[fam]
			ft.tokens += tokens
			ft.cost += cost
			families[fam] = ft
		}
	}
	return totalTokens, totalCost, families
}

func mergeFamilyTotals(dst, src map[string]familyTotals) {
	for fam, own := range src {
		total := dst[fam]
		total.tokens += own.tokens
		total.cost += own.cost
		if own.tokens > 0 {
			total.agents++
		}
		dst[fam] = total
	}
}

func mergeProjectUsage(dst map[string]*projectAccum, project string, tokens int64, cost float64) {
	name := strings.TrimSpace(project)
	acc := dst[name]
	if acc == nil {
		acc = &projectAccum{}
		dst[name] = acc
	}
	acc.agents++
	acc.tokens += tokens
	acc.cost += cost
}

func buildUsageModels(totals map[string]familyTotals, totalTokens int64) []ModelUsage {
	models := make([]ModelUsage, 0, len(familyOrder))
	for _, family := range familyOrder {
		total := totals[family]
		if isOptionalFamily(family) && total.tokens == 0 {
			continue
		}
		models = append(models, ModelUsage{
			Family:  family,
			Tokens:  total.tokens,
			Agents:  total.agents,
			Percent: domain.Percent(total.tokens, totalTokens),
			Cost:    total.cost,
		})
	}
	return models
}

func buildUsageProjects(totals map[string]*projectAccum) []UsageProject {
	rows := make([]UsageProject, 0, len(totals))
	other := UsageProject{IsOther: true}
	for name, acc := range totals {
		if name == "" {
			other = other.plus(UsageProject{Agents: acc.agents, Tokens: acc.tokens, Cost: acc.cost})
			continue
		}
		rows = append(rows, UsageProject{
			Name:   name,
			Agents: acc.agents,
			Tokens: acc.tokens,
			Cost:   acc.cost,
		})
	}
	slices.SortStableFunc(rows, func(a, b UsageProject) int {
		if a.Cost != b.Cost {
			if a.Cost > b.Cost {
				return -1
			}
			return 1
		}
		if a.Tokens != b.Tokens {
			if a.Tokens > b.Tokens {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	top := rows[:min(len(rows), maxTopUsageProjects)]
	for _, rest := range rows[len(top):] {
		other = other.plus(rest)
	}
	if other.Agents == 0 {
		return top
	}
	return append(top, other)
}

func (p UsageProject) plus(more UsageProject) UsageProject {
	p.Agents += more.Agents
	p.Tokens += more.Tokens
	p.Cost += more.Cost
	return p
}

func sortAndCapUsageAgents(agents []UsageAgent) []UsageAgent {
	slices.SortStableFunc(agents, func(a, b UsageAgent) int {
		if a.Cost != b.Cost {
			if a.Cost > b.Cost {
				return -1
			}
			return 1
		}
		if a.Tokens != b.Tokens {
			if a.Tokens > b.Tokens {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	if len(agents) > maxTopUsageAgents {
		return agents[:maxTopUsageAgents]
	}
	return agents
}
