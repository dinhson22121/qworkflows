package application

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func startWithGatedLaunch(t *testing.T) (*harness, string, func(), <-chan error) {
	t.Helper()
	h := newHarness(t)
	gate := make(chan struct{})
	h.launcher.gate = gate
	release := sync.OnceFunc(func() { close(gate) })
	t.Cleanup(release)
	started := make(chan error, 1)
	go func() {
		_, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)
		started <- err
	}()
	waitFor(t, "reserved session", func() bool { return len(h.sessions.snapshot()) == 1 })
	return h, h.sessions.snapshot()[0].id, release, started
}

func TestSendMessageDuringLaunchReturnsLeadNotReady(t *testing.T) {
	h, id, release, started := startWithGatedLaunch(t)

	err := (SendMessage{Sessions: h.sessions}).Execute(testUser, id, "hi")

	if !errors.Is(err, ErrLeadNotReady) {
		t.Fatalf("SendMessage err = %v, want ErrLeadNotReady", err)
	}
	if replay := h.replayLen(id); len(replay) != 0 {
		t.Fatalf("replay = %+v, want no user event recorded", replay)
	}
	release()
	if err := <-started; err != nil {
		t.Fatalf("StartLead: %v", err)
	}
}

func TestRespondDuringLaunchReturnsLeadNotReady(t *testing.T) {
	h, id, release, started := startWithGatedLaunch(t)
	sess, err := h.sessions.lookup(id)
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}

	if err := h.sessions.respond(sess, &permissionRequest{id: "r1"}, true, ""); !errors.Is(err, ErrLeadNotReady) {
		t.Fatalf("respond err = %v, want ErrLeadNotReady", err)
	}
	release()
	if err := <-started; err != nil {
		t.Fatalf("StartLead: %v", err)
	}
}

func TestStopDuringLaunchDoesNotTouchMissingProcess(t *testing.T) {
	h, id, release, started := startWithGatedLaunch(t)

	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, id); err != nil {
		t.Fatalf("StopLead during launch: %v", err)
	}
	h.sessions.StopAll()
	release()

	if err := <-started; !errors.Is(err, ErrSessionStopped) {
		t.Fatalf("StartLead err = %v, want ErrSessionStopped", err)
	}
	if !h.proc.isClosed() {
		t.Fatal("process launched after stop was not closed")
	}
}
