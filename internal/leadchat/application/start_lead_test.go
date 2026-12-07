package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func TestStartLeadValidation(t *testing.T) {
	tests := []struct {
		name    string
		project string
		model   string
		want    error
	}{
		{"unknown project", "nope", testModel, ErrInvalidProject},
		{"empty project", "", testModel, ErrInvalidProject},
		{"model not allowed", testProject, "gpt-9", ErrInvalidModel},
		{"empty model", testProject, "", ErrInvalidModel},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			_, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, tc.project, tc.model)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(h.launcher.specs) != 0 {
				t.Fatal("launcher called for invalid request")
			}
		})
	}
}

func TestStartLeadLaunchesWithProjectSpecAndRootContext(t *testing.T) {
	h := newHarness(t)
	info, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)
	if err != nil {
		t.Fatalf("StartLead: %v", err)
	}

	if len(h.launcher.specs) != 1 || h.launcher.specs[0].Dir != h.projectDir || h.launcher.specs[0].Model != testModel {
		t.Fatalf("spec = %+v", h.launcher.specs)
	}
	if info.ID == "" || info.Project != testProject || info.Dir != h.projectDir || info.State != domain.StateStarting {
		t.Fatalf("info = %+v", info)
	}
	if info.Model != testModel || info.PendingIDs != nil {
		t.Fatalf("info = %+v", info)
	}
}

func TestStartLeadUnsupportedPlatformReleasesSlot(t *testing.T) {
	h := newHarness(t)
	h.launcher.err = ErrUnsupportedPlatform

	_, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)

	if !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("err = %v, want ErrUnsupportedPlatform", err)
	}
	if n := len(h.sessions.snapshot()); n != 0 {
		t.Fatalf("tracked sessions = %d, want slot released", n)
	}
}

func TestStartLeadRejectsCancelledRequestContext(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := StartLead{Sessions: h.sessions}.Execute(ctx, testUser, testProject, testModel)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(h.launcher.specs) != 0 {
		t.Fatal("launcher called for cancelled request")
	}
}

func TestStartLeadRequestContextDoesNotStopSession(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	info, err := StartLead{Sessions: h.sessions}.Execute(ctx, testUser, testProject, testModel)
	if err != nil {
		t.Fatalf("StartLead: %v", err)
	}

	cancel()

	if h.launcher.ctxs[0].Err() != nil {
		t.Fatal("launcher context cancelled with request context")
	}
	if got := h.sessions.byID[info.ID].isStopped(); got {
		t.Fatal("session stopped by request cancellation")
	}
}

func TestStartLeadLauncherFailureReleasesSlot(t *testing.T) {
	h := newHarness(t)
	h.launcher.err = errFake

	_, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)

	if !errors.Is(err, errFake) {
		t.Fatalf("err = %v, want wrapped errFake", err)
	}
	if len(h.sessions.snapshot()) != 0 {
		t.Fatal("failed session still registered")
	}
}

func TestStartLeadEnforcesMaxSessions(t *testing.T) {
	h := newHarness(t)
	for range MaxSessions {
		h.start()
	}

	_, err := StartLead{Sessions: h.sessions}.Execute(context.Background(), testUser, testProject, testModel)
	if !errors.Is(err, ErrTooManySessions) {
		t.Fatalf("err = %v, want ErrTooManySessions", err)
	}
}

func TestStartLeadStoppedSessionsDoNotCountTowardLimit(t *testing.T) {
	h := newHarness(t)
	first := h.start()
	for range MaxSessions - 1 {
		h.start()
	}
	if err := (StopLead{Sessions: h.sessions}).Execute(testUser, first.ID); err != nil {
		t.Fatalf("StopLead: %v", err)
	}

	if _, err := (StartLead{Sessions: h.sessions}).Execute(context.Background(), testUser, testProject, testModel); err != nil {
		t.Fatalf("StartLead after stop: %v", err)
	}
}
