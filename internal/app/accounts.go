package app

import (
	"fmt"
	"log"
	"net/http"
	"time"

	accountsapi "github.com/dinhson22121/qworkflows/internal/accounts/api"
	accountsapp "github.com/dinhson22121/qworkflows/internal/accounts/application"
	accountsdomain "github.com/dinhson22121/qworkflows/internal/accounts/domain"
	accountsinfra "github.com/dinhson22121/qworkflows/internal/accounts/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const sessionRecheckInterval = time.Minute

func newAccountsDeps(cfg config.Config, renderer *web.Renderer, bundle *i18n.Bundle) (accountsapi.Deps, error) {
	clock := accountsapp.Clock(time.Now)
	codec, err := accountsinfra.NewHMACSessionCodec([]byte(cfg.SessionSecret), clock)
	if err != nil {
		return accountsapi.Deps{}, err
	}
	log.Printf("session revocations file: %s", cfg.RevocationsFile)
	revocations, err := accountsinfra.NewFileSessionRevocations(cfg.RevocationsFile, clock)
	if err != nil {
		return accountsapi.Deps{}, fmt.Errorf("open session revocations: %w", err)
	}
	identity := accountsinfra.NewGoogleIdentity(accountsinfra.GoogleConfig{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURL(),
	})
	tokens := accountsinfra.CryptoTokenGenerator{}
	allowlist := accountsdomain.NewAllowlist(cfg.AllowedEmails)
	ends := accountsapp.NewSessionEnds(sessionRecheckInterval)
	return accountsapi.Deps{
		StartLogin:    accountsapp.NewStartLogin(identity, tokens),
		CompleteLogin: accountsapp.NewCompleteLogin(identity, allowlist, codec, clock, tokens),
		CurrentUser:   accountsapp.NewCurrentUser(codec, clock, allowlist, revocations, ends),
		EndSession:    accountsapp.NewEndSession(codec, clock, revocations, ends),
		LoginAttempts: codec,
		CookieSecure:  cfg.SecureCookies(),
		Renderer:      renderer,
		Bundle:        bundle,
	}, nil
}

func registerAccounts(mux *http.ServeMux, deps accountsapi.Deps) func(http.Handler) http.Handler {
	accountsapi.Register(mux, deps)
	return accountsapi.RequireAuth(deps, mux)
}
