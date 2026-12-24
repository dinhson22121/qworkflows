package api

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	testStreamTimeout = 2 * time.Second
	neverHeartbeat    = time.Hour
	otherAgentID      = "other"
	goneAgentID       = "gone"
	unknownKind       = application.EventKind("unknown")
)

type openedStream struct {
	resp   *http.Response
	reader *bufio.Reader
	cancel context.CancelFunc
}

func openStream(t *testing.T, deps Deps, target, lastEventID string) openedStream {
	t.Helper()
	srv := httptest.NewServer(newTestHandler(t, deps))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+target, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return openedStream{resp: resp, reader: bufio.NewReader(resp.Body), cancel: cancel}
}

func readFrame(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var lines []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read frame: %v (partial %q)", err, lines)
		}
		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			return strings.Join(lines, "\n")
		}
		lines = append(lines, line)
	}
}

func waitFor(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(testStreamTimeout):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func streamDeps(events *fakeEvents, details map[string]application.AgentDetail) Deps {
	if details == nil {
		details = map[string]application.AgentDetail{testAgentID: testDetail()}
	}
	return Deps{Events: events, Get: fakeGet{details: details}, Heartbeat: neverHeartbeat}
}

func TestEventsReplayThenLiveWithSSEFraming(t *testing.T) {
	events := newFakeEvents(SequencedEvent{ID: 1, Event: application.Event{
		Kind:    application.EventMessage,
		AgentID: testAgentID,
		Message: &domain.Message{Seq: 2, Role: domain.RoleUser, Text: "hi"},
	}})
	s := openStream(t, streamDeps(events, nil), "/api/events", "0")

	if got := s.resp.Header.Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if s.resp.Header.Get("Cache-Control") != "no-cache" || s.resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("missing stream headers: %v", s.resp.Header)
	}
	if got, want := readFrame(t, s.reader), "id: 1\nevent: message\ndata: {\"agentId\":\"agent-1\",\"seq\":2}"; got != want {
		t.Fatalf("replay frame = %q, want %q", got, want)
	}
	events.live <- SequencedEvent{ID: 2, Event: application.Event{Kind: application.EventTokens, AgentID: testAgentID, Summary: testSnapshot()}}
	if got, want := readFrame(t, s.reader), "id: 2\nevent: tokens\ndata: {\"agentId\":\"agent-1\",\"total\":1235}"; got != want {
		t.Fatalf("live frame = %q, want %q", got, want)
	}
}

func TestEventsSkipReplayOnAFirstConnection(t *testing.T) {
	old := SequencedEvent{ID: 1, Event: application.Event{Kind: application.EventTokens, AgentID: testAgentID, Summary: testSnapshot()}}
	events := newFakeEvents(old)
	s := openStream(t, streamDeps(events, nil), "/api/events", "")
	events.live <- SequencedEvent{ID: 2, Event: old.Event}

	if got := readFrame(t, s.reader); !strings.HasPrefix(got, "id: 2\n") {
		t.Fatalf("first frame = %q, want only the live event", got)
	}
}

func TestEventsHonoursLastEventIDHeader(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   int64
	}{
		{name: "absent header replays nothing", header: "", want: application.NoReplay},
		{name: "valid id resumes", header: "7", want: 7},
		{name: "non numeric replays nothing", header: "abc", want: application.NoReplay},
		{name: "negative replays nothing", header: "-3", want: application.NoReplay},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			events := newFakeEvents()
			s := openStream(t, streamDeps(events, nil), "/api/events", tc.header)

			if got := <-events.subscribed; got != tc.want {
				t.Fatalf("subscribed lastEventID = %d, want %d", got, tc.want)
			}
			s.cancel()
		})
	}
}

func TestEventsAgentFilterScopesPayloads(t *testing.T) {
	secretMessage := &domain.Message{Seq: 2, Role: domain.RoleAssistant, Text: "hi " + testSecret}
	events := newFakeEvents(
		SequencedEvent{ID: 1, Event: application.Event{Kind: application.EventMessage, AgentID: otherAgentID,
			Message: &domain.Message{Seq: 1}}},
		SequencedEvent{ID: 2, Event: application.Event{Kind: application.EventMessage, AgentID: testAgentID,
			Message: secretMessage}},
	)
	s := openStream(t, streamDeps(events, nil), "/api/events?agent=agent-1", "0")

	first := readFrame(t, s.reader)
	if !strings.HasPrefix(first, "id: 2\nevent: message\n") {
		t.Fatalf("first frame = %q, want id 2 only", first)
	}
	if strings.Contains(first, testSecret) || !strings.Contains(first, `"text":"hi `) {
		t.Fatalf("message frame not redacted or missing text: %q", first)
	}
	events.live <- SequencedEvent{ID: 3, Event: application.Event{Kind: application.EventTokens, AgentID: otherAgentID, Summary: testSnapshot()}}
	events.live <- SequencedEvent{ID: 4, Event: application.Event{Kind: application.EventAgentChanged, AgentID: testAgentID, Summary: testSnapshot()}}

	want := "id: 4\nevent: agent_changed\ndata: {\"agentId\":\"agent-1\",\"status\":\"running\"," +
		"\"activity\":\"testing\",\"model\":\"claude-opus-4\",\"modelFamily\":\"opus\",\"tokensTotal\":1235,\"epoch\":3}"
	if got := readFrame(t, s.reader); got != want {
		t.Fatalf("agent_changed frame = %q, want %q", got, want)
	}
}

func TestEventsSkipsEventsThatCannotBeRendered(t *testing.T) {
	events := newFakeEvents(
		SequencedEvent{ID: 1, Event: application.Event{Kind: application.EventTokens, AgentID: goneAgentID}},
		SequencedEvent{ID: 2, Event: application.Event{Kind: application.EventMessage, AgentID: testAgentID}},
		SequencedEvent{ID: 3, Event: application.Event{Kind: unknownKind, AgentID: testAgentID}},
		SequencedEvent{ID: 4, Event: application.Event{Kind: application.EventAgentChanged, AgentID: goneAgentID}},
		SequencedEvent{ID: 5, Event: application.Event{Kind: application.EventTokens, AgentID: testAgentID, Summary: testSnapshot()}},
	)
	s := openStream(t, streamDeps(events, nil), "/api/events", "0")

	if got := readFrame(t, s.reader); !strings.HasPrefix(got, "id: 5\nevent: tokens\n") {
		t.Fatalf("first frame = %q, want only id 5", got)
	}
}

func TestEventsReplayPerformsNoAgentLookups(t *testing.T) {
	const buffered = 50
	replay := make([]SequencedEvent, 0, buffered)
	for i := range buffered {
		replay = append(replay, SequencedEvent{ID: int64(i + 1), Event: application.Event{
			Kind:    application.EventTokens,
			AgentID: testAgentID,
			Summary: testSnapshot(),
		}})
	}
	lookups := &atomic.Int64{}
	deps := streamDeps(newFakeEvents(replay...), nil)
	deps.Get = countingGet{calls: lookups}
	s := openStream(t, deps, "/api/events", "0")

	for range buffered {
		readFrame(t, s.reader)
	}

	if got := lookups.Load(); got != 0 {
		t.Fatalf("agent lookups during replay = %d, want 0", got)
	}
}

func testSnapshot() *application.Summary {
	summary := testSummary(testAgentID)
	return &summary
}

type countingGet struct {
	calls *atomic.Int64
}

func (g countingGet) Execute(string, application.MessageQuery, time.Time) (application.AgentDetail, bool) {
	g.calls.Add(1)
	return application.AgentDetail{}, false
}

func TestEventsSendsLeadsChangedOnUnscopedStream(t *testing.T) {
	events := newFakeEvents()
	s := openStream(t, streamDeps(events, nil), "/api/events", "")
	<-events.subscribed
	events.live <- SequencedEvent{ID: 1, Event: application.Event{Kind: application.EventLeadsChanged}}

	if got, want := readFrame(t, s.reader), "id: 1\nevent: leads_changed\ndata: {}"; got != want {
		t.Fatalf("leads_changed frame = %q, want %q", got, want)
	}
}

func TestEventsDropsLeadsChangedOnScopedStream(t *testing.T) {
	events := newFakeEvents()
	s := openStream(t, streamDeps(events, nil), "/api/events?agent=agent-1", "")
	<-events.subscribed
	events.live <- SequencedEvent{ID: 1, Event: application.Event{Kind: application.EventLeadsChanged}}
	events.live <- SequencedEvent{ID: 2, Event: application.Event{Kind: application.EventTokens, AgentID: testAgentID, Summary: testSnapshot()}}

	if got := readFrame(t, s.reader); !strings.HasPrefix(got, "id: 2\n") {
		t.Fatalf("first scoped frame = %q, want only the tokens event", got)
	}
}

func TestEventsRejectsInvalidAgentFilter(t *testing.T) {
	mux := newTestHandler(t, streamDeps(newFakeEvents(), nil))

	rec := get(t, mux, "/api/events?agent=bad%20id")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestEventsSendsHeartbeatWhenIdle(t *testing.T) {
	deps := streamDeps(newFakeEvents(), nil)
	deps.Heartbeat = 10 * time.Millisecond
	s := openStream(t, deps, "/api/events", "")

	if got := readFrame(t, s.reader); got != ": hb" {
		t.Fatalf("heartbeat frame = %q, want comment line", got)
	}
	s.cancel()
}

func TestEventsStopsOnContextCancel(t *testing.T) {
	events := newFakeEvents()
	s := openStream(t, streamDeps(events, nil), "/api/events", "")

	s.cancel()

	waitFor(t, events.cancelled, "subscription cancel after client disconnect")
}

func TestEventsStopsWhenLiveChannelClosed(t *testing.T) {
	events := newFakeEvents()
	s := openStream(t, streamDeps(events, nil), "/api/events", "")

	close(events.live)

	if _, err := io.ReadAll(s.resp.Body); err != nil {
		t.Fatalf("stream did not end cleanly: %v", err)
	}
	waitFor(t, events.cancelled, "subscription cancel after live channel closed")
}
