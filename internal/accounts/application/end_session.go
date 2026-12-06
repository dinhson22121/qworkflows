package application

import (
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type EndSession struct {
	codec       SessionCodec
	clock       Clock
	revocations SessionRevocations
}

func NewEndSession(codec SessionCodec, clock Clock, revocations SessionRevocations) *EndSession {
	return &EndSession{codec: codec, clock: clock, revocations: revocations}
}

func (u *EndSession) Execute(token string) error {
	session, err := u.codec.Decode(token, u.clock())
	if err != nil {
		return err
	}
	if err := u.revocations.Revoke(session.ID, session.ExpiresAt); err != nil {
		return fmt.Errorf("%w: %w", domain.ErrSessionStoreUnavailable, err)
	}
	return nil
}
