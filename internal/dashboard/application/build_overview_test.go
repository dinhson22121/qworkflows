package application

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type fakeSources []DataSource

func (f fakeSources) Sources() []DataSource {
	return slices.Clone(f)
}

type fakeBudgets struct {
	budget domain.Budget
	err    error
}

func (f *fakeBudgets) Load() (domain.Budget, error) { return f.budget, f.err }

func (f *fakeBudgets) Save(budget domain.Budget) error {
	if f.err != nil {
		return f.err
	}
	f.budget = budget
	return nil
}

var (
	opus     = agentsapp.UsageRate{Model: "claude-opus-5-6"}
	sonnet   = agentsapp.UsageRate{Model: "claude-sonnet-5-6"}
	unpriced = agentsapp.UsageRate{Model: "mystery-9"}
)

func byRate(rate agentsapp.UsageRate, output int64) map[agentsapp.UsageRate]agentsapp.TokenUsage {
	return map[agentsapp.UsageRate]agentsapp.TokenUsage{rate: {Output: output}}
}

func spender(id, project string, rate agentsapp.UsageRate, days map[int]int64) agentsapp.Summary {
	agent := agentsapp.Summary{ID: id, Kind: agentsapp.KindLead, Project: project, Branch: "main", Model: rate.Model,
		Status: agentsapp.StatusFinished, LastActivity: testNow.Add(-2 * time.Hour),
		UsageByDay: map[string]map[agentsapp.UsageRate]agentsapp.TokenUsage{}}
	var total int64
	for ago, output := range days {
		agent.UsageByDay[testNow.AddDate(0, 0, -ago).Format(agentsapp.LocalDayLayout)] = byRate(rate, output)
		total += output
	}
	if today := days[0]; today > 0 {
		agent.UsageByHour = map[int]map[agentsapp.UsageRate]agentsapp.TokenUsage{testNow.Hour() - 1: byRate(rate, today)}
	}
	agent.Usage = byRate(rate, total)
	agent.Tokens = agentsapp.TokenUsage{Output: total}
	return agent
}

func spenders() []agentsapp.Summary {
	return []agentsapp.Summary{
		spender("a", "alpha", opus, map[int]int64{0: 1000, 3: 2000, 20: 4000, 40: 8000}),
		spender("b", "beta", sonnet, map[int]int64{0: 500}),
		spender("c", "gamma", unpriced, map[int]int64{6: 700}),
		spender("d", "delta", sonnet, map[int]int64{0: 10}),
	}
}

func overviewAt(days int, agents []agentsapp.Summary, budgets BudgetReader) Overview {
	return BuildOverview{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices(), HistoryDays: 30, Budgets: budgets}.
		Execute(OverviewQuery{Days: days}, testNow)
}

func TestOverviewTotalsAreTheTotalsOfTheUsagePage(t *testing.T) {
	usage := BuildUsage{Agents: fakeAgents{agents: spenders()}, Prices: domain.APIListPrices(), HistoryDays: 30}
	for _, days := range []int{7, 30} {
		got, want := overviewAt(days, spenders(), nil), usage.Execute(UsageQuery{Days: days}, testNow)
		if got.Days != days || got.Total != want.Total {
			t.Errorf("%dd total = %+v, usage page = %+v", days, got.Total, want.Total)
		}
	}
	week := usage.Execute(UsageQuery{Days: 7}, testNow)
	today := overviewAt(1, spenders(), nil)
	if today.Total != week.Chosen.UsageTally || today.Today != week.Chosen.UsageTally {
		t.Errorf("today = %+v, usage ledger = %+v", today.Total, week.Chosen.UsageTally)
	}
}

func TestOverviewOffersOnlyTheRangesTheHistoryKeeps(t *testing.T) {
	short := BuildOverview{Agents: fakeAgents{}, Prices: domain.APIListPrices(), HistoryDays: 10}.Execute(OverviewQuery{Days: 30}, testNow)
	if short.Days != 1 || !slices.Equal(short.Ranges, []int{1, 7}) {
		t.Errorf("days = %d ranges = %v, want today of [1 7]", short.Days, short.Ranges)
	}
}

func TestOverviewTrendAddsUpToTheTotal(t *testing.T) {
	for _, tt := range []struct{ days, points int }{{1, testNow.Hour() + 1}, {7, 7}, {30, 30}} {
		got := overviewAt(tt.days, spenders(), nil)
		var tokens int64
		var cost float64
		for _, point := range got.Trend {
			tokens += point.Tokens
			cost += point.Cost
		}
		if len(got.Trend) != tt.points || tokens != got.Total.Tokens || math.Abs(cost-got.Total.Cost) > 1e-9 {
			t.Errorf("%dd: %d points, %d tokens %v; want %d points and %+v", tt.days, len(got.Trend), tokens, cost, tt.points, got.Total)
		}
	}
}

func TestOverviewModelsAndTopProjects(t *testing.T) {
	got := overviewAt(7, spenders(), nil)

	if len(got.Models) != 3 || got.Models[0].Cost <= got.Models[1].Cost {
		t.Fatalf("models = %+v", got.Models)
	}
	last := got.Models[2]
	if last.Unpriced != last.Tokens || last.Tokens != 700 {
		t.Errorf("unpriced model = %+v", last)
	}
	var names []string
	for _, group := range got.Top {
		names = append(names, group.Name)
	}
	if !slices.Equal(names, []string{"alpha", "beta", "delta"}) {
		t.Errorf("top = %v", names)
	}
	if today := overviewAt(1, spenders(), nil); len(today.Models) != 2 || today.Top[0].Tokens != 1000 {
		t.Errorf("today models = %+v top = %+v", today.Models, today.Top)
	}
}

func worker(id, status, activity string, ago time.Duration) agentsapp.Summary {
	return agentsapp.Summary{ID: id, Kind: agentsapp.KindSubagent, AgentType: "general-purpose", Status: status,
		Activity: Activity{Kind: activity}, FirstSeen: testNow.Add(-5 * time.Hour), LastActivity: testNow.Add(-ago)}
}

func cardIDs(cards []AgentCard) []string {
	var ids []string
	for _, card := range cards {
		ids = append(ids, card.ID)
	}
	return ids
}

func TestOverviewListsRunningAgentsFirstThenTheLastHour(t *testing.T) {
	agents := []agentsapp.Summary{
		worker("done", agentsapp.StatusFinished, "", 10*time.Minute),
		worker("idle", agentsapp.StatusRunning, agentsapp.ActivityReplied, time.Minute),
		worker("work", agentsapp.StatusRunning, "testing", time.Second),
		worker("too-old", agentsapp.StatusFinished, "", 61*time.Minute),
	}
	agents[2].Branch = "feat/QES-9-thing"

	got := overviewAt(1, agents, nil)

	if want := []string{"work", "idle", "done"}; !slices.Equal(cardIDs(got.Working), want) || got.WorkingCount != 1 || got.More != 0 {
		t.Errorf("cards = %v count = %d more = %d", cardIDs(got.Working), got.WorkingCount, got.More)
	}
	if !slices.Equal(got.Tickets, []string{"QES-9"}) {
		t.Errorf("tickets = %v", got.Tickets)
	}
}

func TestOverviewShowsSixCardsAndCountsTheRest(t *testing.T) {
	var agents []agentsapp.Summary
	for i := range 9 {
		agents = append(agents, worker(string(rune('a'+i)), agentsapp.StatusRunning, "editing", time.Second))
	}

	got := overviewAt(1, agents, nil)

	if len(got.Working) != 6 || got.More != 3 || got.WorkingCount != 9 {
		t.Errorf("cards = %d more = %d count = %d", len(got.Working), got.More, got.WorkingCount)
	}
}

func TestOverviewCardCarriesTheWholeCostOfTheAgent(t *testing.T) {
	agent := spender("a", "alpha", opus, map[int]int64{0: 1000, 40: 1000})
	agent.Status, agent.LastActivity = agentsapp.StatusRunning, testNow

	card := overviewAt(1, []agentsapp.Summary{agent}, nil).Working[0]

	want := usageCost(opus, agentsapp.TokenUsage{Output: 2000}, domain.APIListPrices())
	if card.Tokens != 2000 || want <= 0 || math.Abs(card.Cost-want) > 1e-9 || card.Unpriced != 0 {
		t.Errorf("card = %+v", card)
	}
}

func TestOverviewBurnRateIsTheLastQuarterHour(t *testing.T) {
	a, b := spenders()[0], spenders()[1]
	a.RecentTokens, b.RecentTokens = 3000, 1500

	if got := overviewAt(1, []agentsapp.Summary{a, b}, nil).BurnPerMinute; got != 300 {
		t.Errorf("burn = %d, want 300", got)
	}
}

func TestOverviewJudgesTheBudgetByTodayEvenForALongerRange(t *testing.T) {
	budgets := &fakeBudgets{budget: domain.Budget{DailyTokens: 1600}}

	got := overviewAt(30, spenders(), budgets)

	if got.Budget.Level != domain.BudgetWarn || got.Budget.Tokens != 1510 || got.Budget.TokenPercent() != 94 {
		t.Errorf("budget = %+v", got.Budget)
	}
}

func TestOverviewWithoutABudgetOrWithABrokenOne(t *testing.T) {
	for name, budgets := range map[string]BudgetReader{"none": nil, "broken": &fakeBudgets{err: errors.New("disk")}} {
		if got := overviewAt(1, spenders(), budgets); got.Budget.Level != domain.BudgetNone {
			t.Errorf("%s: level = %v", name, got.Budget.Level)
		}
	}
}

func TestOverviewKeepsTheSources(t *testing.T) {
	agent := worker("a", agentsapp.StatusFinished, "", time.Minute)
	overview := BuildOverview{Agents: fakeAgents{agents: []agentsapp.Summary{agent}}, Prices: domain.APIListPrices(),
		Sources: fakeSources{{Name: "Claude Code", Kind: SourceKindClaude}}}.Execute(OverviewQuery{}, testNow)

	if len(overview.Sources) != 1 || !overview.Sources[0].LastActivity.Equal(agent.LastActivity) {
		t.Errorf("sources = %+v", overview.Sources)
	}
}

func TestSetBudgetSavesOnlyValidValues(t *testing.T) {
	store := &fakeBudgets{}
	if err := (SetBudget{Store: store}).Execute(25, 5000); err != nil || store.budget != (domain.Budget{DailyUSD: 25, DailyTokens: 5000}) {
		t.Fatalf("err = %v saved = %+v", err, store.budget)
	}
	if err := (SetBudget{Store: store}).Execute(-1, 0); !errors.Is(err, domain.ErrInvalidBudget) || store.budget.DailyUSD != 25 {
		t.Errorf("err = %v saved = %+v", err, store.budget)
	}
	if err := (SetBudget{Store: &fakeBudgets{err: errors.New("disk")}}).Execute(1, 0); err == nil {
		t.Error("a failed save must be reported")
	}
}

type countingAgents struct{ calls *int }

func (c countingAgents) Execute(time.Time) []agentsapp.Summary {
	*c.calls++
	return spenders()
}

func TestCheckBudgetReadsNoAgentWithoutABudget(t *testing.T) {
	calls := 0
	check := CheckBudget{Agents: countingAgents{&calls}, Prices: domain.APIListPrices(), Budgets: &fakeBudgets{}}

	if got := check.Execute(testNow); got.Level != domain.BudgetNone || calls != 0 {
		t.Errorf("status = %+v calls = %d", got, calls)
	}
	check.Budgets = &fakeBudgets{budget: domain.Budget{DailyTokens: 100}}
	if got := check.Execute(testNow); got.Level != domain.BudgetOver || got.Day != testNow.Format(domain.DayLayout) {
		t.Errorf("status = %+v", got)
	}
}
