package api

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

type fakeReading struct {
	status application.ReadingStatus
}

func (f fakeReading) Status() application.ReadingStatus { return f.status }

func TestEventsSendsActiveReadingProgressOnConnectAndLiveUpdates(t *testing.T) {
	events := newFakeEvents()
	deps := streamDeps(events, nil)
	deps.Reading = fakeReading{status: application.ReadingStatus{Active: true, Percent: 35}}

	s := openStream(t, deps, "/api/events", "")

	wantInitial := "event: reading_progress\ndata: {\"active\":true,\"percent\":35}"
	if got := readFrame(t, s.reader); got != wantInitial {
		t.Fatalf("initial frame = %q, want %q", got, wantInitial)
	}

	events.live <- SequencedEvent{
		ID: 1,
		Event: application.Event{
			Kind:    application.EventReadingProgress,
			Reading: &application.ReadingStatus{Active: false, Percent: 100},
		},
	}

	wantLive := "id: 1\nevent: reading_progress\ndata: {\"active\":false,\"percent\":100}"
	if got := readFrame(t, s.reader); got != wantLive {
		t.Fatalf("live frame = %q, want %q", got, wantLive)
	}
}
