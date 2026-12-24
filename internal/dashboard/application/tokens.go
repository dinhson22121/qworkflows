package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

var familyOrder = []string{
	agentsapp.FamilyOpus,
	agentsapp.FamilySonnet,
	agentsapp.FamilyHaiku,
	agentsapp.FamilyFable,
	agentsapp.FamilyMythos,
	agentsapp.FamilyGemini,
	agentsapp.FamilyOther,
}

func isOptionalFamily(family string) bool {
	return family == agentsapp.FamilyFable || family == agentsapp.FamilyMythos || family == agentsapp.FamilyGemini || family == agentsapp.FamilyOther
}

func usageCost(rate agentsapp.UsageRate, usage agentsapp.TokenUsage, prices domain.PriceList) float64 {
	tokens := domain.BillableTokens{
		Input:        usage.Input,
		Output:       usage.Output,
		CacheRead:    usage.CacheRead,
		CacheWrite5m: max(usage.CacheCreation-usage.CacheCreation1h, 0),
		CacheWrite1h: usage.CacheCreation1h,
	}
	return prices.Find(rate.Model).CostUSD(tokens, rate.LongPrompt, rate.Fast)
}

func agentCost(agent agentsapp.Summary, prices domain.PriceList) float64 {
	var cost float64
	for rate, usage := range agent.Usage {
		cost += usageCost(rate, usage, prices)
	}
	return cost
}

type familyTotals struct {
	tokens int64
	cost   float64
	agents int
}

func totalsPerFamily(agents []agentsapp.Summary, prices domain.PriceList) map[string]familyTotals {
	totals := make(map[string]familyTotals, len(familyOrder))
	for _, agent := range agents {
		for family, own := range agentTotals(agent, prices) {
			total := totals[family]
			total.tokens += own.tokens
			total.cost += own.cost
			if own.tokens > 0 {
				total.agents++
			}
			totals[family] = total
		}
	}
	return totals
}

func agentTotals(agent agentsapp.Summary, prices domain.PriceList) map[string]familyTotals {
	totals := make(map[string]familyTotals, len(familyOrder))
	for rate, usage := range agent.Usage {
		family := agentsapp.ModelFamily(rate.Model)
		total := totals[family]
		total.tokens += usage.Total()
		total.cost += usageCost(rate, usage, prices)
		totals[family] = total
	}
	return totals
}

func buildModels(agents []agentsapp.Summary, prices domain.PriceList) ([]ModelUsage, int64, float64) {
	totals := totalsPerFamily(agents, prices)
	var totalTokens int64
	var totalCost float64
	for _, total := range totals {
		totalTokens += total.tokens
		totalCost += total.cost
	}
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
	return models, totalTokens, totalCost
}
