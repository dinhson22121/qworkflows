package application

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

var usageNow = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func dayKey(age int) string { return usageNow.AddDate(0, 0, -age).Format(domain.DayLayout) }

func usedOn(id, branch, model string, tokensByAge map[int]int64) agentsapp.Summary {
	byDay := map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{}
	for age, tokens := range tokensByAge {
		byDay[dayKey(age)] = map[agentsapp.UsageRate]agentsapp.TokenUsage{{Model: model}: {Input: tokens}}
	}
	return agentsapp.Summary{ID: id, Kind: agentsapp.KindLead, Project: "p-" + id, Branch: branch, Model: model,
		ModelFamily: agentsapp.ModelFamily(model), UsageByDay: byDay}
}

func usageBuilder() BuildUsage {
	return BuildUsage{HistoryDays: 30, Prices: domain.APIListPrices(), Agents: fakeAgents{agents: []agentsapp.Summary{
		usedOn("a", "feat/QES-9-x", "claude-opus-5-6", map[int]int64{0: 700_000, 3: 100_000, 20: 9}),
		usedOn("b", "feat/QES-9-x", "claude-haiku-4-5", map[int]int64{0: 200_000}),
		usedOn("c", "", "gemini-4-neon-medium", map[int]int64{0: 900_000, 1: 1}),
		usedOn("d", "", "claude-new-9", map[int]int64{0: 1_000}),
		usedOn("e", "", "claude-sonnet-5-6", map[int]int64{0: 100_000}),
		usedOn("f", "", "claude-sonnet-5-6-20261101", map[int]int64{0: 50_000}),
	}}}
}

func sumOf[T any](items []T, tally func(T) UsageTally) UsageTally {
	var sum UsageTally
	for _, item := range items {
		sum.add(tally(item))
	}
	return sum
}

func same(a, b UsageTally) bool {
	return a.Tokens == b.Tokens && a.Unpriced == b.Unpriced && math.Abs(a.Cost-b.Cost) < 1e-9
}

func TestUsageRangeTotalEqualsItsDaysAndFamilies(t *testing.T) {
	for _, days := range []int{7, 30} {
		rep := usageBuilder().Execute(UsageQuery{Days: days}, usageNow)
		byDay := sumOf(rep.Daily, func(d UsageDay) UsageTally { return d.UsageTally })
		byFamily := sumOf(rep.Families, func(s UsageShare) UsageTally { return s.UsageTally })
		percent := 0
		for _, family := range rep.Families {
			percent += family.Percent
		}
		if len(rep.Daily) != days || rep.Total.Tokens == 0 || !same(byDay, rep.Total) || !same(byFamily, rep.Total) || percent != 100 {
			t.Errorf("%d: total %+v days %+v families %+v percent %d", days, rep.Total, byDay, byFamily, percent)
		}
	}
}

func TestUsageChosenDayEqualsItsModels(t *testing.T) {
	rep := usageBuilder().Execute(UsageQuery{Days: 7}, usageNow)
	day := rep.Chosen
	if day.Date.Format(domain.DayLayout) != dayKey(0) || day.Agents != 6 || day.Tokens != 1_951_000 || rep.Picked {
		t.Fatalf("chosen = %+v", day)
	}
	models := sumOf(day.Models, func(s UsageShare) UsageTally { return s.UsageTally })
	percent := 0
	var names []string
	for _, model := range day.Models {
		percent += model.Percent
		names = append(names, model.Name)
	}
	if !same(models, day.UsageTally) || percent != 100 {
		t.Errorf("models %+v day %+v percent %d", models, day.UsageTally, percent)
	}
	want := []string{"Opus 5.6", "Sonnet 5.6", "Haiku 4.5", "Gemini 4 Neon", "claude-new-9"}
	if !slices.Equal(names, want) {
		t.Errorf("models = %v, want %v", names, want)
	}
}

func TestUsageTopRunsAreThreePiecesOfWorkOfThatDayByCostThenUnpricedTokens(t *testing.T) {
	rep := usageBuilder().Execute(UsageQuery{Days: 7}, usageNow)
	runs := rep.Chosen.Runs
	if len(runs) != 3 {
		t.Fatalf("runs = %+v", runs)
	}
	if !strings.HasPrefix(runs[0].ID, historyGroupPrefix) || runs[0].Ticket != "QES-9" || runs[0].Tokens != 900_000 {
		t.Errorf("first = %+v", runs[0])
	}
	if runs[1].ID != "e" || runs[2].ID != "f" {
		t.Errorf("priced runs come first by cost: %+v", runs)
	}
	earlier := usageBuilder().Execute(UsageQuery{Days: 7, Day: dayKey(1)}, usageNow).Chosen.Runs
	if len(earlier) != 1 || earlier[0].ID != "c" || earlier[0].Project != "p-c" {
		t.Errorf("earlier = %+v", earlier)
	}
}

func TestUsageChoosesADayOnlyInsideTheRange(t *testing.T) {
	b := usageBuilder()
	picked := b.Execute(UsageQuery{Days: 7, Day: dayKey(3)}, usageNow)
	if !picked.Picked || picked.Chosen.Tokens != 100_000 || !picked.Daily[3].IsChosen || picked.Daily[6].IsChosen || !picked.Daily[6].IsToday {
		t.Errorf("picked = %+v", picked.Chosen)
	}
	empty := b.Execute(UsageQuery{Days: 7, Day: dayKey(2)}, usageNow)
	if !empty.Picked || empty.Chosen.Tokens != 0 || empty.Chosen.Agents != 0 || len(empty.Chosen.Runs) != 0 {
		t.Errorf("empty day = %+v", empty.Chosen)
	}
	for _, day := range []string{dayKey(20), dayKey(-1), "x", "2026-02-30"} {
		rep := b.Execute(UsageQuery{Days: 7, Day: day}, usageNow)
		if rep.Picked || !rep.Daily[6].IsChosen {
			t.Errorf("%q did not fall back to today", day)
		}
	}
}

func TestUsageBarsShowASliverForLittleUseAndNothingForNone(t *testing.T) {
	rep := usageBuilder().Execute(UsageQuery{Days: 30}, usageNow)
	if rep.Daily[9].Percent != 1 || rep.Daily[10].Percent != 0 || rep.Daily[29].Percent != 100 {
		t.Errorf("bars %d %d %d", rep.Daily[9].Percent, rep.Daily[10].Percent, rep.Daily[29].Percent)
	}
}

func TestHistoryCanBeNarrowedToTheRunsOfOneDay(t *testing.T) {
	history := BuildHistory{Agents: usageBuilder().Agents, Prices: domain.APIListPrices()}
	page := history.Execute(HistoryFilter{Day: dayKey(3)}, usageNow)
	if page.Filter.Day != dayKey(3) || page.TotalGroups != 1 || page.Groups[0].Ticket != "QES-9" {
		t.Errorf("filter %q groups %+v", page.Filter.Day, page.Groups)
	}
	if got := history.Execute(HistoryFilter{Day: "nonsense"}, usageNow); got.Filter.Day != "" || got.TotalGroups != 5 {
		t.Errorf("bad day: %q %d", got.Filter.Day, got.TotalGroups)
	}
}
