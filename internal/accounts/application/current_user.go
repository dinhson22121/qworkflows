package application

import "github.com/dinhson22121/qworkflows/internal/accounts/domain"

type CurrentUser struct {
	codec SessionCodec
	clock Clock
}

func NewCurrentUser(codec SessionCodec, clock Clock) *CurrentUser {
	return &CurrentUser{codec: codec, clock: clock}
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
	return session, nil
}
