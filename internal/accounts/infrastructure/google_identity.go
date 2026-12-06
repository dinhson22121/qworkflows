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
	paramNonce           = "nonce"
	paramCodeChallenge   = "code_challenge"
	paramChallengeMethod = "code_challenge_method"
	challengeMethodS256  = "S256"
)

var _ application.IdentityProvider = (*GoogleIdentity)(nil)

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
	verifier, err := g.idTokenVerifier()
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
	return application.IDTokenClaims{
		Subject:       idToken.Subject,
		Email:         claims.Email,
		EmailVerified: claims.EmailVerified,
		Name:          claims.Name,
		Nonce:         claims.Nonce,
	}, nil
}

func (g *GoogleIdentity) idTokenVerifier() (*oidc.IDTokenVerifier, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.verifier != nil {
		return g.verifier, nil
	}
	ctx := oidc.ClientContext(context.Background(), g.httpClient)
	provider, err := oidc.NewProvider(ctx, g.issuer)
	if err != nil {
		return nil, fmt.Errorf("discover google oidc provider: %w", err)
	}
	g.verifier = provider.Verifier(&oidc.Config{ClientID: g.oauth.ClientID})
	return g.verifier, nil
}
