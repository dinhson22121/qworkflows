package application

import (
	"math"
	"slices"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBuildUsageRangesRespectHistoryDays(t *testing.T) {
	now := time.Date(2026, 4, 15, 14, 0, 0, 0, time.UTC)
	rep := BuildUsage{Agents: fakeAgents{}, Prices: domain.APIListPrices(), HistoryDays: 90}.Execute(UsageQuery{Days: 90}, now)
	if rep.Days != 7 || !slices.Equal(rep.AvailableRanges, []int{7, 30}) || len(rep.Daily) != 7 {
		t.Fatalf("days=%d available=%v daily=%d, want 7 of [7 30]", rep.Days, rep.AvailableRanges, len(rep.Daily))
	}
	short := BuildUsage{Agents: fakeAgents{}, Prices: domain.APIListPrices(), HistoryDays: 3}.Execute(UsageQuery{Days: 7}, now)
	if short.Days != 3 || !slices.Equal(short.AvailableRanges, []int{3}) {
		t.Fatalf("days=%d available=%v, want only the 3 kept days", short.Days, short.AvailableRanges)
	}
}

func TestBuildUsageSumsDailyToTotalAcrossMidnightAndDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, loc)
	rateOpus := agentsapp.UsageRate{Model: "claude-opus-4-6"}
	rateSonnet := agentsapp.UsageRate{Model: "claude-sonnet-4-6"}
	agents := []agentsapp.Summary{
		{
			ID:          "a1",
			Kind:        agentsapp.KindLead,
			Project:     "alpha",
			Model:       "claude-opus-4-6",
			ModelFamily: agentsapp.FamilyOpus,
			UsageByDay: map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{
				"2026-03-07": {rateOpus: {Input: 1000, Output: 500}},
				"2026-03-08": {rateOpus: {Input: 2000, Output: 1000}, rateSonnet: {Input: 500}},
				"2026-03-01": {rateOpus: {Input: 99999}},
			},
		},
	}

	rep := BuildUsage{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 30}.Execute(UsageQuery{Days: 7}, now)

	var sumTokens int64
	var sumCost float64
	for _, d := range rep.Daily {
		sumTokens += d.Tokens
		sumCost += d.Cost
	}
	if sumTokens != rep.Total.Tokens || rep.Total.Tokens != 5000 {
		t.Fatalf("sumTokens=%d Total.Tokens=%d, want 5000", sumTokens, rep.Total.Tokens)
	}
	if math.Abs(sumCost-rep.Total.Cost) > 1e-9 || rep.Total.Cost <= 0 {
		t.Fatalf("sumCost=%v TotalCost=%v", sumCost, rep.Total.Cost)
	}
	if rep.Agents != 1 {
		t.Fatalf("Agents=%d, want 1", rep.Agents)
	}
}

func TestBuildUsageNamesModelsWithoutAPrice(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	today, old := now.Format(agentsapp.LocalDayLayout), now.AddDate(0, 0, -20).Format(agentsapp.LocalDayLayout)
	used := agentsapp.TokenUsage{Input: 1000}
	agents := []agentsapp.Summary{{ID: "a", UsageByDay: map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{
		today: {{Model: "claude-opus-5-6"}: used, {Model: "claude-new-9"}: used, {Model: ""}: used, {Model: "claude-idle-9"}: {}},
		old:   {{Model: "claude-old-9"}: used},
	}}}

	rep := BuildUsage{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 30}.Execute(UsageQuery{Days: 7}, now)

	if !slices.Equal(rep.UnpricedModels, []string{"claude-new-9"}) {
		t.Errorf("unpriced = %v, want only claude-new-9", rep.UnpricedModels)
	}
}
