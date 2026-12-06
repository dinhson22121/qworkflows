package application

import (
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

func TestCurrentUserReturnsDecodedActiveSession(t *testing.T) {
	active := domain.Session{Email: "owner@example.com", Name: "Owner", ExpiresAt: loginNow.Add(time.Hour)}
	useCase := NewCurrentUser(&fakeCodec{decoded: active}, fixedClock(loginNow))

	session, err := useCase.Execute("token")

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if session != active {
		t.Fatalf("session = %+v, want %+v", session, active)
	}
}

func TestCurrentUserRejectsExpiredSessionEvenIfCodecAcceptsIt(t *testing.T) {
	expired := domain.Session{Email: "owner@example.com", ExpiresAt: loginNow.Add(-time.Second)}
	useCase := NewCurrentUser(&fakeCodec{decoded: expired}, fixedClock(loginNow))

	_, err := useCase.Execute("token")

	if !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}
}

func TestCurrentUserPropagatesCodecError(t *testing.T) {
	useCase := NewCurrentUser(&fakeCodec{decodeErr: domain.ErrInvalidSession}, fixedClock(loginNow))

	_, err := useCase.Execute("garbage")

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}
