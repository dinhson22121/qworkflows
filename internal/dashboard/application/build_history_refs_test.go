package application

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func soloHistoryUseCase(count int) BuildHistory {
	agents := make([]agentsapp.Summary, 0, count)
	for i := range count {
		a := runningAgent(fmt.Sprintf("ag-%02d", i), "dev")
		a.Branch = ""
		a.LastActivity = testNow.Add(-time.Duration(i) * time.Minute)
		agents = append(agents, a)
	}
	return BuildHistory{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices()}
}

func TestBuildHistoryKeepsOnlyKnownOpenIDs(t *testing.T) {
	uc := soloHistoryUseCase(5)
	raw := HistoryFilter{Open: []string{"ag-03", "ag-99", strings.Repeat("x", 300), "ag-03"}}

	page := uc.Execute(raw, testNow)

	if !slices.Equal(page.Filter.Open, []string{"ag-03"}) {
		t.Fatalf("open = %v, want [ag-03]", page.Filter.Open)
	}
}

func TestBuildHistoryDropsOpenIDsLongerThan256Bytes(t *testing.T) {
	long := strings.Repeat("a", MaxHistoryIDBytes+1)
	agent := runningAgent(long, "dev")
	agent.Branch = ""
	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{agent}}, Prices: domain.APIListPrices()}

	page := uc.Execute(HistoryFilter{Open: []string{long}}, testNow)

	if len(page.Filter.Open) != 0 {
		t.Fatalf("open = %d ids, want none for an id over %d bytes", len(page.Filter.Open), MaxHistoryIDBytes)
	}
}

func TestBuildHistoryCapsOpenIDsAtMaxOpen(t *testing.T) {
	uc := soloHistoryUseCase(60)
	open := make([]string, 0, 60)
	for i := range 60 {
		open = append(open, fmt.Sprintf("ag-%02d", i))
	}

	page := uc.Execute(HistoryFilter{Open: open}, testNow)

	if len(page.Filter.Open) != HistoryMaxOpen || page.Filter.Open[0] != "ag-00" {
		t.Fatalf("open = %d ids, first %q; want %d kept from the start", len(page.Filter.Open), page.Filter.Open[0], HistoryMaxOpen)
	}
}

func TestBuildHistoryKeepsSelectedOnlyWhenKnownOrNone(t *testing.T) {
	uc := soloHistoryUseCase(5)
	cases := map[string]string{
		"ag-02":                  "ag-02",
		HistorySelectedNone:      HistorySelectedNone,
		"ag-99":                  "",
		strings.Repeat("y", 300): "",
	}
	for raw, want := range cases {
		page := uc.Execute(HistoryFilter{Selected: raw}, testNow)
		if page.Filter.Selected != want {
			t.Fatalf("selected %.20q -> %q, want %q", raw, page.Filter.Selected, want)
		}
	}
}

func TestBuildHistoryLinkParamsStayTheSameSizeWithJunk(t *testing.T) {
	uc := soloHistoryUseCase(5)
	junk := make([]string, 200)
	for i := range junk {
		junk[i] = fmt.Sprintf("%03d-", i) + strings.Repeat("z", 300)
	}

	clean := uc.Execute(HistoryFilter{}, testNow).Filter
	noisy := uc.Execute(HistoryFilter{Open: junk, Selected: strings.Repeat("q", 300)}, testNow).Filter

	if got, want := linkParamBytes(noisy), linkParamBytes(clean); got != want {
		t.Fatalf("link parameters = %d bytes with junk, %d without", got, want)
	}
}

func linkParamBytes(f HistoryFilter) int {
	size := len(f.Selected)
	for _, id := range f.Open {
		size += len(id)
	}
	return size
}
