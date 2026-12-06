package infrastructure

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

const (
	minSecretBytes   = 32
	tokenSeparator   = "."
	payloadPartIdx   = 0
	signaturePartIdx = 1
	sessionDomain    = "qw.session.v1"
	loginDomain      = "qw.login.v1"
	domainSeparator  = "\x00"
)

var (
	ErrShortSecret = errors.New("session secret must be at least 32 bytes")

	_ application.SessionCodec      = (*HMACSessionCodec)(nil)
	_ application.LoginAttemptCodec = (*HMACSessionCodec)(nil)
)

type HMACSessionCodec struct {
	secret []byte
	clock  application.Clock
}

func NewHMACSessionCodec(secret []byte, clock application.Clock) (*HMACSessionCodec, error) {
	if len(secret) < minSecretBytes {
		return nil, ErrShortSecret
	}
	return &HMACSessionCodec{secret: append([]byte(nil), secret...), clock: clock}, nil
}

type sessionPayload struct {
	ID        string `json:"i"`
	Email     string `json:"e"`
	Name      string `json:"n"`
	ExpiresAt int64  `json:"x"`
}

type loginPayload struct {
	State     string `json:"s"`
	Nonce     string `json:"n"`
	Verifier  string `json:"v"`
	ExpiresAt int64  `json:"x"`
}

func (c *HMACSessionCodec) Encode(session domain.Session) (string, error) {
	raw, err := json.Marshal(sessionPayload{ID: session.ID, Email: session.Email, Name: session.Name, ExpiresAt: session.ExpiresAt.Unix()})
	if err != nil {
		return "", fmt.Errorf("marshal session: %w", err)
	}
	return c.seal(sessionDomain, raw), nil
}

func (c *HMACSessionCodec) Decode(token string, now time.Time) (domain.Session, error) {
	raw, err := c.open(sessionDomain, token)
	if err != nil {
		return domain.Session{}, err
	}
	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.ID == "" {
		return domain.Session{}, domain.ErrInvalidSession
	}
	session := domain.Session{ID: payload.ID, Email: payload.Email, Name: payload.Name, ExpiresAt: time.Unix(payload.ExpiresAt, 0).UTC()}
	if err := session.CheckActive(now); err != nil {
		return domain.Session{}, err
	}
	return session, nil
}

func (c *HMACSessionCodec) SealLogin(attempt domain.LoginAttempt) (string, error) {
	expiresAt := c.clock().Add(domain.LoginAttemptTTL).Unix()
	raw, err := json.Marshal(loginPayload{State: attempt.State, Nonce: attempt.Nonce, Verifier: attempt.CodeVerifier, ExpiresAt: expiresAt})
	if err != nil {
		return "", fmt.Errorf("marshal login attempt: %w", err)
	}
	return c.seal(loginDomain, raw), nil
}

func (c *HMACSessionCodec) OpenLogin(token string) (domain.LoginAttempt, error) {
	raw, err := c.open(loginDomain, token)
	if err != nil {
		return domain.LoginAttempt{}, err
	}
	var payload loginPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return domain.LoginAttempt{}, domain.ErrInvalidSession
	}
	if !c.clock().Before(time.Unix(payload.ExpiresAt, 0)) {
		return domain.LoginAttempt{}, domain.ErrLoginAttemptExpired
	}
	return domain.LoginAttempt{State: payload.State, Nonce: payload.Nonce, CodeVerifier: payload.Verifier}, nil
}

func (c *HMACSessionCodec) seal(purpose string, payload []byte) string {
	return base64.RawURLEncoding.EncodeToString(payload) + tokenSeparator + base64.RawURLEncoding.EncodeToString(c.sign(purpose, payload))
}

func (c *HMACSessionCodec) open(purpose, token string) ([]byte, error) {
	parts := strings.Split(token, tokenSeparator)
	if len(parts) != 2 {
		return nil, domain.ErrInvalidSession
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[payloadPartIdx])
	if err != nil {
		return nil, domain.ErrInvalidSession
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[signaturePartIdx])
	if err != nil || !hmac.Equal(signature, c.sign(purpose, payload)) {
		return nil, domain.ErrInvalidSession
	}
	return payload, nil
}

func (c *HMACSessionCodec) sign(purpose string, payload []byte) []byte {
	mac := hmac.New(sha256.New, c.secret)
	mac.Write([]byte(purpose + domainSeparator))
	mac.Write(payload)
	return mac.Sum(nil)
}
