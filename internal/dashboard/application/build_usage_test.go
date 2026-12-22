package application

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBuildUsageRangesRespectHistoryDays(t *testing.T) {
	now := time.Date(2026, 4, 15, 14, 0, 0, 0, time.UTC)
	uc30 := BuildUsage{Agents: fakeAgents{}, Prices: domain.APIListPrices(), HistoryDays: 30}
	rep := uc30.Execute(90, now)
	if rep.Days != 7 || !slices.Equal(rep.AvailableRanges, []int{7, 30}) {
		t.Fatalf("days=%d available=%v, want 7 and [7 30]", rep.Days, rep.AvailableRanges)
	}
	if len(rep.Daily) != 7 {
		t.Fatalf("len(Daily)=%d, want 7", len(rep.Daily))
	}

	uc90 := BuildUsage{Agents: fakeAgents{}, Prices: domain.APIListPrices(), HistoryDays: 90}
	rep90 := uc90.Execute(90, now)
	if rep90.Days != 90 || !slices.Equal(rep90.AvailableRanges, []int{7, 30, 90}) {
		t.Fatalf("days=%d available=%v, want 90 and [7 30 90]", rep90.Days, rep90.AvailableRanges)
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
			Team:        agentsapp.TeamLead,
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

	rep := BuildUsage{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 30}.Execute(7, now)

	var sumTokens int64
	var sumCost float64
	for _, d := range rep.Daily {
		sumTokens += d.Tokens
		sumCost += d.Cost
	}
	if sumTokens != rep.TotalTokens || rep.TotalTokens != 5000 {
		t.Fatalf("sumTokens=%d TotalTokens=%d, want 5000", sumTokens, rep.TotalTokens)
	}
	if math.Abs(sumCost-rep.TotalCost) > 1e-9 || rep.TotalCost <= 0 {
		t.Fatalf("sumCost=%v TotalCost=%v", sumCost, rep.TotalCost)
	}
	if rep.TotalAgents != 1 {
		t.Fatalf("TotalAgents=%d, want 1", rep.TotalAgents)
	}
}

func TestBuildUsageCapsProjectsAndAgentsAtTenWithOtherBucket(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	day := now.Format(agentsapp.LocalDayLayout)
	rate := agentsapp.UsageRate{Model: "claude-opus-4-6"}
	agents := make([]agentsapp.Summary, 0, 12)
	for i := 1; i <= 12; i++ {
		agents = append(agents, agentsapp.Summary{
			ID:          fmt.Sprintf("a-%02d", i),
			Kind:        agentsapp.KindLead,
			Team:        agentsapp.TeamLead,
			Project:     fmt.Sprintf("proj-%02d", i),
			Model:       "claude-opus-4-6",
			ModelFamily: agentsapp.FamilyOpus,
			UsageByDay: map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{
				day: {rate: {Input: int64(i * 1000)}},
			},
		})
	}

	rep := BuildUsage{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 30}.Execute(7, now)

	if len(rep.Projects) != 11 {
		t.Fatalf("len(Projects)=%d, want 11 (top 10 + Other)", len(rep.Projects))
	}
	last := rep.Projects[10]
	if !last.IsOther || last.Agents != 2 || last.Tokens != 3000 {
		t.Fatalf("Other project bucket = %+v, want IsOther=true Agents=2 Tokens=3000", last)
	}
	if len(rep.TopAgents) != 10 || rep.TopAgents[0].ID != "a-12" {
		t.Fatalf("TopAgents len=%d first=%+v", len(rep.TopAgents), rep.TopAgents[0])
	}
}

func TestBuildUsageOffersOnlyTheKeptDaysAndOneOtherRow(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	usage := map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{
		now.Format(agentsapp.LocalDayLayout): {{Model: "claude-opus-4-6"}: {Input: 1000}},
	}
	agents := []agentsapp.Summary{{ID: "unnamed", UsageByDay: usage}}
	for i := range 11 {
		agents = append(agents, agentsapp.Summary{ID: fmt.Sprint(i), Project: fmt.Sprintf("p%02d", i), UsageByDay: usage})
	}

	rep := BuildUsage{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 3}.Execute(7, now)

	if rep.Days != 3 || len(rep.Daily) != 3 || !slices.Equal(rep.AvailableRanges, []int{3}) {
		t.Errorf("days=%d daily=%d ranges=%v, want 3 days only", rep.Days, len(rep.Daily), rep.AvailableRanges)
	}
	last := rep.Projects[len(rep.Projects)-1]
	if len(rep.Projects) != 11 || !last.IsOther || last.Agents != 2 || last.Tokens != 2000 {
		t.Errorf("projects=%d last=%+v, want 10 projects and one Other row with 2 agents", len(rep.Projects), last)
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

	rep := BuildUsage{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 30}.Execute(7, now)

	if !slices.Equal(rep.UnpricedModels, []string{"claude-new-9"}) {
		t.Errorf("unpriced = %v, want only claude-new-9", rep.UnpricedModels)
	}
}
