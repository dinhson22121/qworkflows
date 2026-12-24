package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

func roomNames(rooms []Room) []string {
	names := make([]string, 0, len(rooms))
	for _, room := range rooms {
		names = append(names, room.Name)
	}
	return names
}

func TestAgentTaskFallsBackThroughDescriptionBranchProject(t *testing.T) {
	tests := []struct {
		name  string
		agent agentsapp.Summary
		want  string
	}{
		{name: "description wins", agent: agentsapp.Summary{Description: "d", Branch: "b", Project: "p"}, want: "d"},
		{name: "branch next", agent: agentsapp.Summary{Branch: "b", Project: "p"}, want: "b"},
		{name: "project last", agent: agentsapp.Summary{Project: "p"}, want: "p"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := agentTask(tt.agent); got != tt.want {
				t.Errorf("agentTask() = %q, want %q", got, tt.want)
			}
		})
	}
}

func onBranch(agent agentsapp.Summary, branch string, started time.Time) agentsapp.Summary {
	agent.Branch = branch
	agent.FirstSeen = started
	return agent
}

func TestRoomsGroupRunningAgentsByTicketOrBranchInStartOrder(t *testing.T) {
	lead := onBranch(leadAgent("L"), "feat/TM-17-login", testNow.Add(-time.Hour))
	helper := onBranch(runningAgent("H", "dev"), "", testNow.Add(-2*time.Hour))
	helper.ParentID = "L"
	other := onBranch(runningAgent("O", "dev"), "main", testNow.Add(-time.Minute))
	done := finishedAgent(onBranch(runningAgent("F", "dev"), "old", testNow.Add(-time.Hour)), testNow.Add(-time.Hour))

	rooms := builderWith([]agentsapp.Summary{other, helper, done, lead}, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow).Rooms

	if got := roomNames(rooms); !reflect.DeepEqual(got, []string{"TM-17", "main"}) {
		t.Fatalf("rooms = %v, want [TM-17 main]", got)
	}
	if cards := rooms[0].Agents; len(cards) != 2 || cards[0].ID != "L" || cards[1].ID != "H" {
		t.Errorf("cards = %+v, want the lead first, then its subagent", cards)
	}
}
