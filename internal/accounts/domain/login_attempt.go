package domain

import (
	"crypto/sha256"
	"encoding/base64"
)

type LoginAttempt struct {
	State        string
	Nonce        string
	CodeVerifier string
}

func (a LoginAttempt) CodeChallenge() string {
	sum := sha256.Sum256([]byte(a.CodeVerifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
