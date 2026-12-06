package domain

import "time"

const SessionTTL = 7 * 24 * time.Hour

type Session struct {
	ID        string
	Email     string
	Name      string
	ExpiresAt time.Time
}

func NewSession(id, email, name string, now time.Time) Session {
	return Session{ID: id, Email: normalizeEmail(email), Name: name, ExpiresAt: now.Add(SessionTTL)}
}

func (s Session) CheckActive(now time.Time) error {
	if !now.Before(s.ExpiresAt) {
		return ErrSessionExpired
	}
	return nil
}
