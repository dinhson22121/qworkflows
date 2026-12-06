package application

import (
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

func activeOwner() domain.Session {
	return domain.Session{ID: "session-1", Email: "owner@example.com", Name: "Owner", ExpiresAt: loginNow.Add(time.Hour)}
}

func TestCurrentUserReturnsDecodedActiveSession(t *testing.T) {
	active := activeOwner()
	useCase := NewCurrentUser(&fakeCodec{decoded: active}, fixedClock(loginNow), domain.NewAllowlist([]string{"owner@example.com"}), newFakeRevocations())

	session, err := useCase.Execute("token")

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if session != active {
		t.Fatalf("session = %+v, want %+v", session, active)
	}
}

func TestCurrentUserRejectsExpiredSessionEvenIfCodecAcceptsIt(t *testing.T) {
	expired := activeOwner()
	expired.ExpiresAt = loginNow.Add(-time.Second)
	useCase := NewCurrentUser(&fakeCodec{decoded: expired}, fixedClock(loginNow), domain.NewAllowlist([]string{"owner@example.com"}), newFakeRevocations())

	_, err := useCase.Execute("token")

	if !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}
}

func TestCurrentUserPropagatesCodecError(t *testing.T) {
	useCase := NewCurrentUser(&fakeCodec{decodeErr: domain.ErrInvalidSession}, fixedClock(loginNow), domain.NewAllowlist(nil), newFakeRevocations())

	_, err := useCase.Execute("garbage")

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}

func TestCurrentUserRejectsSessionAfterEmailRemovedFromAllowlist(t *testing.T) {
	useCase := NewCurrentUser(&fakeCodec{decoded: activeOwner()}, fixedClock(loginNow), domain.NewAllowlist([]string{"someone@example.com"}), newFakeRevocations())

	_, err := useCase.Execute("token")

	if !errors.Is(err, domain.ErrNotAllowed) {
		t.Fatalf("err = %v, want ErrNotAllowed", err)
	}
}

func TestCurrentUserMatchesAllowlistCaseInsensitively(t *testing.T) {
	session := activeOwner()
	session.Email = "OWNER@Example.com"
	useCase := NewCurrentUser(&fakeCodec{decoded: session}, fixedClock(loginNow), domain.NewAllowlist([]string{"owner@example.com"}), newFakeRevocations())

	if _, err := useCase.Execute("token"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
}

func TestCurrentUserRejectsRevokedSession(t *testing.T) {
	revocations := newFakeRevocations()
	revocations.Revoke("session-1", loginNow.Add(time.Hour))
	useCase := NewCurrentUser(&fakeCodec{decoded: activeOwner()}, fixedClock(loginNow), domain.NewAllowlist([]string{"owner@example.com"}), revocations)

	_, err := useCase.Execute("token")

	if !errors.Is(err, domain.ErrSessionRevoked) {
		t.Fatalf("err = %v, want ErrSessionRevoked", err)
	}
}
