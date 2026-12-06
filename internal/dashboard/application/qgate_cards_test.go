package application

import (
	"context"
	"reflect"
	"testing"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func TestQgateWorkCardMapsStepsAndPlacement(t *testing.T) {
	item := qgateRun(5, "TM-4-x", "TM-4", "running", testNow)

	cards := qgateWorkCards([]qgatedomain.WorkItem{item})

	card := cards[0]
	wantStages := []Stage{
		{Key: "prepare", State: StageNow},
		{Key: "test", State: StageTodo},
		{Key: "review", State: StageTodo},
		{Key: "gate", State: StageTodo},
	}
	if !reflect.DeepEqual(card.Stages, wantStages) {
		t.Errorf("stages = %+v, want %+v", card.Stages, wantStages)
	}
	if card.Place != placeMount || card.Path != "thiepmoi@TM-4-x" || card.Source != SourceQgate {
		t.Errorf("placement = %q/%q/%q", card.Place, card.Path, card.Source)
	}
	if card.Key != "TM-4" || card.Title != "Chấm TM-4" || !card.Partial || card.Tokens != 0 {
		t.Errorf("card = %+v", card)
	}
}

func TestQgateStagesSkipUnknownStepNames(t *testing.T) {
	steps := []qgatedomain.Step{
		{Name: "unknown", State: qgatedomain.StateDone},
		{Name: qgatedomain.StepGate, State: qgatedomain.StateFailed},
	}

	stages := qgateStages(steps)

	if len(stages) != 1 || stages[0] != (Stage{Key: "gate", State: StageFailed}) {
		t.Errorf("qgateStages = %+v", stages)
	}
}

func TestAgentRowsListRunningAgentsThenQgateItems(t *testing.T) {
	lead := leadAgent("L")
	dev := runningAgent("D", "dev")
	item := qgateRun(6, "TM-2-x", "TM-2", "running", testNow)

	overview := builderWith([]agentsapp.Summary{lead, dev}, []qgatedomain.WorkItem{item}, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	if len(overview.Agents) != 3 {
		t.Fatalf("agent rows = %d, want 3", len(overview.Agents))
	}
	if overview.Agents[0].Type != leadType || overview.Agents[1].Team != "dev" {
		t.Errorf("claude rows = %+v", overview.Agents[:2])
	}
	qgateRow := overview.Agents[2]
	if qgateRow.Type != qgateType || qgateRow.Team != agentsdomain.TeamQgate || qgateRow.Family != agentsdomain.FamilyOpus || qgateRow.ID != "" {
		t.Errorf("qgate row = %+v", qgateRow)
	}
}
