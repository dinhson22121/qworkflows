package app

import (
	"context"
	"time"

	agentsapi "github.com/dinhson22121/qworkflows/internal/agents/api"
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsinfra "github.com/dinhson22121/qworkflows/internal/agents/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	hostSource           = ""
	brokerHistory        = 2000
	brokerBuffer         = 128
	compactMessagesAfter = 7 * 24 * time.Hour
	watcherRestartWait   = 5 * time.Second
	statusClockInterval  = time.Second
)

type agentsModule struct {
	apiDeps   agentsapi.Deps
	list      agentsapp.ListAgents
	watcher   *agentsinfra.Watcher
	statuses  *agentsapp.PublishStatusChanges
	sandboxes *agentsinfra.SandboxWatchers
}

func newAgentsModule(cfg config.Config, renderer *web.Renderer, bundle *i18n.Bundle) agentsModule {
	repo := agentsinfra.NewMemoryRepository()
	broker := agentsinfra.NewBroker(brokerHistory, brokerBuffer)
	list := agentsapp.ListAgents{Repo: repo}
	loader := agentsinfra.NewCachedTranscriptLoader(agentsinfra.FileTranscriptLoader{SandboxesDir: cfg.SandboxesDir})
	get := agentsapp.GetAgent{Repo: repo, Loader: loader}
	maxAge := historyMaxAge(cfg)
	newWatcher := func(sandbox, root string) *agentsinfra.Watcher {
		return &agentsinfra.Watcher{
			Root:        root,
			Sandbox:     sandbox,
			Transcripts: agentsapp.IngestTranscript{Repo: repo, Publisher: broker, Now: time.Now, CompactAfter: compactMessagesAfter},
			Meta:        agentsapp.IngestMeta{Repo: repo, Publisher: broker, Now: time.Now},
			Tailer:      agentsinfra.NewTailer(),
			MaxAge:      maxAge,
		}
	}
	return agentsModule{
		list:      list,
		apiDeps:   agentsapi.Deps{Events: broker, List: list, Get: get, Renderer: renderer, Bundle: bundle, Now: time.Now},
		watcher:   newWatcher(hostSource, cfg.TranscriptsDir),
		statuses:  agentsapp.NewPublishStatusChanges(repo, broker),
		sandboxes: &agentsinfra.SandboxWatchers{Dir: cfg.SandboxesDir, NewWatcher: newWatcher},
	}
}

func (m agentsModule) run(ctx context.Context) {
	m.watcher.RunUntilDone(ctx, watcherRestartWait)
}

func (m agentsModule) runStatusClock(ctx context.Context) {
	agentsinfra.RunStatusClock(ctx, statusClockInterval, m.statuses)
}

func historyMaxAge(cfg config.Config) time.Duration {
	days := cfg.HistoryDays
	if days <= 0 {
		days = config.DefaultHistoryDays
	}
	return time.Duration(days) * 24 * time.Hour
}
