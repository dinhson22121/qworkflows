package domain

import "errors"

var (
	ErrNotAllowed      = errors.New("email is not on the allowlist")
	ErrEmailUnverified = errors.New("email is not verified")
	ErrStateMismatch   = errors.New("login state mismatch")
	ErrNonceMismatch   = errors.New("login nonce mismatch")
	ErrSessionExpired  = errors.New("session expired")
	ErrInvalidSession  = errors.New("invalid session")
	ErrSessionRevoked  = errors.New("session revoked")

	ErrSessionStoreUnavailable = errors.New("session store unavailable")
	ErrLoginAttemptExpired     = errors.New("login attempt expired")
)

type NotAllowedError struct {
	Email string
}

func (e NotAllowedError) Error() string {
	return ErrNotAllowed.Error()
}

func (e NotAllowedError) Is(target error) bool {
	return target == ErrNotAllowed
}
