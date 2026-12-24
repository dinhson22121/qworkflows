package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	testUser     = "alice@example.com"
	testProject  = "demo"
	testModel    = "sonnet"
	waitDeadline = 2 * time.Second
	pollInterval = time.Millisecond
)

var errFake = errors.New("fake failure")

type fakeProcess struct {
	mu         sync.Mutex
	events     chan ProcessEvent
	closeOnce  sync.Once
	sent       []string
	responses  []fakeResponse
	inputs     []map[string]any
	sendErr    error
	respondErr error
	closeErr   error
	closed     bool
}

type fakeResponse struct {
	requestID string
	allow     bool
	message   string
}

func newFakeProcess() *fakeProcess {
	return &fakeProcess{events: make(chan ProcessEvent, 100)}
}

func (p *fakeProcess) Send(text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, text)
	return p.sendErr
}

func (p *fakeProcess) Respond(requestID string, allow bool, message string, input map[string]any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.responses = append(p.responses, fakeResponse{requestID, allow, message})
	p.inputs = append(p.inputs, input)
	return p.respondErr
}

func (p *fakeProcess) Events() <-chan ProcessEvent {
	return p.events
}

func (p *fakeProcess) Close() error {
	p.closeOnce.Do(func() { close(p.events) })
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	return p.closeErr
}

func (p *fakeProcess) emit(ev ProcessEvent) {
	p.events <- ev
}

func (p *fakeProcess) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

func (p *fakeProcess) responded() []fakeResponse {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]fakeResponse(nil), p.responses...)
}

func (p *fakeProcess) respondedInput(i int) map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inputs[i]
}

func (p *fakeProcess) sentTexts() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.sent...)
}

type fakeLauncher struct {
	mu    sync.Mutex
	proc  *fakeProcess
	err   error
	gate  chan struct{}
	specs []StartSpec
	ctxs  []context.Context
}

func (l *fakeLauncher) Start(ctx context.Context, spec StartSpec) (Process, error) {
	if l.gate != nil {
		<-l.gate
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.specs = append(l.specs, spec)
	l.ctxs = append(l.ctxs, ctx)
	if l.err != nil {
		return nil, l.err
	}
	return l.proc, nil
}

type fakeAudit struct {
	mu          sync.Mutex
	entries     []domain.AuditEntry
	appendErr   error
	recentErr   error
	partial     bool
	recentLimit int
}

func (a *fakeAudit) Append(entry domain.AuditEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
	return a.appendErr
}

func (a *fakeAudit) Recent(limit int) ([]domain.AuditEntry, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recentLimit = limit
	if a.recentErr != nil {
		return nil, a.recentErr
	}
	return append([]domain.AuditEntry(nil), a.entries...), nil
}

func (a *fakeAudit) RecentFor(user string, limit int) ([]domain.AuditEntry, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recentLimit = limit
	if a.recentErr != nil {
		return nil, false, a.recentErr
	}
	var owned []domain.AuditEntry
	for i := len(a.entries) - 1; i >= 0 && len(owned) < limit; i-- {
		if strings.EqualFold(user, a.entries[i].User) {
			owned = append(owned, a.entries[i])
		}
	}
	return owned, a.partial, nil
}

func (a *fakeAudit) snapshot() []domain.AuditEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]domain.AuditEntry(nil), a.entries...)
}

type harness struct {
	t          *testing.T
	sessions   *Sessions
	proc       *fakeProcess
	launcher   *fakeLauncher
	audit      *fakeAudit
	projectDir string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWithRedactor(t, nil)
}

func newHarnessWithRedactor(t *testing.T, redact Redactor) *harness {
	t.Helper()
	return newHarnessWith(t, redact, fixedClock())
}

func newHarnessWith(t *testing.T, redact Redactor, clock Clock) *harness {
	t.Helper()
	projectDir := filepath.Join(t.TempDir(), testProject)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	projectDir = resolved
	catalog, _ := domain.NewCatalog([]string{projectDir})
	h := &harness{t: t, proc: newFakeProcess(), audit: &fakeAudit{}, projectDir: projectDir}
	h.launcher = &fakeLauncher{proc: h.proc}
	h.sessions = NewSessions(context.Background(), h.launcher, catalog, h.audit, redact, plainLine(redact), sequentialIDs(), clock)
	t.Cleanup(h.sessions.StopAll)
	return h
}

func sequentialIDs() IDGenerator {
	var counter atomic.Int64
	return func() string {
		return "s" + strconv.FormatInt(counter.Add(1), 10)
	}
}

func fixedClock() Clock {
	base := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	var ticks atomic.Int64
	return func() time.Time {
		return base.Add(time.Duration(ticks.Add(1)) * time.Second)
	}
}

func (h *harness) start() SessionInfo {
	h.t.Helper()
	info, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)
	if err != nil {
		h.t.Fatalf("StartLead: %v", err)
	}
	return info
}

func (h *harness) startAndInit() (SessionInfo, Subscription) {
	h.t.Helper()
	info := h.start()
	sub := h.subscribe(info.ID, 0)
	h.proc.emit(ProcessEvent{Kind: ProcInit, SessionID: "cli-1"})
	nextKind(h.t, sub.Live, domain.EventStatus)
	return info, sub
}

func (h *harness) subscribe(id string, afterSeq int64) Subscription {
	h.t.Helper()
	sub, err := SubscribeLead{Sessions: h.sessions}.Execute(testUser, id, afterSeq)
	if err != nil {
		h.t.Fatalf("SubscribeLead: %v", err)
	}
	h.t.Cleanup(sub.Cancel)
	return sub
}

func nextEvent(t *testing.T, live <-chan domain.ChatEvent) domain.ChatEvent {
	t.Helper()
	select {
	case ev, open := <-live:
		if !open {
			t.Fatal("live channel closed unexpectedly")
		}
		return ev
	case <-time.After(waitDeadline):
		t.Fatal("timed out waiting for event")
	}
	return domain.ChatEvent{}
}

func nextKind(t *testing.T, live <-chan domain.ChatEvent, kind domain.EventKind) domain.ChatEvent {
	t.Helper()
	for {
		ev := nextEvent(t, live)
		if ev.Kind == kind {
			return ev
		}
	}
}

func waitFor(t *testing.T, description string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(waitDeadline)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", description)
		}
		time.Sleep(pollInterval)
	}
}

func (h *harness) infoOf(id string) SessionInfo {
	h.t.Helper()
	for _, info := range (ListLeads{Sessions: h.sessions}).Execute(testUser) {
		if info.ID == id {
			return info
		}
	}
	h.t.Fatalf("session %s not listed", id)
	return SessionInfo{}
}

func waitClosed(t *testing.T, live <-chan domain.ChatEvent) {
	t.Helper()
	deadline := time.After(waitDeadline)
	for {
		select {
		case _, open := <-live:
			if !open {
				return
			}
		case <-deadline:
			t.Fatal("subscriber channel not closed")
		}
	}
}

func (h *harness) replayLen(id string) []domain.ChatEvent {
	h.t.Helper()
	sub, err := SubscribeLead{Sessions: h.sessions}.Execute(testUser, id, 0)
	if err != nil {
		h.t.Fatalf("SubscribeLead: %v", err)
	}
	defer sub.Cancel()
	return sub.Replay
}
