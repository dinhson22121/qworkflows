package application

import (
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type StartLogin struct {
	identity IdentityProvider
	tokens   TokenGenerator
}

func NewStartLogin(identity IdentityProvider, tokens TokenGenerator) *StartLogin {
	return &StartLogin{identity: identity, tokens: tokens}
}

func (u *StartLogin) Execute() (string, domain.LoginAttempt, error) {
	state, err := u.tokens.Random()
	if err != nil {
		return "", domain.LoginAttempt{}, fmt.Errorf("new state: %w", err)
	}
	nonce, err := u.tokens.Random()
	if err != nil {
		return "", domain.LoginAttempt{}, fmt.Errorf("new nonce: %w", err)
	}
	verifier, err := u.tokens.Random()
	if err != nil {
		return "", domain.LoginAttempt{}, fmt.Errorf("new code verifier: %w", err)
	}
	attempt := domain.LoginAttempt{State: state, Nonce: nonce, CodeVerifier: verifier}
	return u.identity.AuthCodeURL(state, nonce, attempt.CodeChallenge()), attempt, nil
}
