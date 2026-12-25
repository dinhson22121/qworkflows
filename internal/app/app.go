package app

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	agentsapi "github.com/dinhson22121/qworkflows/internal/agents/api"
	companionapi "github.com/dinhson22121/qworkflows/internal/companion/api"
	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	leadchatapi "github.com/dinhson22121/qworkflows/internal/leadchat/api"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var logf = log.Printf

type App struct {
	Handler    http.Handler
	background []func(context.Context)
}

func (a *App) RunBackground(ctx context.Context) (wait func(timeout time.Duration) bool) {
	var group sync.WaitGroup
	for _, task := range a.background {
		group.Add(1)
		go func() {
			defer group.Done()
			task(ctx)
		}()
	}
	return func(timeout time.Duration) bool {
		done := make(chan struct{})
		go func() {
			group.Wait()
			close(done)
		}()
		select {
		case <-done:
			return true
		case <-time.After(timeout):
			return false
		}
	}
}

func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	bundle, err := i18n.Load()
	if err != nil {
		return nil, err
	}
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		return nil, err
	}
	accountsDeps, err := newAccountsDeps(cfg, renderer, bundle)
	if err != nil {
		return nil, err
	}
	agents := newAgentsModule(cfg, renderer, bundle)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", web.HealthHandler)
	mux.Handle("GET /static/", web.StaticHandler())
	favicon := web.FaviconHandler()
	mux.HandleFunc("GET /favicon.svg", favicon)
	mux.HandleFunc("GET /favicon.ico", favicon)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		web.RenderNotFound(renderer, bundle, w, r)
	})
	chat, err := newLeadchatModule(cfg, agents.list, agents.publisher, renderer, bundle)
	if err != nil {
		return nil, err
	}
	companion, err := newCompanionModule(cfg, agents.list, chat, bundle)
	if err != nil {
		return nil, err
	}
	character, look := newCompanionCharacter(cfg)
	card := newCompanionCard(cfg, agents.list, renderer, leadIndexAdapter{index: leadchatapi.NewLeadIndex(chat.deps)}, time.Now)
	card.character = look
	chat.deps.Companion = card
	requireAuth := registerAccounts(mux, accountsDeps)
	agentsapi.Register(mux, agents.apiDeps)
	overviewDeps := newDashboardDeps(cfg, agents.list, renderer, bundle, chat.deps.List)
	overviewDeps.Character = look
	dashboardapi.Register(mux, overviewDeps)
	workspaceDeps := newWorkspaceDeps(cfg, agents.list, renderer, bundle, leadIndexAdapter{index: leadchatapi.NewLeadIndex(chat.deps)})
	workspaceDeps.Character = look
	dashboardapi.RegisterWorkspace(mux, workspaceDeps)
	dashboardapi.RegisterHistory(mux, newHistoryDeps(cfg, agents.list, renderer, bundle))
	dashboardapi.RegisterUsage(mux, newUsageDeps(cfg, agents.list, renderer, bundle))
	leadchatapi.Register(mux, chat.deps)
	companionapi.Register(mux, companion.deps)
	companionapi.RegisterCharacter(mux, character)
	var handler http.Handler = requireAuth(mux)
	handler = web.RequireSameOrigin(cfg.BaseURL, handler)
	handler = web.CanonicalHost(cfg.BaseURL, handler)
	handler = web.SecurityHeaders(handler, cfg.SecureCookies())
	return &App{Handler: handler, background: []func(context.Context){agents.run, agents.sandboxes.Run, agents.runAgy, agents.runStatusClock, chat.run, companion.run}}, nil
}
