package application

import (
	"context"
	"crypto/subtle"
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type CompleteLogin struct {
	identity  IdentityProvider
	allowlist domain.Allowlist
	codec     SessionCodec
	clock     Clock
	tokens    TokenGenerator
}

func NewCompleteLogin(identity IdentityProvider, allowlist domain.Allowlist, codec SessionCodec, clock Clock, tokens TokenGenerator) *CompleteLogin {
	return &CompleteLogin{identity: identity, allowlist: allowlist, codec: codec, clock: clock, tokens: tokens}
}

func (u *CompleteLogin) Execute(ctx context.Context, attempt domain.LoginAttempt, state, code string) (string, domain.Session, error) {
	if !sameSecret(attempt.State, state) {
		return "", domain.Session{}, domain.ErrStateMismatch
	}
	claims, err := u.identity.Exchange(ctx, code, attempt.CodeVerifier)
	if err != nil {
		return "", domain.Session{}, fmt.Errorf("exchange authorization code: %w", err)
	}
	if !sameSecret(attempt.Nonce, claims.Nonce) {
		return "", domain.Session{}, domain.ErrNonceMismatch
	}
	if !claims.EmailVerified {
		return "", domain.Session{}, domain.ErrEmailUnverified
	}
	if !u.allowlist.Allows(claims.Email) {
		return "", domain.Session{}, domain.NotAllowedError{Email: claims.Email}
	}
	sessionID, err := u.tokens.Random()
	if err != nil {
		return "", domain.Session{}, fmt.Errorf("new session id: %w", err)
	}
	session := domain.NewSession(sessionID, claims.Email, claims.Name, u.clock())
	token, err := u.codec.Encode(session)
	if err != nil {
		return "", domain.Session{}, fmt.Errorf("encode session: %w", err)
	}
	return token, session, nil
}

func sameSecret(want, got string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}
