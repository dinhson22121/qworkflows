package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type HistoryModelShare struct {
	Model    string
	Family   string
	Tokens   int64
	Percent  int
	Cost     float64
	Unpriced bool
}

type modelAgg struct {
	model    string
	family   string
	tokens   int64
	cost     float64
	unpriced bool
}

func (b BuildHistory) describeModels(selected *HistorySelection, all []agentsapp.Summary) {
	if selected == nil {
		return
	}
	byID := agentsByID(all)
	if !selected.IsGroup {
		selected.Agent.ModelBreakdown = buildHistoryModelBreakdown([]agentsapp.Summary{byID[selected.Agent.ID]}, b.Prices)
		return
	}
	agents := slices.Clone(selected.Group.Agents)
	members := make([]agentsapp.Summary, len(agents))
	for i := range agents {
		members[i] = byID[agents[i].ID]
		agents[i].ModelBreakdown = buildHistoryModelBreakdown(members[i:i+1], b.Prices)
	}
	selected.Group.Agents = agents
	selected.Group.ModelBreakdown = buildHistoryModelBreakdown(members, b.Prices)
}

func buildHistoryModelBreakdown(agents []agentsapp.Summary, prices domain.PriceList) []HistoryModelShare {
	byModel := make(map[string]*modelAgg)
	for _, a := range agents {
		accumulateAgentModels(byModel, a, prices)
	}
	list := make([]*modelAgg, 0, len(byModel))
	for _, agg := range byModel {
		if agg.tokens > 0 {
			list = append(list, agg)
		}
	}
	slices.SortStableFunc(list, func(a, b *modelAgg) int {
		if a.tokens != b.tokens {
			if a.tokens > b.tokens {
				return -1
			}
			return 1
		}
		return strings.Compare(a.model, b.model)
	})
	parts := make([]int64, len(list))
	for i, agg := range list {
		parts[i] = agg.tokens
	}
	percents := domain.LargestRemainderPercents(parts)
	out := make([]HistoryModelShare, len(list))
	for i, agg := range list {
		out[i] = HistoryModelShare{
			Model:    agg.model,
			Family:   agg.family,
			Tokens:   agg.tokens,
			Percent:  percents[i],
			Cost:     agg.cost,
			Unpriced: agg.unpriced,
		}
	}
	return out
}

func accumulateAgentModels(byModel map[string]*modelAgg, a agentsapp.Summary, prices domain.PriceList) {
	if len(a.Usage) > 0 {
		for rate, usage := range a.Usage {
			tok := usage.Total()
			if tok <= 0 {
				continue
			}
			modelName := usageModelName(rate.Model, a.Model)
			agg := getModelAgg(byModel, modelName, a.ModelFamily)
			agg.tokens += tok
			agg.cost += usageCost(rate, usage, prices)
			if modelName != "" && !prices.Has(modelName) {
				agg.unpriced = true
			}
		}
		return
	}
	tok := a.Tokens.Total()
	if tok <= 0 {
		return
	}
	modelName := strings.TrimSpace(a.Model)
	agg := getModelAgg(byModel, modelName, a.ModelFamily)
	agg.tokens += tok
	agg.cost += agentCost(a, prices)
	if modelName != "" && !prices.Has(modelName) {
		agg.unpriced = true
	}
}

func usageModelName(rateModel, agentModel string) string {
	return firstNonEmpty(strings.TrimSpace(rateModel), strings.TrimSpace(agentModel))
}

func getModelAgg(byModel map[string]*modelAgg, modelName, fallbackFamily string) *modelAgg {
	agg, ok := byModel[modelName]
	if ok {
		return agg
	}
	fam := agentsapp.ModelFamily(modelName)
	if fam == agentsapp.FamilyOther && fallbackFamily != "" {
		fam = fallbackFamily
	}
	agg = &modelAgg{model: modelName, family: fam}
	byModel[modelName] = agg
	return agg
}

func sumWorkingDuration(agents []agentsapp.Summary) time.Duration {
	var total time.Duration
	for _, a := range agents {
		if a.Duration > 0 {
			total += a.Duration
		}
	}
	return total
}

func historyRepresentativeCwd(agents []agentsapp.Summary) string {
	for _, a := range agents {
		if a.Kind == agentsapp.KindLead && a.Cwd != "" {
			return a.Cwd
		}
	}
	for _, a := range agents {
		if a.Cwd != "" {
			return a.Cwd
		}
	}
	return ""
}
