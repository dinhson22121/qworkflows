package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

func roomNames(rooms []Room) []string {
	names := make([]string, 0, len(rooms))
	for _, room := range rooms {
		names = append(names, room.Team)
	}
	return names
}

func TestRoomsFollowTeamOrderAndKeepEmptyRooms(t *testing.T) {
	lead := withUsage(leadAgent("L"), "opus", 10)
	dev := withUsage(runningAgent("D", "dev"), "sonnet", 20)
	agents := []agentsapp.Summary{lead, dev}

	overview := builderWith(agents, nil, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	wantNames := []string{"lead", "dev", "qa", "ba", "design", "research", "qgate"}
	if got := roomNames(overview.Rooms); !reflect.DeepEqual(got, wantNames) {
		t.Fatalf("room names = %v, want %v", got, wantNames)
	}
	if overview.Rooms[0].Count != 1 || overview.Rooms[0].Agents[0].Type != leadType {
		t.Errorf("lead room = %+v", overview.Rooms[0])
	}
	if overview.Rooms[1].Count != 1 || overview.Rooms[1].Agents[0].Tokens != 20 {
		t.Errorf("dev room = %+v", overview.Rooms[1])
	}
	if overview.Rooms[2].Count != 0 || overview.Rooms[2].Agents == nil {
		t.Errorf("empty qa room = %+v", overview.Rooms[2])
	}
}

func TestRoomsDropOtherWhenEmptyAndKeepItWhenPopulated(t *testing.T) {
	tests := []struct {
		name     string
		agents   []agentsapp.Summary
		wantLast string
	}{
		{name: "empty other is dropped", agents: nil, wantLast: "qgate"},
		{name: "populated other is kept", agents: []agentsapp.Summary{runningAgent("O", "other")}, wantLast: "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			overview := builderWith(tt.agents, nil, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

			names := roomNames(overview.Rooms)
			if names[len(names)-1] != tt.wantLast {
				t.Errorf("last room = %q, want %q (rooms %v)", names[len(names)-1], tt.wantLast, names)
			}
		})
	}
}

func TestRoomsExcludeFinishedAgents(t *testing.T) {
	done := finishedAgent(runningAgent("F", "dev"), testNow.Add(-time.Hour))

	overview := builderWith([]agentsapp.Summary{done}, nil, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	for _, room := range overview.Rooms {
		if room.Count != 0 {
			t.Errorf("room %s count = %d, want 0", room.Team, room.Count)
		}
	}
}

func TestQgateRoomIncludesInProgressItems(t *testing.T) {
	item := qgateRun(7, "TM-17-x", "TM-17", "running", testNow)
	done := qgateRun(8, "TM-18-x", "TM-18", qgatedomain.StatusPassed, testNow)

	overview := builderWith(nil, []qgatedomain.WorkItem{item, done}, true, &fakeInspector{}).Execute(context.Background(), RangeLive, testNow)

	room := overview.Rooms[len(overview.Rooms)-1]
	want := AgentCard{
		Type:    qgateType,
		Family:  agentsdomain.FamilyOpus,
		Task:    "Chấm TM-17",
		Project: "thiepmoi",
		Source:  SourceQgate,
		Partial: true,
	}
	if room.Team != agentsdomain.TeamQgate || room.Count != 1 {
		t.Fatalf("qgate room = %+v", room)
	}
	if !reflect.DeepEqual(room.Agents[0], want) {
		t.Errorf("qgate card = %+v, want %+v", room.Agents[0], want)
	}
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
