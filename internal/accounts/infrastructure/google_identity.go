package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
)

const (
	googleIssuer         = "https://accounts.google.com"
	googleAuthURL        = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL       = "https://oauth2.googleapis.com/token"
	googleHTTPTimeout    = 10 * time.Second
	discoveryTimeout     = 10 * time.Second
	paramNonce           = "nonce"
	paramCodeChallenge   = "code_challenge"
	paramChallengeMethod = "code_challenge_method"
	challengeMethodS256  = "S256"
)

var (
	_ application.IdentityProvider = (*GoogleIdentity)(nil)

	errMissingNonce = errors.New("id_token has no nonce claim")
)

type GoogleConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

type GoogleIdentity struct {
	oauth      oauth2.Config
	issuer     string
	httpClient *http.Client

	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
	inflight *discoveryCall
}

type discoveryCall struct {
	done     chan struct{}
	verifier *oidc.IDTokenVerifier
	err      error
}

func NewGoogleIdentity(cfg GoogleConfig) *GoogleIdentity {
	return &GoogleIdentity{
		oauth: oauth2.Config{
			ClientID:     cfg.ClientID,
			ClientSecret: cfg.ClientSecret,
			RedirectURL:  cfg.RedirectURL,
			Scopes:       []string{oidc.ScopeOpenID, "email", "profile"},
			Endpoint:     oauth2.Endpoint{AuthURL: googleAuthURL, TokenURL: googleTokenURL},
		},
		issuer:     googleIssuer,
		httpClient: &http.Client{Timeout: googleHTTPTimeout},
	}
}

func (g *GoogleIdentity) AuthCodeURL(state, nonce, codeChallenge string) string {
	return g.oauth.AuthCodeURL(state,
		oauth2.SetAuthURLParam(paramNonce, nonce),
		oauth2.SetAuthURLParam(paramCodeChallenge, codeChallenge),
		oauth2.SetAuthURLParam(paramChallengeMethod, challengeMethodS256),
	)
}

type googleClaims struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Nonce         string `json:"nonce"`
}

func (g *GoogleIdentity) Exchange(ctx context.Context, code, codeVerifier string) (application.IDTokenClaims, error) {
	verifier, err := g.idTokenVerifier(ctx)
	if err != nil {
		return application.IDTokenClaims{}, err
	}
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.httpClient)
	token, err := g.oauth.Exchange(ctx, code, oauth2.VerifierOption(codeVerifier))
	if err != nil {
		return application.IDTokenClaims{}, fmt.Errorf("exchange authorization code: %w", err)
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		return application.IDTokenClaims{}, errors.New("token response has no id_token")
	}
	idToken, err := verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return application.IDTokenClaims{}, fmt.Errorf("verify id_token: %w", err)
	}
	var claims googleClaims
	if err := idToken.Claims(&claims); err != nil {
		return application.IDTokenClaims{}, fmt.Errorf("decode id_token claims: %w", err)
	}
	if claims.Nonce == "" {
		return application.IDTokenClaims{}, errMissingNonce
	}
	return application.IDTokenClaims{
		Subject:       idToken.Subject,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		Name:          claims.Name,
		Nonce:         claims.Nonce,
	}, nil
}

func (g *GoogleIdentity) idTokenVerifier(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	verifier, call := g.discoveryState(ctx)
	if verifier != nil {
		return verifier, nil
	}
	select {
	case <-call.done:
		return call.verifier, call.err
	case <-ctx.Done():
		return nil, fmt.Errorf("await google oidc discovery: %w", ctx.Err())
	}
}

func (g *GoogleIdentity) discoveryState(ctx context.Context) (*oidc.IDTokenVerifier, *discoveryCall) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.verifier != nil {
		return g.verifier, nil
	}
	if g.inflight == nil {
		g.inflight = &discoveryCall{done: make(chan struct{})}
		go g.runDiscovery(context.WithoutCancel(ctx), g.inflight)
	}
	return nil, g.inflight
}

func (g *GoogleIdentity) runDiscovery(ctx context.Context, call *discoveryCall) {
	ctx, cancel := context.WithTimeout(ctx, discoveryTimeout)
	defer cancel()
	verifier, err := g.discover(ctx)

	g.mu.Lock()
	if err == nil {
		g.verifier = verifier
	}
	g.inflight = nil
	g.mu.Unlock()

	call.verifier, call.err = verifier, err
	close(call.done)
}

func (g *GoogleIdentity) discover(ctx context.Context) (*oidc.IDTokenVerifier, error) {
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, g.httpClient), g.issuer)
	if err != nil {
		return nil, fmt.Errorf("discover google oidc provider: %w", err)
	}
	return provider.Verifier(&oidc.Config{ClientID: g.oauth.ClientID}), nil
}
