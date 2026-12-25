package application

import (
	"bytes"
	"encoding/csv"
	"math"
	"strconv"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	dayBefore = "2026-12-24"
	chosenDay = "2026-12-25"
)

func acrossMidnight(id, kind string, before, on int64) agentsapp.Summary {
	rate := agentsapp.UsageRate{Model: "claude-sonnet-5-5"}
	byDay := map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{dayBefore: {rate: {Input: before}}}
	if on > 0 {
		byDay[chosenDay] = map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Input: on}}
	}
	total := agentsapp.TokenUsage{Input: before + on}
	return agentsapp.Summary{ID: id, Kind: kind, Branch: "feat/SHOP-1", Model: rate.Model, Status: agentsapp.StatusFinished,
		LastActivity: time.Date(2026, 12, 25, 0, 5, 0, 0, time.Local), Duration: 10 * time.Minute,
		Tokens: total, Usage: map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: total}, UsageByDay: byDay}
}

func dayFixture() (BuildHistory, BuildUsage, time.Time) {
	list := []agentsapp.Summary{
		acrossMidnight("lead", agentsapp.KindLead, 200_000, 100_000),
		acrossMidnight("old-sibling", "subagent", 50_000, 0),
		acrossMidnight("other", agentsapp.KindLead, 7_000, 3_000),
	}
	list[2].Branch = "feat/SHOP-2"
	agents := fakeAgents{agents: list}
	prices := testPrices
	return BuildHistory{Agents: agents, Prices: prices}, BuildUsage{Agents: agents, Prices: prices}, time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)
}

func TestHistoryOfADayAddsUpToTheUsageOfThatDay(t *testing.T) {
	history, usage, now := dayFixture()

	page := history.Execute(HistoryFilter{Day: chosenDay, Selected: "lead"}, now)
	want := usage.Execute(UsageQuery{Days: 7, Day: chosenDay}, now).Chosen

	var tokens, agentTokens int64
	var cost float64
	for _, group := range page.Groups {
		tokens += group.Tokens.Total
		cost += group.Cost
		for _, agent := range group.Agents {
			agentTokens += agent.Tokens.Total
		}
	}
	if tokens != want.Tokens || agentTokens != tokens || math.Abs(cost-want.Cost) > 1e-9 || tokens != 103_000 {
		t.Fatalf("tokens %d/%d want %d cost %v want %v", tokens, agentTokens, want.Tokens, cost, want.Cost)
	}
	selected := page.Selected.Agent
	if selected.Tokens.Total != 100_000 || selected.Duration != 10*time.Minute || len(selected.ModelBreakdown) > 0 && selected.ModelBreakdown[0].Tokens != 100_000 {
		t.Fatalf("inspector = %+v", selected)
	}
}

func TestHistoryCSVOfADayHoldsThatDayAndWithoutADayTheRun(t *testing.T) {
	history, _, now := dayFixture()
	total := func(day string) int64 {
		var out bytes.Buffer
		if err := history.ExportCSV(&out, HistoryFilter{Day: day}, now); err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(out.Bytes(), []byte(utf8BOM)))).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		var sum int64
		for _, row := range rows[1:] {
			n, _ := strconv.ParseInt(row[16], 10, 64)
			sum += n
		}
		return sum
	}

	if on, all := total(chosenDay), total(""); on != 103_000 || all != 360_000 {
		t.Fatalf("day = %d all = %d", on, all)
	}
}
