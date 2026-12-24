package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

type CurrentUser struct {
	codec       SessionCodec
	clock       Clock
	allowlist   domain.Allowlist
	revocations SessionRevocations
	ends        *SessionEnds
}

func NewCurrentUser(codec SessionCodec, clock Clock, allowlist domain.Allowlist, revocations SessionRevocations, ends *SessionEnds) *CurrentUser {
	return &CurrentUser{codec: codec, clock: clock, allowlist: allowlist, revocations: revocations, ends: ends}
}

func (u *CurrentUser) Scope(parent context.Context, session domain.Session) (context.Context, func(), error) {
	ctx, release := u.ends.Scope(parent, session)
	revoked, err := u.revocations.IsRevoked(session.ID)
	if err != nil {
		release()
		return nil, nil, fmt.Errorf("%w: %w", domain.ErrSessionStoreUnavailable, err)
	}
	if revoked {
		release()
		return nil, nil, domain.ErrSessionRevoked
	}
	return ctx, release, nil
}

func (u *CurrentUser) Execute(token string) (domain.Session, error) {
	now := u.clock()
	session, err := u.codec.Decode(token, now)
	if err != nil {
		return domain.Session{}, err
	}
	if err := session.CheckActive(now); err != nil {
		return domain.Session{}, err
	}
	if !u.allowlist.Allows(session.Email) {
		u.revokeRemoved(session)
		return domain.Session{}, domain.NotAllowedError{Email: session.Email}
	}
	revoked, err := u.revocations.IsRevoked(session.ID)
	if err != nil {
		return domain.Session{}, fmt.Errorf("%w: %w", domain.ErrSessionStoreUnavailable, err)
	}
	if revoked {
		return domain.Session{}, domain.ErrSessionRevoked
	}
	return session, nil
}

func (u *CurrentUser) revokeRemoved(session domain.Session) {
	if err := u.revocations.Revoke(session.ID, session.ExpiresAt); err != nil {
		slog.Error("revoke session of email removed from allowlist", "err", err)
	}
	u.ends.End(session.ID)
}
