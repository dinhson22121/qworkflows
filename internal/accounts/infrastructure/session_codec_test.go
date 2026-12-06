package infrastructure

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

var (
	codecSecret = []byte(strings.Repeat("k", minSecretBytes))
	codecNow    = time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
)

func newTestCodec(t *testing.T) *HMACSessionCodec {
	t.Helper()
	return newCodecWithClock(t, &manualClock{now: codecNow})
}

func newCodecWithClock(t *testing.T, clock *manualClock) *HMACSessionCodec {
	t.Helper()
	codec, err := NewHMACSessionCodec(codecSecret, clock.Now)
	if err != nil {
		t.Fatalf("NewHMACSessionCodec() error = %v", err)
	}
	return codec
}

func activeSession() domain.Session {
	return domain.Session{ID: "session-1", Email: "owner@example.com", Name: "Owner", ExpiresAt: codecNow.Add(domain.SessionTTL)}
}

func splitToken(t *testing.T, token string) (payload, signature []byte) {
	t.Helper()
	parts := strings.Split(token, tokenSeparator)
	payload, err := base64.RawURLEncoding.DecodeString(parts[payloadPartIdx])
	if err != nil {
		t.Fatalf("payload not base64: %v", err)
	}
	signature, err = base64.RawURLEncoding.DecodeString(parts[signaturePartIdx])
	if err != nil {
		t.Fatalf("signature not base64: %v", err)
	}
	return payload, signature
}

func joinToken(payload, signature []byte) string {
	return base64.RawURLEncoding.EncodeToString(payload) + tokenSeparator + base64.RawURLEncoding.EncodeToString(signature)
}

func flipFirstByte(raw []byte) []byte {
	flipped := append([]byte(nil), raw...)
	flipped[0] ^= 0xff
	return flipped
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
	if decoded.ID != session.ID || decoded.Email != session.Email || decoded.Name != session.Name || !decoded.ExpiresAt.Equal(session.ExpiresAt) {
		t.Fatalf("decoded = %+v, want %+v", decoded, session)
	}
}

func TestHMACSessionCodecRejectsTamperedPayload(t *testing.T) {
	codec := newTestCodec(t)
	token, _ := codec.Encode(activeSession())
	payload, signature := splitToken(t, token)
	forged := bytes.Replace(payload, []byte("owner@example.com"), []byte("xwner@example.com"), 1)
	if bytes.Equal(forged, payload) {
		t.Fatal("test must change the payload")
	}

	_, err := codec.Decode(joinToken(forged, signature), codecNow)

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}

func TestHMACSessionCodecRejectsTamperedSignature(t *testing.T) {
	codec := newTestCodec(t)
	token, _ := codec.Encode(activeSession())
	payload, signature := splitToken(t, token)

	_, err := codec.Decode(joinToken(payload, flipFirstByte(signature)), codecNow)

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}

func TestHMACSessionCodecRejectsPayloadSwappedUnderOriginalSignature(t *testing.T) {
	codec := newTestCodec(t)
	token, _ := codec.Encode(activeSession())
	_, signature := splitToken(t, token)
	forgedPayload, _ := json.Marshal(sessionPayload{ID: "session-1", Email: "attacker@example.com", ExpiresAt: codecNow.Add(time.Hour).Unix()})

	_, err := codec.Decode(joinToken(forgedPayload, signature), codecNow)

	if !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("err = %v, want ErrInvalidSession", err)
	}
}

func TestHMACSessionCodecRejectsSessionWithoutID(t *testing.T) {
	codec := newTestCodec(t)
	raw, _ := json.Marshal(sessionPayload{Email: "owner@example.com", ExpiresAt: codecNow.Add(time.Hour).Unix()})
	token := joinToken(raw, codec.sign(sessionDomain, raw))

	_, err := codec.Decode(token, codecNow)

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
	clock := &manualClock{now: codecNow}
	if _, err := NewHMACSessionCodec(make([]byte, minSecretBytes-1), clock.Now); !errors.Is(err, ErrShortSecret) {
		t.Fatalf("err = %v, want ErrShortSecret", err)
	}
	if _, err := NewHMACSessionCodec(make([]byte, minSecretBytes), clock.Now); err != nil {
		t.Fatalf("32-byte secret rejected: %v", err)
	}
}

func TestHMACSessionCodecRejectsMalformedTokens(t *testing.T) {
	codec := newTestCodec(t)
	badJSON := []byte("{not json")
	tests := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "no separator", token: "abc"},
		{name: "too many separators", token: "a.b.c"},
		{name: "payload not base64", token: "!!.abc"},
		{name: "signature not base64", token: base64.RawURLEncoding.EncodeToString([]byte("{}")) + ".!!"},
		{name: "signed payload is not json", token: joinToken(badJSON, codec.sign(sessionDomain, badJSON))},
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

func TestLoginAttemptSealRoundTrip(t *testing.T) {
	codec := newTestCodec(t)
	attempt := domain.LoginAttempt{State: "state-1", Nonce: "nonce-1", CodeVerifier: "verifier-1"}

	token, err := codec.SealLogin(attempt)
	if err != nil {
		t.Fatalf("SealLogin() error = %v", err)
	}
	opened, err := codec.OpenLogin(token)

	if err != nil || opened != attempt {
		t.Fatalf("OpenLogin() = %+v, %v; want %+v", opened, err, attempt)
	}
}

func TestLoginAttemptExpiresAfterTTL(t *testing.T) {
	clock := &manualClock{now: codecNow}
	codec := newCodecWithClock(t, clock)
	token, err := codec.SealLogin(domain.LoginAttempt{State: "state-1"})
	if err != nil {
		t.Fatalf("SealLogin() error = %v", err)
	}

	clock.Advance(domain.LoginAttemptTTL - time.Second)
	if _, err := codec.OpenLogin(token); err != nil {
		t.Fatalf("OpenLogin() before TTL error = %v", err)
	}
	clock.Advance(time.Second)

	if _, err := codec.OpenLogin(token); !errors.Is(err, domain.ErrLoginAttemptExpired) {
		t.Fatalf("OpenLogin() at TTL error = %v, want ErrLoginAttemptExpired", err)
	}
}

func TestLoginAttemptRejectsUnsignedOrForeignTokens(t *testing.T) {
	codec := newTestCodec(t)
	sessionToken, _ := codec.Encode(activeSession())
	loginToken, _ := codec.SealLogin(domain.LoginAttempt{State: "state-1"})
	planted := base64.RawURLEncoding.EncodeToString([]byte(`{"s":"state-1","n":"nonce-1","v":"verifier-1"}`))
	tests := []struct {
		name  string
		token string
	}{
		{name: "empty", token: ""},
		{name: "unsigned planted payload", token: planted},
		{name: "session token replayed as login", token: sessionToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := codec.OpenLogin(tt.token)

			if !errors.Is(err, domain.ErrInvalidSession) {
				t.Fatalf("err = %v, want ErrInvalidSession", err)
			}
		})
	}
	if _, err := codec.Decode(loginToken, codecNow); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("login token accepted as session: err = %v", err)
	}
}
