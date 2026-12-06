package application

import (
	"context"
	"math"
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const costTolerance = 1e-9

func TestModelUsageAggregatesFamiliesWithCostAndPercent(t *testing.T) {
	opus := withUsage(runningAgent("O", "dev"), "opus", 2_000_000)
	sonnet := withUsage(runningAgent("S", "dev"), "sonnet", 1_000_000)
	overview := builderWith([]agentsapp.Summary{opus, sonnet}, nil, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	wantFamilies := []string{agentsdomain.FamilyOpus, agentsdomain.FamilySonnet, agentsdomain.FamilyHaiku}
	if len(overview.Models) != len(wantFamilies) {
		t.Fatalf("models = %+v, want families %v", overview.Models, wantFamilies)
	}
	opusUsage := overview.Models[0]
	if opusUsage.Family != agentsdomain.FamilyOpus || opusUsage.Tokens != 2_000_000 || opusUsage.Agents != 1 {
		t.Errorf("opus usage = %+v", opusUsage)
	}
	if opusUsage.Percent != 67 || math.Abs(opusUsage.Cost-30) > costTolerance {
		t.Errorf("opus percent/cost = %d/%v, want 67/30", opusUsage.Percent, opusUsage.Cost)
	}
	if overview.Models[1].Percent != 33 || math.Abs(overview.Models[1].Cost-3) > costTolerance {
		t.Errorf("sonnet percent/cost = %d/%v, want 33/3", overview.Models[1].Percent, overview.Models[1].Cost)
	}
	if overview.TotalTokens != 3_000_000 || math.Abs(overview.TotalCost-33) > costTolerance {
		t.Errorf("totals = %d/%v, want 3000000/33", overview.TotalTokens, overview.TotalCost)
	}
}

func TestModelUsageSkipsOtherFamilyWhenZeroAndKeepsItWhenPresent(t *testing.T) {
	other := withUsage(runningAgent("X", "dev"), agentsdomain.FamilyOther, 500)

	overview := builderWith([]agentsapp.Summary{other}, nil, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	last := overview.Models[len(overview.Models)-1]
	if last.Family != agentsdomain.FamilyOther || last.Tokens != 500 || last.Cost != 0 {
		t.Errorf("other usage = %+v", last)
	}
}

func TestModelUsageOmitsOtherFamilyWhenAbsent(t *testing.T) {
	overview := builderWith(nil, nil, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	if len(overview.Models) != 3 {
		t.Errorf("models = %+v, want opus/sonnet/haiku only", overview.Models)
	}
}

func TestAgentCostSumsAcrossFamilies(t *testing.T) {
	agent := withUsage(runningAgent("M", "dev"), "opus", 1_000_000)
	agent.TokensByFamily[agentsdomain.FamilyHaiku] = agentsdomain.TokenUsage{Input: 2_000_000}

	got := agentCost(agent, priceTable(testPrices))

	if math.Abs(got-17) > costTolerance {
		t.Errorf("agentCost() = %v, want 17", got)
	}
}
