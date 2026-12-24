package application

import (
	"reflect"
	"strconv"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func TestBuildFeedOrdersNewestFirstWithIDTieBreak(t *testing.T) {
	devLater := demoSub("sub-b", "lead-alice", agentsdomain.StatusRunning, testNow.Add(-time.Minute), testNow)
	qaLater := demoSub("sub-a", "lead-alice", agentsdomain.StatusRunning, testNow.Add(-time.Minute), testNow)
	qaLater.AgentType = "qa-agent"
	olderDev := demoSub("sub-c", "lead-alice", agentsdomain.StatusRunning, testNow.Add(-2*time.Minute), testNow)

	feed := buildFeed([]agentsapp.Summary{devLater, qaLater, olderDev}, testNow)

	wantTypes := []string{"qa-agent", "dev-agent", "dev-agent"}
	wantAt := []time.Time{testNow.Add(-time.Minute), testNow.Add(-time.Minute), testNow.Add(-2 * time.Minute)}
	for index := range wantTypes {
		if feed[index].Type != wantTypes[index] || !feed[index].At.Equal(wantAt[index]) {
			t.Errorf("feed[%d] = %+v, want type %q at %v", index, feed[index], wantTypes[index], wantAt[index])
		}
	}
}

func TestBuildFeedEntryKindsTimesAndText(t *testing.T) {
	finishedAt := testNow.Add(-time.Minute)
	started := testNow.Add(-5 * time.Minute)
	finished := demoSub("sub-alice", "lead-alice", agentsdomain.StatusFinished, started, finishedAt)
	finished.Description = "write tests"
	branchOnly := demoLead("lead-branch", agentsdomain.StatusRunning, testNow.Add(-30*time.Second))
	branchOnly.AgentType = ""
	branchOnly.Branch = "feature/demo"
	branchOnly.FirstSeen = testNow.Add(-20 * time.Second)

	feed := buildFeed([]agentsapp.Summary{finished, branchOnly}, testNow)

	want := []FeedEntry{
		{At: testNow.Add(-20 * time.Second), Type: "lead", Kind: FeedStarted, Text: "feature/demo"},
		{At: finishedAt, Type: "dev-agent", Kind: FeedFinished, Text: "write tests"},
		{At: started, Type: "dev-agent", Kind: FeedStarted, Text: "write tests"},
	}
	if !reflect.DeepEqual(feed, want) {
		t.Fatalf("feed = %+v, want %+v", feed, want)
	}
}

func TestBuildFeedIgnoresAgentsInactiveForADay(t *testing.T) {
	stale := demoSub("sub-stale", "lead-alice", agentsdomain.StatusFinished, testNow.Add(-48*time.Hour), testNow.Add(-feedWindow-time.Second))
	recent := demoSub("sub-recent", "lead-alice", agentsdomain.StatusRunning, testNow.Add(-time.Hour), testNow.Add(-feedWindow))

	feed := buildFeed([]agentsapp.Summary{stale, recent}, testNow)

	if len(feed) != 1 || feed[0].At != recent.FirstSeen {
		t.Fatalf("feed = %+v, want only the recent started entry", feed)
	}
}

func TestBuildFeedLimitedToMaxEntries(t *testing.T) {
	var agents []agentsapp.Summary
	for index := range maxFeedEntries + 3 {
		id := "sub-" + strconv.Itoa(index)
		agents = append(agents, demoSub(id, "lead-alice", agentsdomain.StatusRunning, testNow.Add(-time.Duration(index)*time.Second), testNow))
	}

	feed := buildFeed(agents, testNow)

	if len(feed) != maxFeedEntries {
		t.Fatalf("feed length = %d, want %d", len(feed), maxFeedEntries)
	}
	if !feed[0].At.Equal(testNow) {
		t.Errorf("newest entry at %v, want %v", feed[0].At, testNow)
	}
}

func TestBuildFeedFallsBackToProjectWhenNoDescriptionTypeOrBranch(t *testing.T) {
	lead := demoLead("lead-proj", agentsdomain.StatusRunning, testNow)
	lead.Description = ""
	lead.AgentType = ""
	lead.Branch = ""
	lead.Project = "linhtinh"

	feed := buildFeed([]agentsapp.Summary{lead}, testNow)

	if len(feed) != 1 || feed[0].Text != "linhtinh" {
		t.Fatalf("feed = %+v, want project fallback 'linhtinh'", feed)
	}
}
