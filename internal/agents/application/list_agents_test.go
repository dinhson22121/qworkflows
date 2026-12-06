package application

import (
	"slices"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func activeAgent(id string, kind domain.Kind, lastActivity time.Time) *domain.Agent {
	var agent *domain.Agent
	if kind == domain.KindLead {
		agent = domain.NewLead(id, testProjectDir)
	} else {
		agent = domain.NewSubagent(id, testSessionID, testProjectDir)
	}
	agent.ApplyEntry(domain.Entry{Role: domain.RoleUser, Timestamp: lastActivity})
	return agent
}

func seedRepo(agents ...*domain.Agent) *fakeRepo {
	repo := newFakeRepo()
	for _, agent := range agents {
		repo.agents[agent.ID] = agent
	}
	return repo
}

func TestListAgentsOrdering(t *testing.T) {
	recent := testNow.Add(-time.Minute)
	older := testNow.Add(-time.Hour)
	tests := []struct {
		name   string
		agents []*domain.Agent
		want   []string
	}{
		{
			name:   "empty repo returns no summaries",
			agents: nil,
			want:   []string{},
		},
		{
			name: "running agents first then last activity desc then id",
			agents: []*domain.Agent{
				activeAgent("c-old", domain.KindLead, older),
				activeAgent("b-recent", domain.KindSubagent, recent),
				activeAgent("a-recent", domain.KindLead, recent),
				activeAgent("d-tie", domain.KindLead, older),
			},
			want: []string{"a-recent", "b-recent", "c-old", "d-tie"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := ListAgents{Repo: seedRepo(tc.agents...), Resolver: testResolver}

			got := uc.Execute(testNow)

			if ids := summaryIDs(got); !slices.Equal(ids, tc.want) {
				t.Fatalf("order = %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestListAgentsReportsFinishedStatus(t *testing.T) {
	stale := testNow.Add(-2 * time.Hour)
	repo := seedRepo(activeAgent("stale", domain.KindLead, stale))
	uc := ListAgents{Repo: repo, Resolver: testResolver}

	got := uc.Execute(testNow)

	if len(got) != 1 || got[0].Status != string(domain.StatusFinished) {
		t.Fatalf("summaries = %+v, want one finished summary", got)
	}
}

func summaryIDs(summaries []Summary) []string {
	ids := make([]string, 0, len(summaries))
	for _, summary := range summaries {
		ids = append(ids, summary.ID)
	}
	return ids
}
