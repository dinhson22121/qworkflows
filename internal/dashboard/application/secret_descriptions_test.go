package application

import (
	"bytes"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

var subagentSecretValue = "sk_" + "live_" + strings.Repeat("s", 24)

func subagentSummaryWithSecret() agentsapp.Summary {
	agent := agentsdomain.NewSubagent("sub-secret", "session-secret", "/work/qworkflows")
	agent.ApplyMeta(agentsdomain.SubagentMeta{AgentType: "qa-scan", Description: "QES-143 rotate " + subagentSecretValue + " for the deploy"})
	agent.ApplyEntry(agentsdomain.Entry{
		Role:      agentsdomain.RoleAssistant,
		MessageID: "m1",
		Model:     "claude-sonnet-5-6",
		Timestamp: testNow.Add(-time.Hour),
		Usage:     &agentsdomain.TokenUsage{Input: 10, Output: 5},
	})
	return agentsapp.Summarize(agent, testNow)
}

func TestSubagentDescriptionSecretStaysOutOfEveryView(t *testing.T) {
	summary := subagentSummaryWithSecret()
	if strings.Contains(summary.Description, subagentSecretValue) {
		t.Fatalf("Summary.Description keeps the secret: %q", summary.Description)
	}

	feedText := feedTexts(buildFeed([]agentsapp.Summary{summary}, testNow))
	if strings.Contains(feedText, subagentSecretValue) {
		t.Fatalf("workspace feed keeps the secret: %q", feedText)
	}

	workspace := buildWorkspaceWith([]agentsapp.Summary{summary}, nil).Execute("", testNow)
	for _, row := range workspace.Agents {
		if strings.Contains(row.Task, subagentSecretValue) {
			t.Fatalf("workspace task keeps the secret: %q", row.Task)
		}
	}

	history := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{summary}}, Prices: domain.APIListPrices()}
	var csv bytes.Buffer
	if err := history.ExportCSV(&csv, HistoryFilter{}, testNow); err != nil {
		t.Fatalf("ExportCSV error: %v", err)
	}
	if strings.Contains(csv.String(), subagentSecretValue) {
		t.Fatalf("history CSV keeps the secret")
	}

	page := history.Execute(HistoryFilter{Query: "QES-143"}, testNow)
	for _, group := range page.Groups {
		for _, agent := range group.Agents {
			if strings.Contains(agent.Task, subagentSecretValue) {
				t.Fatalf("history task keeps the secret: %q", agent.Task)
			}
		}
	}
	if page.TotalGroups != 1 {
		t.Fatalf("search for ticket matched %d groups, want 1", page.TotalGroups)
	}
	if leaked := history.Execute(HistoryFilter{Query: subagentSecretValue}, testNow); leaked.TotalGroups != 0 {
		t.Fatalf("search by secret matched %d groups, want 0", leaked.TotalGroups)
	}
}

func feedTexts(entries []FeedEntry) string {
	var texts []string
	for _, entry := range entries {
		texts = append(texts, entry.Text)
	}
	return strings.Join(texts, "\n")
}
