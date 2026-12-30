package application

import (
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestStopLeadIsIdempotentAndClosesProcess(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	stop := StopLead{Sessions: h.sessions}

	if err := stop.Execute(testUser, info.ID); err != nil {
		t.Fatalf("first stop: %v", err)
	}
	if err := stop.Execute(testUser, info.ID); err != nil {
		t.Fatalf("second stop: %v", err)
	}

	waitClosed(t, sub.Live)
	if !h.proc.isClosed() {
		t.Fatal("process not closed")
	}
	if got := h.infoOf(info.ID).State; got != domain.StateStopped {
		t.Fatalf("state = %s", got)
	}
	if n := countStatus(h.replayLen(info.ID), string(domain.StateStopped)); n != 1 {
		t.Fatalf("stopped status events = %d, want 1", n)
	}
}

func TestStopLeadUnknownSession(t *testing.T) {
	h := newHarness(t)

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestStopAllStopsEverySessionAndReleasesGoroutines(t *testing.T) {
	h := newHarness(t)
	baseline := runtime.NumGoroutine()
	for range 3 {
		h.start()
	}

	h.sessions.StopAll()

	for _, info := range (ListLeads{Sessions: h.sessions}).Execute(testUser) {
		if info.State != domain.StateStopped {
			t.Fatalf("session %s state = %s", info.ID, info.State)
		}
	}
	waitFor(t, "goroutines released", func() bool { return runtime.NumGoroutine() <= baseline })
}

func TestStopAllIsIdempotent(t *testing.T) {
	h := newHarness(t)
	h.start()

	h.sessions.StopAll()
	h.sessions.StopAll()

	if !h.proc.isClosed() {
		t.Fatal("process not closed")
	}
}

func TestStopAllCancelsPendingAsSystem(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	h.sessions.StopAll()

	entries := h.audit.snapshot()
	if len(entries) != 1 || entries[0].Outcome != domain.AuditCancelled || entries[0].By != bySystem || entries[0].User != testUser {
		t.Fatalf("audit = %+v", entries)
	}
}

func countStatus(events []domain.ChatEvent, text string) int {
	return countEvents(events, domain.EventStatus, text)
}

func countEvents(events []domain.ChatEvent, kind domain.EventKind, text string) int {
	count := 0
	for _, ev := range events {
		if ev.Kind == kind && ev.Text == text {
			count++
		}
	}
	return count
}

func TestManagedCLISessionIDsListsEverySessionWithAnID(t *testing.T) {
	h := newHarness(t)
	h.startAndInit()

	ids := h.sessions.ManagedCLISessionIDs()

	if len(ids) != 1 || !ids["cli-1"] {
		t.Fatalf("ManagedCLISessionIDs = %v", ids)
	}
}

func TestStoppedCLISessionIDsListsStoppedLeadsWithStopTime(t *testing.T) {
	clock := newManualClock()
	h := newHarnessWith(t, nil, clock.Now)
	info, _ := h.startAndInit()
	clock.Advance(time.Minute)
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, info.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	stopped := h.sessions.StoppedCLISessionIDs()

	if len(stopped) != 1 || !stopped["cli-1"].Equal(clock.Now()) {
		t.Fatalf("StoppedCLISessionIDs = %v, want only cli-1 at the stop time", stopped)
	}
}
