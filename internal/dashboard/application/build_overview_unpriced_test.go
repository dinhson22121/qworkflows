package application

import (
	"slices"
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestFindUnpricedModelsCountsSecondaryModelsWithTokens(t *testing.T) {
	agent := agentsapp.Summary{
		Model: "claude-opus-5-6",
		Usage: map[agentsdomain.UsageRate]agentsdomain.TokenUsage{
			{Model: "claude-opus-5-6"}: {Output: 10},
			{Model: "mystery-9"}:       {Output: 5},
		},
	}

	got := findUnpricedModels([]agentsapp.Summary{agent}, domain.APIListPrices())

	if !slices.Equal(got, []string{"mystery-9"}) {
		t.Fatalf("unpriced = %v, want [mystery-9]", got)
	}
}

func TestFindUnpricedModelsIgnoresModelsWithoutTokens(t *testing.T) {
	agent := agentsapp.Summary{
		Model: "mystery-9",
		Usage: map[agentsdomain.UsageRate]agentsdomain.TokenUsage{{Model: "mystery-9"}: {}},
	}

	if got := findUnpricedModels([]agentsapp.Summary{agent}, domain.APIListPrices()); len(got) != 0 {
		t.Fatalf("unpriced = %v, want none for a zero-token model", got)
	}
}

func TestFindUnpricedModelsFallsBackToTheAgentModelWithoutUsageRows(t *testing.T) {
	agent := agentsapp.Summary{Model: "mystery-9", Tokens: agentsdomain.TokenUsage{Output: 3}}

	if got := findUnpricedModels([]agentsapp.Summary{agent}, domain.APIListPrices()); !slices.Equal(got, []string{"mystery-9"}) {
		t.Fatalf("unpriced = %v, want [mystery-9]", got)
	}
}
