package application

import (
	"context"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type IdentityProvider interface {
	AuthCodeURL(state, nonce, codeChallenge string) string
	Exchange(ctx context.Context, code, codeVerifier string) (IDTokenClaims, error)
}

type IDTokenClaims struct {
	Subject       string
	Email         string
	EmailVerified bool
	Name          string
	Nonce         string
}

type SessionCodec interface {
	Encode(session domain.Session) (string, error)
	Decode(token string, now time.Time) (domain.Session, error)
}

type LoginAttemptCodec interface {
	SealLogin(attempt domain.LoginAttempt) (string, error)
	OpenLogin(token string) (domain.LoginAttempt, error)
}

type SessionRevocations interface {
	Revoke(sessionID string, expiresAt time.Time) error
	IsRevoked(sessionID string) (bool, error)
}

type TokenGenerator interface {
	Random() (string, error)
}

type Clock func() time.Time
