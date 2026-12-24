package application

import (
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

func TestEndSessionRevokesSessionIDUntilExpiry(t *testing.T) {
	revocations := newFakeRevocations()
	useCase := NewEndSession(&fakeCodec{decoded: activeOwner()}, fixedClock(loginNow), revocations, NewSessionEnds())

	if err := useCase.Execute("token"); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	if revoked, _ := revocations.IsRevoked("session-1"); !revoked {
		t.Fatal("session id must be revoked after logout")
	}
	if got := revocations.revoked["session-1"]; !got.Equal(loginNow.Add(time.Hour)) {
		t.Fatalf("revoked until = %v, want session expiry", got)
	}
}

func TestEndSessionReportsUnusableToken(t *testing.T) {
	revocations := newFakeRevocations()
	useCase := NewEndSession(&fakeCodec{decodeErr: domain.ErrInvalidSession}, fixedClock(loginNow), revocations, NewSessionEnds())

	err := useCase.Execute("garbage")

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
	if len(revocations.revoked) != 0 {
		t.Fatal("nothing may be revoked for an unusable token")
	}
}

func TestEndSessionReturnsStoreErrorWhenRevocationFails(t *testing.T) {
	revocations := newFakeRevocations()
	revocations.revokeErr = errFake
	useCase := NewEndSession(&fakeCodec{decoded: activeOwner()}, fixedClock(loginNow), revocations, NewSessionEnds())

	err := useCase.Execute("token")

	if !errors.Is(err, domain.ErrSessionStoreUnavailable) || !errors.Is(err, errFake) {
		t.Fatalf("err = %v, want ErrSessionStoreUnavailable wrapping store error", err)
	}
}
