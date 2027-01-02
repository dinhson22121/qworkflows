package app

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"

	agentsapi "github.com/dinhson22121/qworkflows/internal/agents/api"
	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	leadchatapi "github.com/dinhson22121/qworkflows/internal/leadchat/api"
	panesapi "github.com/dinhson22121/qworkflows/internal/panes/api"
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
	finished := &finishedAgents{list: agents.list}
	chat, err := newLeadchatModule(cfg, finished, agents.publisher, renderer, bundle)
	if err != nil {
		return nil, err
	}
	finished.stopped = chat.sessions.StoppedCLISessionIDs
	agents.apiDeps.List = finished
	requireAuth := registerAccounts(mux, accountsDeps)
	agentsapi.Register(mux, agents.apiDeps)
	overviewDeps := newDashboardDeps(cfg, finished, renderer, bundle, chat.deps.List)
	dashboardapi.Register(mux, overviewDeps)
	workspaceDeps := newWorkspaceDeps(cfg, finished, renderer, bundle, leadIndexAdapter{index: leadchatapi.NewLeadIndex(chat.deps)})
	workspaceDeps.Panel = panelAdapter{panel: leadchatapi.NewPanel(chat.deps)}
	dashboardapi.RegisterWorkspace(mux, workspaceDeps)
	dashboardapi.RegisterHistory(mux, newHistoryDeps(cfg, finished, renderer, bundle))
	dashboardapi.RegisterUsage(mux, newUsageDeps(cfg, finished, renderer, bundle))
	leadchatapi.Register(mux, chat.deps)
	panesapi.Register(mux, newPanesModule(cfg, finished, chat.audit).deps)
	remote, remoteErr := maybeRemoteRuntime(cfg, chat.audit)
	if remoteErr != nil {
		log.Printf("remote access is off: %v", remoteErr)
	}
	registerDevices(mux, cfg, remote, remoteErr, renderer, bundle)
	var handler http.Handler = requireAuth(mux)
	if remote != nil {
		remote.attach(requireAuth(mux))
	}
	handler = web.RequireSameOrigin(cfg.BaseURL, handler)
	handler = web.CanonicalHost(cfg.BaseURL, handler)
	handler = web.SecurityHeaders(handler, cfg.SecureCookies())
	if cfg.BaseIsLoopback() {
		handler = web.RefuseForwarded(handler)
	}
	if cfg.Remote.Enabled() {
		handler = devicesNavHandler(handler)
	}
	background := []func(context.Context){agents.run, agents.sandboxes.Run, agents.runAgy, agents.runStatusClock, agents.runSnapshots, chat.run}
	if remote != nil {
		background = append(background, remote.run)
	}
	return &App{Handler: handler, background: background}, nil
}
