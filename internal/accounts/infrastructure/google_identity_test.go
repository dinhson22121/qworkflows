package infrastructure

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
)

const (
	testClientID = "client-1"
	testKeyID    = "test-key"
	testRSABits  = 2048
)

const (
	testStallTimeout = 5 * time.Second
	testCallerBudget = time.Second
)

type fakeOIDC struct {
	server           *httptest.Server
	publishedKey     *rsa.PublicKey
	signingKey       *rsa.PrivateKey
	tokenStatus      int
	omitIDToken      bool
	claims           map[string]any
	discoveryHits    atomic.Int32
	discoveryHit     chan struct{}
	discoveryGate    chan struct{}
	discoveryFailing atomic.Bool
}

func newFakeOIDC(t *testing.T, key *rsa.PrivateKey) *fakeOIDC {
	t.Helper()
	f := &fakeOIDC{publishedKey: &key.PublicKey, signingKey: key, tokenStatus: http.StatusOK, claims: validIDClaims(), discoveryHit: make(chan struct{}, 16)}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", f.discovery)
	mux.HandleFunc("/keys", f.keys)
	mux.HandleFunc("/token", f.token)
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	f.claims["iss"] = f.server.URL
	return f
}

func (f *fakeOIDC) discovery(w http.ResponseWriter, r *http.Request) {
	f.discoveryHits.Add(1)
	select {
	case f.discoveryHit <- struct{}{}:
	default:
	}
	if f.discoveryGate != nil {
		select {
		case <-f.discoveryGate:
		case <-r.Context().Done():
			return
		}
	}
	if f.discoveryFailing.Load() {
		http.Error(w, "discovery unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{
		"issuer":                                f.server.URL,
		"authorization_endpoint":                f.server.URL + "/auth",
		"token_endpoint":                        f.server.URL + "/token",
		"jwks_uri":                              f.server.URL + "/keys",
		"id_token_signing_alg_values_supported": []string{"RS256"},
	})
}

func (f *fakeOIDC) keys(w http.ResponseWriter, _ *http.Request) {
	public := f.publishedKey
	writeJSON(w, map[string]any{"keys": []map[string]string{{
		"kty": "RSA",
		"kid": testKeyID,
		"alg": "RS256",
		"use": "sig",
		"n":   base64.RawURLEncoding.EncodeToString(public.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(public.E)).Bytes()),
	}}})
}

func (f *fakeOIDC) token(w http.ResponseWriter, _ *http.Request) {
	if f.tokenStatus != http.StatusOK {
		http.Error(w, "token failure", f.tokenStatus)
		return
	}
	body := map[string]any{"access_token": "access-1", "token_type": "Bearer", "expires_in": 3600}
	if !f.omitIDToken {
		body["id_token"] = signIDToken(f.signingKey, f.claims)
	}
	writeJSON(w, body)
}

func (f *fakeOIDC) identity(t *testing.T) *GoogleIdentity {
	t.Helper()
	g := NewGoogleIdentity(GoogleConfig{ClientID: testClientID, ClientSecret: "secret-1", RedirectURL: "https://app.test/auth/google/callback"})
	g.issuer = f.server.URL
	g.oauth.Endpoint = oauth2.Endpoint{AuthURL: f.server.URL + "/auth", TokenURL: f.server.URL + "/token"}
	return g
}

func validIDClaims() map[string]any {
	now := time.Now()
	return map[string]any{
		"aud":            testClientID,
		"sub":            "sub-1",
		"email":          "owner@example.com",
		"email_verified": true,
		"name":           "Owner",
		"nonce":          "nonce-1",
		"iat":            now.Unix(),
		"exp":            now.Add(time.Hour).Unix(),
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func signIDToken(key *rsa.PrivateKey, claims map[string]any) string {
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": testKeyID, "typ": "JWT"})
	payload, _ := json.Marshal(claims)
	signingInput := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(signingInput))
	signature, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func newSigningKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, testRSABits)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	return key
}

func TestGoogleIdentityAuthCodeURLCarriesStateNonceAndPKCE(t *testing.T) {
	g := NewGoogleIdentity(GoogleConfig{ClientID: testClientID, RedirectURL: "https://app.test/auth/google/callback"})

	raw := g.AuthCodeURL("state-1", "nonce-1", "challenge-1")

	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse auth url: %v", err)
	}
	query := parsed.Query()
	checks := map[string]string{
		"state":                 "state-1",
		"nonce":                 "nonce-1",
		"code_challenge":        "challenge-1",
		"code_challenge_method": "S256",
		"client_id":             testClientID,
		"response_type":         "code",
	}
	for key, want := range checks {
		if got := query.Get(key); got != want {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
	if !strings.Contains(query.Get("scope"), "openid") {
		t.Fatalf("scope = %q, want openid", query.Get("scope"))
	}
	if !strings.HasPrefix(raw, googleAuthURL) {
		t.Fatalf("auth url base = %q", raw)
	}
}

func TestGoogleIdentityExchangeReturnsVerifiedClaims(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	g := fake.identity(t)

	claims, err := g.Exchange(context.Background(), "code-1", "verifier-1")

	if err != nil {
		t.Fatalf("Exchange() error = %v", err)
	}
	want := application.IDTokenClaims{Subject: "sub-1", Email: "owner@example.com", EmailVerified: true, Name: "Owner", Nonce: "nonce-1"}
	if claims != want {
		t.Fatalf("claims = %+v, want %+v", claims, want)
	}
}

func TestGoogleIdentityExchangeFailsWhenIDTokenSignedByOtherKey(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	g := fake.identity(t)
	fake.signingKey = newSigningKey(t)

	_, err := g.Exchange(context.Background(), "code-1", "verifier-1")

	if err == nil || !strings.Contains(err.Error(), "verify id_token") {
		t.Fatalf("err = %v, want verify id_token failure", err)
	}
}

func TestGoogleIdentityExchangeFailsWhenTokenEndpointFails(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	fake.tokenStatus = http.StatusBadRequest
	g := fake.identity(t)

	_, err := g.Exchange(context.Background(), "code-1", "verifier-1")

	if err == nil || !strings.Contains(err.Error(), "exchange authorization code") {
		t.Fatalf("err = %v, want exchange failure", err)
	}
}

func TestGoogleIdentityExchangeFailsWhenResponseHasNoIDToken(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	fake.omitIDToken = true
	g := fake.identity(t)

	_, err := g.Exchange(context.Background(), "code-1", "verifier-1")

	if err == nil || !strings.Contains(err.Error(), "no id_token") {
		t.Fatalf("err = %v, want missing id_token failure", err)
	}
}

func TestGoogleIdentityExchangeFailsWhenDiscoveryUnreachable(t *testing.T) {
	g := NewGoogleIdentity(GoogleConfig{ClientID: testClientID})
	g.issuer = "http://127.0.0.1:1"

	_, err := g.Exchange(context.Background(), "code-1", "verifier-1")

	if err == nil || !strings.Contains(err.Error(), "discover google oidc provider") {
		t.Fatalf("err = %v, want discovery failure", err)
	}
}

func TestGoogleIdentityRejectsForgedIDTokenClaims(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]any)
		wantErr string
	}{
		{name: "wrong audience", mutate: func(c map[string]any) { c["aud"] = "other-client" }, wantErr: "verify id_token"},
		{name: "wrong issuer", mutate: func(c map[string]any) { c["iss"] = "https://evil.example" }, wantErr: "verify id_token"},
		{name: "expired exp", mutate: func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, wantErr: "verify id_token"},
		{name: "missing nonce", mutate: func(c map[string]any) { delete(c, "nonce") }, wantErr: errMissingNonce.Error()},
		{name: "email_verified as string", mutate: func(c map[string]any) { c["email_verified"] = "true" }, wantErr: "decode id_token claims"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeOIDC(t, newSigningKey(t))
			g := fake.identity(t)
			tt.mutate(fake.claims)

			_, err := g.Exchange(context.Background(), "code-1", "verifier-1")

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestGoogleIdentityCancelledCallerStopsWaitingForDiscovery(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	fake.discoveryGate = make(chan struct{})
	t.Cleanup(func() { close(fake.discoveryGate) })
	g := fake.identity(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()

	_, err := g.Exchange(ctx, "code-1", "verifier-1")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(started); elapsed > testCallerBudget {
		t.Fatalf("cancelled caller waited %v for discovery", elapsed)
	}
}

func TestGoogleIdentityConcurrentCallersShareOneDiscovery(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	fake.discoveryGate = make(chan struct{})
	t.Cleanup(func() { close(fake.discoveryGate) })
	g := fake.identity(t)
	const callers = 8
	results := make([]*oidc.IDTokenVerifier, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = g.idTokenVerifier(context.Background())
		}()
	}
	select {
	case <-fake.discoveryHit:
	case <-time.After(testStallTimeout):
		t.Fatal("discovery never started")
	}
	fake.discoveryGate <- struct{}{}
	wg.Wait()

	if hits := fake.discoveryHits.Load(); hits != 1 {
		t.Fatalf("discovery requests = %d, want 1", hits)
	}
	for i := range callers {
		if errs[i] != nil || results[i] != results[0] {
			t.Fatalf("caller %d: verifier = %p err = %v, want shared verifier", i, results[i], errs[i])
		}
	}
}

func TestGoogleIdentityDoesNotCacheDiscoveryFailure(t *testing.T) {
	fake := newFakeOIDC(t, newSigningKey(t))
	fake.discoveryFailing.Store(true)
	g := fake.identity(t)

	_, err := g.Exchange(context.Background(), "code-1", "verifier-1")
	if err == nil || !strings.Contains(err.Error(), "discover google oidc provider") {
		t.Fatalf("first err = %v, want discovery failure", err)
	}

	fake.discoveryFailing.Store(false)
	if _, err := g.Exchange(context.Background(), "code-1", "verifier-1"); err != nil {
		t.Fatalf("second Exchange() error = %v, want recovery after failed discovery", err)
	}
	if hits := fake.discoveryHits.Load(); hits != 2 {
		t.Fatalf("discovery requests = %d, want 2", hits)
	}
}
