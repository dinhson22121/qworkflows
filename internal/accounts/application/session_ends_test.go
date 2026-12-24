package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

const endWait = 2 * time.Second

func awaitDone(t *testing.T, ctx context.Context, what string) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(endWait):
		t.Fatalf("%s: scope still alive", what)
	}
}

func openScope(t *testing.T, current *CurrentUser, session domain.Session) (context.Context, func()) {
	t.Helper()
	ctx, release, err := current.Scope(context.Background(), session)
	if err != nil {
		t.Fatalf("Scope() error = %v", err)
	}
	return ctx, release
}

func TestSessionScopeEndsWhenTheSessionIsEnded(t *testing.T) {
	ends := NewSessionEnds()
	codec := &fakeCodec{decoded: activeOwner()}
	revocations := newFakeRevocations()
	allowlist := domain.NewAllowlist([]string{"owner@example.com"})
	current := NewCurrentUser(codec, fixedClock(loginNow), allowlist, revocations, ends)
	scope, release := openScope(t, current, activeOwner())
	defer release()

	if err := NewEndSession(codec, fixedClock(loginNow), revocations, ends).Execute("token"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	awaitDone(t, scope, "after logout")
}

func TestSessionScopeEndsOnlyForTheEndedSession(t *testing.T) {
	ends := NewSessionEnds()
	ended := domain.Session{ID: "ended", Email: "a@example.com", ExpiresAt: time.Now().Add(time.Hour)}
	other := domain.Session{ID: "other", Email: "a@example.com", ExpiresAt: time.Now().Add(time.Hour)}
	otherScope, releaseOther := ends.Scope(context.Background(), other)
	defer releaseOther()
	endedScope, releaseEnded := ends.Scope(context.Background(), ended)
	defer releaseEnded()

	ends.End(ended.ID)

	awaitDone(t, endedScope, "ended session")
	if otherScope.Err() != nil {
		t.Fatal("another session's scope was cancelled")
	}
}

func TestSessionScopeEndsAtExpiry(t *testing.T) {
	session := domain.Session{ID: "soon", Email: "a@example.com", ExpiresAt: time.Now().Add(20 * time.Millisecond)}
	scope, release := NewSessionEnds().Scope(context.Background(), session)
	defer release()

	awaitDone(t, scope, "at expiry")
}

func TestSessionScopeRefusesARevocationBetweenTheChecks(t *testing.T) {
	ends := NewSessionEnds()
	codec := &fakeCodec{decoded: activeOwner()}
	revocations := newFakeRevocations()
	allowlist := domain.NewAllowlist([]string{"owner@example.com"})
	current := NewCurrentUser(codec, fixedClock(loginNow), allowlist, revocations, ends)
	if _, err := current.Execute("token"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if err := NewEndSession(codec, fixedClock(loginNow), revocations, ends).Execute("token"); err != nil {
		t.Fatalf("logout error = %v", err)
	}

	_, release, err := current.Scope(context.Background(), activeOwner())

	if !errors.Is(err, domain.ErrSessionRevoked) || release != nil {
		t.Fatalf("Scope() = release %v, err %v; want ErrSessionRevoked", release != nil, err)
	}
	if ends.tracked() != 0 {
		t.Fatalf("tracked = %d after a refused scope, want 0", ends.tracked())
	}
}

func TestSessionScopeReleaseDropsItsEntry(t *testing.T) {
	ends := NewSessionEnds()
	revocations := newFakeRevocations()
	current := NewCurrentUser(&fakeCodec{}, fixedClock(loginNow), domain.NewAllowlist(nil), revocations, ends)
	scope, release := openScope(t, current, domain.Session{ID: "req", ExpiresAt: time.Now().Add(time.Hour)})

	release()

	if ends.tracked() != 0 {
		t.Fatalf("tracked = %d after release, want 0", ends.tracked())
	}
	if scope.Err() == nil {
		t.Fatal("release did not cancel the scope")
	}
}
