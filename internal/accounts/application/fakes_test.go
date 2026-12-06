package application

import (
	"context"
	"errors"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

var errFake = errors.New("fake failure")

type fakeIdentity struct {
	claims       IDTokenClaims
	exchangeErr  error
	authURL      string
	exchanged    bool
	gotCode      string
	gotVerifier  string
	gotChallenge string
}

func (f *fakeIdentity) AuthCodeURL(state, nonce, codeChallenge string) string {
	f.gotChallenge = codeChallenge
	return f.authURL + "?state=" + state + "&nonce=" + nonce
}

func (f *fakeIdentity) Exchange(_ context.Context, code, codeVerifier string) (IDTokenClaims, error) {
	f.exchanged = true
	f.gotCode = code
	f.gotVerifier = codeVerifier
	if f.exchangeErr != nil {
		return IDTokenClaims{}, f.exchangeErr
	}
	return f.claims, nil
}

type sequenceTokens struct {
	values []string
	err    error
}

func (s *sequenceTokens) Random() (string, error) {
	if s.err != nil {
		return "", s.err
	}
	value := s.values[0]
	s.values = s.values[1:]
	return value, nil
}

type fakeCodec struct {
	encodeErr error
	decodeErr error
	decoded   domain.Session
	encoded   domain.Session
}

func (f *fakeCodec) Encode(session domain.Session) (string, error) {
	f.encoded = session
	if f.encodeErr != nil {
		return "", f.encodeErr
	}
	return "token-for:" + session.Email, nil
}

func (f *fakeCodec) Decode(_ string, _ time.Time) (domain.Session, error) {
	if f.decodeErr != nil {
		return domain.Session{}, f.decodeErr
	}
	return f.decoded, nil
}

type fakeRevocations struct {
	revoked     map[string]time.Time
	revokeErr   error
	isRevokeErr error
}

func newFakeRevocations() *fakeRevocations {
	return &fakeRevocations{revoked: map[string]time.Time{}}
}

func (f *fakeRevocations) Revoke(sessionID string, expiresAt time.Time) error {
	if f.revokeErr != nil {
		return f.revokeErr
	}
	f.revoked[sessionID] = expiresAt
	return nil
}

func (f *fakeRevocations) IsRevoked(sessionID string) (bool, error) {
	if f.isRevokeErr != nil {
		return false, f.isRevokeErr
	}
	_, ok := f.revoked[sessionID]
	return ok, nil
}

func fixedClock(t time.Time) Clock {
	return func() time.Time { return t }
}
