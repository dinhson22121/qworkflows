package app

import (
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

func newAccountsDeps(cfg config.Config, renderer *web.Renderer, bundle *i18n.Bundle) (accountsapi.Deps, error) {
	codec, err := accountsinfra.NewHMACSessionCodec([]byte(cfg.SessionSecret))
	if err != nil {
		return accountsapi.Deps{}, err
	}
	identity := accountsinfra.NewGoogleIdentity(accountsinfra.GoogleConfig{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURL(),
	})
	clock := accountsapp.Clock(time.Now)
	return accountsapi.Deps{
		StartLogin:    accountsapp.NewStartLogin(identity, accountsinfra.CryptoTokenGenerator{}),
		CompleteLogin: accountsapp.NewCompleteLogin(identity, accountsdomain.NewAllowlist(cfg.AllowedEmails), codec, clock),
		CurrentUser:   accountsapp.NewCurrentUser(codec, clock),
		CookieSecure:  cfg.SecureCookies(),
		Renderer:      renderer,
		Bundle:        bundle,
	}, nil
}

func registerAccounts(mux *http.ServeMux, deps accountsapi.Deps) func(http.Handler) http.Handler {
	accountsapi.Register(mux, deps)
	return accountsapi.RequireAuth(deps)
}
