package domain

import "time"

const SessionTTL = 7 * 24 * time.Hour

type Session struct {
	Email     string
	Name      string
	ExpiresAt time.Time
}

func NewSession(email, name string, now time.Time) Session {
	return Session{Email: email, Name: name, ExpiresAt: now.Add(SessionTTL)}
}

func (s Session) CheckActive(now time.Time) error {
	if !now.Before(s.ExpiresAt) {
		return ErrSessionExpired
	}
	return nil
}
