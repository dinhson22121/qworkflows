package application

import "github.com/dinhson22121/qworkflows/internal/accounts/domain"

type CurrentUser struct {
	codec       SessionCodec
	clock       Clock
	allowlist   domain.Allowlist
	revocations SessionRevocations
}

func NewCurrentUser(codec SessionCodec, clock Clock, allowlist domain.Allowlist, revocations SessionRevocations) *CurrentUser {
	return &CurrentUser{codec: codec, clock: clock, allowlist: allowlist, revocations: revocations}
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
		return domain.Session{}, domain.NotAllowedError{Email: session.Email}
	}
	if u.revocations.IsRevoked(session.ID) {
		return domain.Session{}, domain.ErrSessionRevoked
	}
	return session, nil
}
