package application

import (
	"fmt"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const activityTesting = "testing"

func hubLead(id string, ago time.Duration) agentsapp.Summary {
	agent := runningAgent(id, "lead")
	agent.Kind = agentsapp.KindLead
	agent.Description = "lead task " + id
	agent.LastActivity = testNow.Add(-ago)
	agent.Activity = Activity{Kind: agentsapp.ActivityThinking, Since: agent.LastActivity}
	return agent
}

func hubSub(id, parent, description string, ago time.Duration) agentsapp.Summary {
	agent := runningAgent(id, "general")
	agent.ParentID = parent
	agent.Description = description
	agent.LastActivity = testNow.Add(-ago)
	agent.Activity = Activity{Kind: activityTesting, Since: agent.LastActivity, Detail: "go test " + id}
	return agent
}

func hubOf(agents ...agentsapp.Summary) Hub {
	return BuildOverview{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices()}.Execute(testNow).Hub
}

func TestHubShowsATicketWorkWithItsLeadAndSubagents(t *testing.T) {
	hub := hubOf(
		hubLead("lead-1", time.Minute),
		hubSub("sub-1", "lead-1", "QES-138 fix the panel", 2*time.Second),
		finishedAgent(hubSub("sub-2", "lead-1", "QES-138 review", 0), testNow.Add(-time.Minute)),
	)

	if len(hub.Works) != 1 || hub.Latest != hub.Works[0].Key || hub.Last != nil {
		t.Fatalf("hub = %+v", hub)
	}
	work := hub.Works[0]
	if work.Ticket != "QES-138" || work.Task != "QES-138 fix the panel" || work.Project != "thiepmoi" {
		t.Fatalf("title = %q %q %q", work.Ticket, work.Task, work.Project)
	}
	if work.Lead == nil || work.Lead.ID != "lead-1" || len(work.Subagents) != 2 || work.Hidden != 0 {
		t.Fatalf("graph = %+v", work)
	}
	if !work.Subagents[0].Running || work.Subagents[1].Running {
		t.Fatalf("running first: %+v", work.Subagents)
	}
}

func TestHubKeepsTheFourMostRecentSubagents(t *testing.T) {
	agents := []agentsapp.Summary{hubLead("lead-1", time.Minute)}
	for i := range 7 {
		agents = append(agents, hubSub(fmt.Sprintf("sub-%d", i), "lead-1", "QES-9 part", time.Duration(i)*time.Second))
	}

	work := hubOf(agents...).Works[0]

	if len(work.Subagents) != maxHubSubagents || work.Hidden != 3 || work.Subagents[0].ID != "sub-0" {
		t.Fatalf("subs = %+v hidden = %d", work.Subagents, work.Hidden)
	}
}

func TestHubListsOneWorkPerPieceAndDefaultsToTheMostRecent(t *testing.T) {
	older := hubLead("lead-old", time.Hour)
	older.FirstSeen = testNow.Add(-2 * time.Hour)
	newer := hubLead("lead-new", time.Second)

	hub := hubOf(newer, older)

	if len(hub.Works) != 2 || hub.Works[0].Lead.ID != "lead-old" || hub.Latest != hub.Works[1].Key {
		t.Fatalf("works = %+v latest = %q", hub.Works, hub.Latest)
	}
}

func TestHubPrefersAgentsStillAtWorkForTheDefault(t *testing.T) {
	replied := hubLead("lead-replied", time.Second)
	replied.Activity.Kind = agentsapp.ActivityReplied
	busy := hubLead("lead-busy", time.Minute)

	hub := hubOf(replied, busy)

	if latest, _ := hub.Select(""); latest.Lead.ID != "lead-busy" {
		t.Fatalf("default = %+v", latest.Lead)
	}
}

func TestHubSelectKeepsTheChoiceAndFallsBack(t *testing.T) {
	hub := hubOf(hubLead("lead-a", time.Second), hubLead("lead-b", time.Minute))
	chosen := hub.Works[1].Key

	if work, index := hub.Select(chosen); work.Key != chosen || index != 1 {
		t.Fatalf("chosen = %q at %d", work.Key, index)
	}
	if work, _ := hub.Select("gone"); work.Key != hub.Latest {
		t.Fatalf("fallback = %q", work.Key)
	}
	if work, index := (Hub{}).Select("x"); work != nil || index != 0 {
		t.Fatalf("empty hub = %+v", work)
	}
}

func TestHubStepsMixDoneAndRunningAndKeepTheLast(t *testing.T) {
	agents := []agentsapp.Summary{hubLead("lead-1", 3*time.Second)}
	for i := range 5 {
		done := hubSub(fmt.Sprintf("done-%d", i), "lead-1", "QES-3 step", 0)
		agents = append(agents, finishedAgent(done, testNow.Add(-time.Duration(i+1)*time.Minute)))
	}
	agents = append(agents, hubSub("sub-run", "lead-1", "QES-3 verify", time.Second))

	steps := hubOf(agents...).Works[0].Steps

	if len(steps) != maxHubSteps {
		t.Fatalf("steps = %+v", steps)
	}
	last := steps[len(steps)-1]
	if !last.Running || last.Activity != activityTesting || last.Text != "QES-3 verify" {
		t.Fatalf("last step = %+v", last)
	}
	for i := 1; i < len(steps); i++ {
		if steps[i].At.Before(steps[i-1].At) {
			t.Fatalf("steps out of order: %+v", steps)
		}
	}
}

func TestHubConsoleHoldsOnlyTheLinesOfThatWork(t *testing.T) {
	hub := hubOf(
		hubLead("lead-1", time.Minute),
		hubSub("sub-1", "lead-1", "QES-1 build", time.Second),
		hubLead("lead-2", time.Hour),
	)

	work, _ := hub.Select("")

	if len(work.Console) != 2 || work.Console[1].Detail != "go test sub-1" {
		t.Fatalf("console = %+v", work.Console)
	}
}

func TestHubHidesALeadShownThroughItsRunningSubagents(t *testing.T) {
	hub := hubOf(hubLead("lead-1", time.Second), hubSub("sub-1", "lead-1", "QES-5 build", time.Minute))

	if len(hub.Works) != 1 || hub.Works[0].Ticket != "QES-5" || hub.Works[0].Lead.ID != "lead-1" {
		t.Fatalf("works = %+v", hub.Works)
	}
}

func TestHubShowsAnAgentWithoutALeadAsASubagent(t *testing.T) {
	work := hubOf(hubSub("orphan", "missing", "tidy up", time.Second)).Works[0]

	if work.Lead != nil || len(work.Subagents) != 1 {
		t.Fatalf("work = %+v", work)
	}
}

func TestHubWithNothingRunningRemembersTheLastWork(t *testing.T) {
	old := finishedAgent(hubLead("lead-old", 0), testNow.Add(-time.Hour))
	recent := finishedAgent(hubSub("sub-1", "lead-old", "QES-7 ship it", 0), testNow.Add(-time.Minute))

	hub := hubOf(old, recent)

	if len(hub.Works) != 0 || hub.Last == nil || hub.Last.Task != "QES-7 ship it" || !hub.Last.At.Equal(recent.LastActivity) || hub.Last.ID == "" {
		t.Fatalf("hub = %+v last = %+v", hub.Works, hub.Last)
	}
	if empty := hubOf(); empty.Last != nil {
		t.Fatalf("no data must have no last work: %+v", empty.Last)
	}
}

func TestOverviewReportsWatchedProjectsAndTheLatestEvent(t *testing.T) {
	other := hubLead("lead-2", time.Minute)
	other.Project = "alpha"
	ov := BuildOverview{Agents: fakeAgents{agents: []agentsapp.Summary{hubLead("lead-1", time.Second), other}}, Prices: domain.APIListPrices()}.Execute(testNow)

	if len(ov.Watched) != 2 || ov.Watched[0] != "alpha" || ov.Watched[1] != "thiepmoi" {
		t.Fatalf("watched = %v", ov.Watched)
	}
	if ov.Latest == nil || ov.Latest.Kind != FeedStarted {
		t.Fatalf("latest = %+v", ov.Latest)
	}
}
