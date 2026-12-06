package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

var familyOrder = []string{
	agentsdomain.FamilyOpus,
	agentsdomain.FamilySonnet,
	agentsdomain.FamilyHaiku,
	agentsdomain.FamilyOther,
}

type priceTable map[string]float64

func (p priceTable) cost(family string, tokens int64) float64 {
	return domain.CostUSD(tokens, p[family])
}

func agentCost(agent agentsapp.Summary, prices priceTable) float64 {
	var cost float64
	for _, family := range familyOrder {
		cost += prices.cost(family, agent.TokensByFamily[family].Total())
	}
	return cost
}

func tokensPerFamily(agents []agentsapp.Summary) map[string]int64 {
	totals := make(map[string]int64, len(familyOrder))
	for _, agent := range agents {
		for family, usage := range agent.TokensByFamily {
			totals[family] += usage.Total()
		}
	}
	return totals
}

func agentsPerFamily(agents []agentsapp.Summary) map[string]int {
	counts := make(map[string]int, len(familyOrder))
	for _, agent := range agents {
		for family, usage := range agent.TokensByFamily {
			if usage.Total() > 0 {
				counts[family]++
			}
		}
	}
	return counts
}

func buildModels(agents []agentsapp.Summary, prices priceTable) ([]ModelUsage, int64, float64) {
	totals := tokensPerFamily(agents)
	counts := agentsPerFamily(agents)
	total := sumFamilies(totals)
	models := make([]ModelUsage, 0, len(familyOrder))
	var totalCost float64
	for _, family := range familyOrder {
		tokens := totals[family]
		if family == agentsdomain.FamilyOther && tokens == 0 {
			continue
		}
		cost := prices.cost(family, tokens)
		models = append(models, ModelUsage{
			Family:  family,
			Tokens:  tokens,
			Agents:  counts[family],
			Percent: domain.Percent(tokens, total),
			Cost:    cost,
		})
		totalCost += cost
	}
	return models, total, totalCost
}

func sumFamilies(totals map[string]int64) int64 {
	var total int64
	for _, family := range familyOrder {
		total += totals[family]
	}
	return total
}
