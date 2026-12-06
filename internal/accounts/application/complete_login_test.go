package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

var (
	loginNow    = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	testAttempt = domain.LoginAttempt{State: "state-1", Nonce: "nonce-1", CodeVerifier: "verifier-1"}
)

func validClaims() IDTokenClaims {
	return IDTokenClaims{Subject: "sub-1", Email: "Owner@Example.com", EmailVerified: true, Name: "Owner", Nonce: "nonce-1"}
}

func newCompleteLogin(identity *fakeIdentity, codec *fakeCodec, allowed ...string) *CompleteLogin {
	return NewCompleteLogin(identity, domain.NewAllowlist(allowed), codec, fixedClock(loginNow), &sequenceTokens{values: []string{"session-1"}})
}

func TestCompleteLoginIssuesSessionForAllowlistedVerifiedEmail(t *testing.T) {
	identity := &fakeIdentity{claims: validClaims()}
	codec := &fakeCodec{}
	useCase := newCompleteLogin(identity, codec, "owner@example.com")

	token, session, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if token != "token-for:owner@example.com" {
		t.Fatalf("token = %q", token)
	}
	if session.ID != "session-1" || session.Email != "owner@example.com" || session.Name != "Owner" {
		t.Fatalf("session = %+v", session)
	}
	if want := loginNow.Add(domain.SessionTTL); !session.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", session.ExpiresAt, want)
	}
	if identity.gotCode != "code-1" || identity.gotVerifier != "verifier-1" {
		t.Fatalf("exchange got code=%q verifier=%q", identity.gotCode, identity.gotVerifier)
	}
}

func TestCompleteLoginRejectsStateMismatchBeforeExchange(t *testing.T) {
	identity := &fakeIdentity{claims: validClaims()}
	useCase := newCompleteLogin(identity, &fakeCodec{}, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), testAttempt, "forged-state", "code-1")

	if !errors.Is(err, domain.ErrStateMismatch) {
		t.Fatalf("err = %v, want ErrStateMismatch", err)
	}
	if identity.exchanged {
		t.Fatal("code must not be exchanged when state does not match")
	}
}

func TestCompleteLoginRejectsEmptyAttemptState(t *testing.T) {
	useCase := newCompleteLogin(&fakeIdentity{claims: validClaims()}, &fakeCodec{}, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), domain.LoginAttempt{Nonce: "nonce-1"}, "", "code-1")

	if !errors.Is(err, domain.ErrStateMismatch) {
		t.Fatalf("err = %v, want ErrStateMismatch", err)
	}
}

func TestCompleteLoginWrapsExchangeFailure(t *testing.T) {
	identity := &fakeIdentity{exchangeErr: errFake}
	useCase := newCompleteLogin(identity, &fakeCodec{}, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	if !errors.Is(err, errFake) {
		t.Fatalf("err = %v, want wrapped errFake", err)
	}
}

func TestCompleteLoginRejectsNonceMismatch(t *testing.T) {
	claims := validClaims()
	claims.Nonce = "other-nonce"
	useCase := newCompleteLogin(&fakeIdentity{claims: claims}, &fakeCodec{}, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	if !errors.Is(err, domain.ErrNonceMismatch) {
		t.Fatalf("err = %v, want ErrNonceMismatch", err)
	}
}

func TestCompleteLoginRejectsUnverifiedEmail(t *testing.T) {
	claims := validClaims()
	claims.EmailVerified = false
	useCase := newCompleteLogin(&fakeIdentity{claims: claims}, &fakeCodec{}, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	if !errors.Is(err, domain.ErrEmailUnverified) {
		t.Fatalf("err = %v, want ErrEmailUnverified", err)
	}
}

func TestCompleteLoginReturnsNotAllowedWithEmailForUnknownAccount(t *testing.T) {
	claims := validClaims()
	claims.Email = "stranger@example.com"
	codec := &fakeCodec{}
	useCase := newCompleteLogin(&fakeIdentity{claims: claims}, codec, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	var notAllowed domain.NotAllowedError
	if !errors.As(err, &notAllowed) || notAllowed.Email != "stranger@example.com" {
		t.Fatalf("err = %v, want NotAllowedError carrying the email", err)
	}
	if codec.encoded.Email != "" {
		t.Fatal("no session may be encoded for a non-allowlisted email")
	}
}

func TestCompleteLoginWrapsSessionIDGenerationFailure(t *testing.T) {
	useCase := NewCompleteLogin(&fakeIdentity{claims: validClaims()}, domain.NewAllowlist([]string{"owner@example.com"}), &fakeCodec{}, fixedClock(loginNow), &sequenceTokens{err: errFake})

	_, _, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	if err == nil {
		t.Fatal("Execute() error = nil, want session id failure")
	}
}

func TestCompleteLoginWrapsSessionEncodeFailure(t *testing.T) {
	useCase := newCompleteLogin(&fakeIdentity{claims: validClaims()}, &fakeCodec{encodeErr: errFake}, "owner@example.com")

	_, _, err := useCase.Execute(context.Background(), testAttempt, "state-1", "code-1")

	if !errors.Is(err, errFake) {
		t.Fatalf("err = %v, want wrapped errFake", err)
	}
}
