package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNewSessionExpiresAfterSessionTTL(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	session := NewSession("session-1", "owner@example.com", "Owner", now)

	if want := now.Add(7 * 24 * time.Hour); !session.ExpiresAt.Equal(want) {
		t.Fatalf("ExpiresAt = %v, want %v", session.ExpiresAt, want)
	}
	if session.ID != "session-1" || session.Email != "owner@example.com" || session.Name != "Owner" {
		t.Fatalf("session identity = %+v", session)
	}
}

func TestNewSessionNormalisesEmailToLowerCase(t *testing.T) {
	session := NewSession("session-1", "  Owner@Example.COM ", "Owner", time.Now())

	if session.Email != "owner@example.com" {
		t.Fatalf("Email = %q, want lower-case trimmed address", session.Email)
	}
}

func TestCheckActiveRejectsSessionAtOrAfterExpiry(t *testing.T) {
	expiry := time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)
	session := Session{ExpiresAt: expiry}

	if err := session.CheckActive(expiry.Add(-time.Second)); err != nil {
		t.Fatalf("session before expiry rejected: %v", err)
	}
	if err := session.CheckActive(expiry); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("session at expiry: err = %v, want ErrSessionExpired", err)
	}
}
