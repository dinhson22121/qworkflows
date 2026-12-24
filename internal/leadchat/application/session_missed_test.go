package application

import (
	"context"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestSubscribeMissedIsSetOnlyWhenEvictedEventsAreAfterTheClientsSeq(t *testing.T) {
	sess := newSession(context.Background(), "lead-1", testUser, domain.Project{}, testModel, time.Now)
	for seq := int64(1); seq <= EventHistory+5; seq++ {
		sess.record(domain.ChatEvent{Seq: seq, Kind: domain.EventUser})
	}

	cases := []struct {
		name  string
		after int64
		want  bool
	}{
		{name: "from the start", after: 0, want: true},
		{name: "inside the evicted range", after: 4, want: true},
		{name: "exactly at the last evicted seq", after: 5, want: false},
		{name: "past the evicted range", after: 6, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sub := sess.subscribe(tc.after)
			if sub.Missed != tc.want {
				t.Fatalf("Missed = %v, want %v", sub.Missed, tc.want)
			}
		})
	}
}

func TestSubscribeIsNotMissedWhenDeltasWereSupersededByTheMessage(t *testing.T) {
	sess := newSession(context.Background(), "lead-2", testUser, domain.Project{}, testModel, time.Now)
	sess.record(domain.ChatEvent{Seq: 1, Kind: domain.EventAssistantDelta, Text: "a"})
	sess.record(domain.ChatEvent{Seq: 2, Kind: domain.EventAssistantDelta, Text: "b"})
	sess.record(domain.ChatEvent{Seq: 3, Kind: domain.EventAssistant, Text: "ab"})

	sub := sess.subscribe(0)

	if sub.Missed {
		t.Fatal("superseded deltas were reported as missed")
	}
	if len(sub.Replay) != 1 || sub.Replay[0].Seq != 3 {
		t.Fatalf("replay = %+v", sub.Replay)
	}
}
