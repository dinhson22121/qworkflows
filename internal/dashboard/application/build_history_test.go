package application

import (
	"fmt"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBuildHistoryOrdersNewestFirstAndPaginates(t *testing.T) {
	agents := make([]agentsapp.Summary, 0, 30)
	for i := range 30 {
		a := runningAgent(fmt.Sprintf("ag-%02d", i), "dev")
		a.LastActivity = testNow.Add(-time.Duration(i) * time.Minute)
		agents = append(agents, a)
	}
	uc := BuildHistory{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices()}

	page1 := uc.Execute(HistoryFilter{Page: 0}, testNow)
	if page1.Page != 1 || page1.TotalPages != 2 || len(page1.Rows) != HistoryPageSize {
		t.Fatalf("page1 = (%d/%d, %d rows)", page1.Page, page1.TotalPages, len(page1.Rows))
	}
	if page1.Rows[0].ID != "ag-00" || page1.Rows[24].ID != "ag-24" {
		t.Fatalf("unexpected ordering: first=%s last=%s", page1.Rows[0].ID, page1.Rows[24].ID)
	}

	clamped := uc.Execute(HistoryFilter{Page: 99}, testNow)
	if clamped.Page != 2 || len(clamped.Rows) != 5 || clamped.Rows[0].ID != "ag-25" {
		t.Fatalf("clamped = (page %d, %d rows, first %s)", clamped.Page, len(clamped.Rows), clamped.Rows[0].ID)
	}
}

func TestBuildHistoryFiltersAndFallsBackOnInvalidValues(t *testing.T) {
	a := runningAgent("id-alpha", "dev")
	a.Project = "qgate"
	a.Branch = "feat/auth"
	a.Description = "fix token refresh"
	b := finishedAgent(runningAgent("id-beta", "qa"), testNow.Add(-time.Minute))
	b.Project = "qworkflows"
	b.AgentType = "security-reviewer"
	b.Description = "scan with sk-ant-api03-secretvalue1234567890"

	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{a, b}}, Prices: domain.APIListPrices()}

	byStatus := uc.Execute(HistoryFilter{Status: "finished"}, testNow)
	if len(byStatus.Rows) != 1 || byStatus.Rows[0].ID != "id-beta" {
		t.Fatalf("byStatus = %+v", byStatus.Rows)
	}
	if strings.Contains(byStatus.Rows[0].Task, "sk-ant-api03-secretvalue") {
		t.Fatalf("secret leaked in history task: %q", byStatus.Rows[0].Task)
	}

	byBranch := uc.Execute(HistoryFilter{Query: "FEAT/AUTH"}, testNow)
	if len(byBranch.Rows) != 1 || byBranch.Rows[0].ID != "id-alpha" {
		t.Fatalf("byBranch = %+v", byBranch.Rows)
	}

	invalid := uc.Execute(HistoryFilter{Status: "bogus", Type: "nope", Project: "missing", Page: -3}, testNow)
	if invalid.Filter.Status != "" || invalid.Filter.Type != "" || invalid.Filter.Project != "" || invalid.Page != 1 {
		t.Fatalf("invalid filter not defaulted: %+v", invalid.Filter)
	}
	if len(invalid.Rows) != 2 {
		t.Fatalf("expected all 2 rows after invalid filter fallback, got %d", len(invalid.Rows))
	}

	longQuery := strings.Repeat("a", MaxHistoryQueryRunes+20)
	capped := uc.Execute(HistoryFilter{Query: longQuery}, testNow)
	if len([]rune(capped.Filter.Query)) != MaxHistoryQueryRunes {
		t.Fatalf("query length = %d, want %d", len([]rune(capped.Filter.Query)), MaxHistoryQueryRunes)
	}
	if capped.TotalKnown != 2 || capped.TotalMatched != 0 {
		t.Fatalf("expected TotalKnown=2 TotalMatched=0, got %d/%d", capped.TotalKnown, capped.TotalMatched)
	}
}

func TestBuildHistoryMatchesTypeAndProjectWhenMatching(t *testing.T) {
	agent := runningAgent("padded", " dev ")
	agent.Project = " demo "
	agent.LastActivity = testNow
	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{agent}}, Prices: domain.APIListPrices()}

	page := uc.Execute(HistoryFilter{Type: "dev", Project: "demo"}, testNow)
	if len(page.Rows) != 1 || page.Rows[0].ID != "padded" {
		t.Fatalf("rows = %+v, want padded agent matched after trimming", page.Rows)
	}
}
