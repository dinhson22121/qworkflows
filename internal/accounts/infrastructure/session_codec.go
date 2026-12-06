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
)

var (
	ErrShortSecret = errors.New("session secret must be at least 32 bytes")

	_ application.SessionCodec = (*HMACSessionCodec)(nil)
)

type HMACSessionCodec struct {
	secret []byte
}

func NewHMACSessionCodec(secret []byte) (*HMACSessionCodec, error) {
	if len(secret) < minSecretBytes {
		return nil, ErrShortSecret
	}
	return &HMACSessionCodec{secret: append([]byte(nil), secret...)}, nil
}

type sessionPayload struct {
	Email     string `json:"e"`
	Name      string `json:"n"`
	ExpiresAt int64  `json:"x"`
}

func (c *HMACSessionCodec) Encode(session domain.Session) (string, error) {
	raw, err := json.Marshal(sessionPayload{Email: session.Email, Name: session.Name, ExpiresAt: session.ExpiresAt.Unix()})
	if err != nil {
		return "", fmt.Errorf("marshal session: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw) + tokenSeparator + base64.RawURLEncoding.EncodeToString(c.sign(raw)), nil
}

func (c *HMACSessionCodec) Decode(token string, now time.Time) (domain.Session, error) {
	parts := strings.Split(token, tokenSeparator)
	if len(parts) != 2 {
		return domain.Session{}, domain.ErrInvalidSession
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[payloadPartIdx])
	if err != nil {
		return domain.Session{}, domain.ErrInvalidSession
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[signaturePartIdx])
	if err != nil || !hmac.Equal(signature, c.sign(raw)) {
		return domain.Session{}, domain.ErrInvalidSession
	}
	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return domain.Session{}, domain.ErrInvalidSession
	}
	session := domain.Session{Email: payload.Email, Name: payload.Name, ExpiresAt: time.Unix(payload.ExpiresAt, 0).UTC()}
	if err := session.CheckActive(now); err != nil {
		return domain.Session{}, err
	}
	return session, nil
}

func (c *HMACSessionCodec) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, c.secret)
	mac.Write(payload)
	return mac.Sum(nil)
}
