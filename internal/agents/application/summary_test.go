package application

import (
	"reflect"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	testTeamRule   = "qa-*"
	testModelOpus  = "claude-opus-4"
	testModelHaiku = "claude-haiku-4"
	testModelOther = "gpt-like-model"
)

var (
	testFirstSeen    = time.Date(2026, 1, 1, 11, 0, 0, 0, time.UTC)
	testLastActivity = time.Date(2026, 1, 1, 11, 30, 0, 0, time.UTC)
	testResolver     = domain.NewTeamResolver([]domain.TeamRule{{Pattern: testTeamRule, Team: "qa"}})
)

func usageEntry(messageID, model string, input, output int64, at time.Time) domain.Entry {
	return domain.Entry{
		Role:      domain.RoleAssistant,
		MessageID: messageID,
		Model:     model,
		Timestamp: at,
		Usage:     &domain.TokenUsage{Input: input, Output: output},
	}
}

func leadWithUsage() *domain.Agent {
	agent := domain.NewLead(testSessionID, testProjectDir)
	agent.ApplyEntry(domain.Entry{
		Role:      domain.RoleUser,
		Cwd:       testCwd,
		GitBranch: "main",
		Timestamp: testFirstSeen,
	})
	agent.ApplyEntry(usageEntry("m1", testModelOpus, 10, 5, testLastActivity))
	agent.ApplyEntry(usageEntry("m2", testModelHaiku, 3, 2, testLastActivity))
	return agent
}

func subagentWithoutUsage() *domain.Agent {
	agent := domain.NewSubagent(testAgentID, testSessionID, testProjectDir)
	agent.ApplyMeta(domain.SubagentMeta{AgentType: "qa-scan", Description: "scan", Finished: true})
	return agent
}

func TestSummarize(t *testing.T) {
	tests := []struct {
		name  string
		agent *domain.Agent
		now   time.Time
		want  Summary
	}{
		{
			name:  "lead with usage across two model families",
			agent: leadWithUsage(),
			now:   testLastActivity,
			want: Summary{
				ID:           testSessionID,
				Kind:         string(domain.KindLead),
				Project:      "app",
				Branch:       "main",
				Cwd:          testCwd,
				Model:        testModelHaiku,
				ModelFamily:  domain.FamilyHaiku,
				Team:         domain.TeamLead,
				Status:       string(domain.StatusRunning),
				FirstSeen:    testFirstSeen,
				LastActivity: testLastActivity,
				Duration:     30 * time.Minute,
				Tokens:       domain.TokenUsage{Input: 13, Output: 7},
				Usage: map[domain.UsageRate]domain.TokenUsage{
					{Model: testModelOpus}:  {Input: 10, Output: 5},
					{Model: testModelHaiku}: {Input: 3, Output: 2},
				},
				UsageToday: map[domain.UsageRate]domain.TokenUsage{
					{Model: testModelOpus}:  {Input: 10, Output: 5},
					{Model: testModelHaiku}: {Input: 3, Output: 2},
				},
				UsageWeek: map[domain.UsageRate]domain.TokenUsage{
					{Model: testModelOpus}:  {Input: 10, Output: 5},
					{Model: testModelHaiku}: {Input: 3, Output: 2},
				},
				UsageByDay: map[string]map[domain.UsageRate]domain.TokenUsage{
					"2026-01-01": {
						{Model: testModelOpus}:  {Input: 10, Output: 5},
						{Model: testModelHaiku}: {Input: 3, Output: 2},
					},
				},
			},
		},
		{
			name:  "finished subagent without usage is partial and resolves team",
			agent: subagentWithoutUsage(),
			now:   testLastActivity.Add(time.Hour),
			want: Summary{
				ID:          testAgentID,
				ParentID:    testSessionID,
				Kind:        string(domain.KindSubagent),
				Project:     "app",
				AgentType:   "qa-scan",
				Description: "scan",
				ModelFamily: domain.FamilyOther,
				Team:        "qa",
				Status:      string(domain.StatusFinished),
				Usage:       map[domain.UsageRate]domain.TokenUsage{},
				UsageToday:  map[domain.UsageRate]domain.TokenUsage{},
				UsageWeek:   map[domain.UsageRate]domain.TokenUsage{},
				UsageByDay:  map[string]map[domain.UsageRate]domain.TokenUsage{},
				Partial:     true,
			},
		},
		{
			name:  "unknown model is grouped under other family",
			agent: agentWithModel(testModelOther, 4, 1),
			now:   testLastActivity,
			want: Summary{
				ID:           testSessionID,
				Kind:         string(domain.KindLead),
				Project:      "app",
				Model:        testModelOther,
				ModelFamily:  domain.FamilyOther,
				Team:         domain.TeamLead,
				Status:       string(domain.StatusRunning),
				FirstSeen:    testLastActivity,
				LastActivity: testLastActivity,
				Tokens:       domain.TokenUsage{Input: 4, Output: 1},
				Usage:        map[domain.UsageRate]domain.TokenUsage{{Model: testModelOther}: {Input: 4, Output: 1}},
				UsageToday:   map[domain.UsageRate]domain.TokenUsage{{Model: testModelOther}: {Input: 4, Output: 1}},
				UsageWeek:    map[domain.UsageRate]domain.TokenUsage{{Model: testModelOther}: {Input: 4, Output: 1}},
				UsageByDay:   map[string]map[domain.UsageRate]domain.TokenUsage{"2026-01-01": {{Model: testModelOther}: {Input: 4, Output: 1}}},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Summarize(tc.agent, testResolver, tc.now)

			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("summary mismatch\n got: %+v\nwant: %+v", got, tc.want)
			}
		})
	}
}

func TestSummarizeMarksUnresolvedSubagentTeamAsOther(t *testing.T) {
	agent := domain.NewSubagent(testAgentID, testSessionID, testProjectDir)
	agent.ApplyMeta(domain.SubagentMeta{AgentType: "explore"})

	got := Summarize(agent, testResolver, testNow)

	if got.Team != domain.TeamOther {
		t.Fatalf("team = %q, want %q", got.Team, domain.TeamOther)
	}
}

func agentWithModel(model string, input, output int64) *domain.Agent {
	agent := domain.NewLead(testSessionID, testProjectDir)
	agent.ApplyEntry(usageEntry("only", model, input, output, testLastActivity))
	return agent
}

func TestSummarizeExposesEpochAfterReset(t *testing.T) {
	lead := domain.NewLead(testSessionID, testProjectDir)
	lead.ResetTranscript()

	summary := Summarize(lead, domain.NewTeamResolver(nil), testNow)

	if summary.Epoch != 1 {
		t.Fatalf("Epoch = %d, want 1", summary.Epoch)
	}
}
