package infrastructure

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

var (
	codecSecret = []byte("0123456789abcdef0123456789abcdef")
	codecNow    = time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
)

func newTestCodec(t *testing.T) *HMACSessionCodec {
	t.Helper()
	codec, err := NewHMACSessionCodec(codecSecret)
	if err != nil {
		t.Fatalf("NewHMACSessionCodec() error = %v", err)
	}
	return codec
}

func activeSession() domain.Session {
	return domain.Session{Email: "owner@example.com", Name: "Owner", ExpiresAt: codecNow.Add(domain.SessionTTL)}
}

func TestHMACSessionCodecRoundTripPreservesSession(t *testing.T) {
	codec := newTestCodec(t)
	session := activeSession()

	token, err := codec.Encode(session)
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}
	decoded, err := codec.Decode(token, codecNow)

	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if decoded.Email != session.Email || decoded.Name != session.Name || !decoded.ExpiresAt.Equal(session.ExpiresAt) {
		t.Fatalf("decoded = %+v, want %+v", decoded, session)
	}
}

func TestHMACSessionCodecRejectsTamperedSignature(t *testing.T) {
	codec := newTestCodec(t)
	token, _ := codec.Encode(activeSession())
	tampered := token[:len(token)-1] + flipLastChar(token[len(token)-1])

	_, err := codec.Decode(tampered, codecNow)

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}

func TestHMACSessionCodecRejectsPayloadSwappedUnderOriginalSignature(t *testing.T) {
	codec := newTestCodec(t)
	token, _ := codec.Encode(activeSession())
	signature := strings.Split(token, tokenSeparator)[1]
	forgedPayload, _ := json.Marshal(sessionPayload{Email: "attacker@example.com", ExpiresAt: codecNow.Add(time.Hour).Unix()})
	forged := base64.RawURLEncoding.EncodeToString(forgedPayload) + tokenSeparator + signature

	_, err := codec.Decode(forged, codecNow)

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}

func TestHMACSessionCodecRejectsExpiredSession(t *testing.T) {
	codec := newTestCodec(t)
	token, _ := codec.Encode(activeSession())

	_, err := codec.Decode(token, codecNow.Add(domain.SessionTTL))

	if !errors.Is(err, domain.ErrSessionExpired) {
		t.Fatalf("err = %v, want ErrSessionExpired", err)
	}
}

func TestHMACSessionCodecRejectsSecretWithFewerThan32Bytes(t *testing.T) {
	if _, err := NewHMACSessionCodec(make([]byte, minSecretBytes-1)); !errors.Is(err, ErrShortSecret) {
		t.Fatalf("err = %v, want ErrShortSecret", err)
	}
	if _, err := NewHMACSessionCodec(make([]byte, minSecretBytes)); err != nil {
		t.Fatalf("32-byte secret rejected: %v", err)
	}
}

func TestHMACSessionCodecRejectsMalformedTokens(t *testing.T) {
	codec := newTestCodec(t)
	badJSONPayload := base64.RawURLEncoding.EncodeToString([]byte("{not json"))
	badJSONToken := badJSONPayload + tokenSeparator + base64.RawURLEncoding.EncodeToString(codec.sign([]byte("{not json")))
	tests := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "no separator", token: "abc"},
		{name: "too many separators", token: "a.b.c"},
		{name: "payload not base64", token: "!!.abc"},
		{name: "signature not base64", token: base64.RawURLEncoding.EncodeToString([]byte("{}")) + ".!!"},
		{name: "signed payload is not json", token: badJSONToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := codec.Decode(tt.token, codecNow)

			if !errors.Is(err, domain.ErrInvalidSession) {
				t.Fatalf("err = %v, want ErrInvalidSession", err)
			}
		})
	}
}

func flipLastChar(c byte) string {
	if c == 'A' {
		return "B"
	}
	return "A"
}
