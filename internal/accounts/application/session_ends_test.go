package application

import (
	"context"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

const endWait = 2 * time.Second

func testEnds() *SessionEnds {
	return NewSessionEnds(time.Hour)
}

func awaitDone(t *testing.T, ctx context.Context, what string) {
	t.Helper()
	select {
	case <-ctx.Done():
	case <-time.After(endWait):
		t.Fatalf("%s: scope still alive", what)
	}
}

func TestSessionScopeEndsWhenTheSessionIsEnded(t *testing.T) {
	ends := testEnds()
	codec := &fakeCodec{decoded: activeOwner()}
	revocations := newFakeRevocations()
	current := NewCurrentUser(codec, fixedClock(loginNow), domain.NewAllowlist([]string{"owner@example.com"}), revocations, ends)
	scope := current.Scope(context.Background(), activeOwner())

	if err := NewEndSession(codec, fixedClock(loginNow), revocations, ends).Execute("token"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	awaitDone(t, scope, "after logout")
}

func TestSessionScopeEndsOnlyForTheEndedSession(t *testing.T) {
	ends := testEnds()
	ended := domain.Session{ID: "ended", Email: "a@example.com", ExpiresAt: time.Now().Add(time.Hour)}
	other := domain.Session{ID: "other", Email: "a@example.com", ExpiresAt: time.Now().Add(time.Hour)}
	otherScope := ends.Scope(context.Background(), other, always)
	endedScope := ends.Scope(context.Background(), ended, always)

	ends.End(ended.ID)

	awaitDone(t, endedScope, "ended session")
	if otherScope.Err() != nil {
		t.Fatal("another session's scope was cancelled")
	}
}

func TestSessionScopeEndsAtExpiry(t *testing.T) {
	session := domain.Session{ID: "soon", Email: "a@example.com", ExpiresAt: time.Now().Add(20 * time.Millisecond)}

	scope := testEnds().Scope(context.Background(), session, always)

	awaitDone(t, scope, "at expiry")
}

func TestSessionScopeEndsWhenEmailLeavesAllowlist(t *testing.T) {
	ends := NewSessionEnds(5 * time.Millisecond)
	session := domain.Session{ID: "removed", Email: "a@example.com", ExpiresAt: time.Now().Add(time.Hour)}

	scope := ends.Scope(context.Background(), session, func() bool { return false })

	awaitDone(t, scope, "after allowlist removal")
}

func TestSessionScopeReleasesItsEntryWhenRequestEnds(t *testing.T) {
	ends := testEnds()
	request, finish := context.WithCancel(context.Background())
	ends.Scope(request, domain.Session{ID: "req", ExpiresAt: time.Now().Add(time.Hour)}, always)

	finish()

	deadline := time.Now().Add(endWait)
	for ends.tracked() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("tracked scopes = %d after the request ended, want 0", ends.tracked())
		}
		time.Sleep(time.Millisecond)
	}
}

func always() bool { return true }
