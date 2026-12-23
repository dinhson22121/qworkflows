package app

import (
	"context"
	"time"

	agentsapi "github.com/dinhson22121/qworkflows/internal/agents/api"
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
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
)

type agentsModule struct {
	apiDeps   agentsapi.Deps
	list      agentsapp.ListAgents
	watcher   *agentsinfra.Watcher
	sandboxes *agentsinfra.SandboxWatchers
}

func newAgentsModule(cfg config.Config, renderer *web.Renderer, bundle *i18n.Bundle) agentsModule {
	repo := agentsinfra.NewMemoryRepository()
	broker := agentsinfra.NewBroker(brokerHistory, brokerBuffer)
	resolver := agentsdomain.NewTeamResolver(teamRules(cfg))
	list := agentsapp.ListAgents{Repo: repo, Resolver: resolver}
	loader := agentsinfra.NewCachedTranscriptLoader(agentsinfra.FileTranscriptLoader{SandboxesDir: cfg.SandboxesDir})
	get := agentsapp.GetAgent{Repo: repo, Resolver: resolver, Loader: loader}
	maxAge := historyMaxAge(cfg)
	newWatcher := func(sandbox, root string) *agentsinfra.Watcher {
		return &agentsinfra.Watcher{
			Root:        root,
			Sandbox:     sandbox,
			Transcripts: agentsapp.IngestTranscript{Repo: repo, Publisher: broker, Resolver: resolver, Now: time.Now, CompactAfter: compactMessagesAfter},
			Meta:        agentsapp.IngestMeta{Repo: repo, Publisher: broker, Resolver: resolver, Now: time.Now},
			Tailer:      agentsinfra.NewTailer(),
			MaxAge:      maxAge,
		}
	}
	return agentsModule{
		list:      list,
		apiDeps:   agentsapi.Deps{Events: broker, List: list, Get: get, Renderer: renderer, Bundle: bundle, Now: time.Now},
		watcher:   newWatcher(hostSource, cfg.TranscriptsDir),
		sandboxes: &agentsinfra.SandboxWatchers{Dir: cfg.SandboxesDir, NewWatcher: newWatcher},
	}
}

func (m agentsModule) run(ctx context.Context) {
	m.watcher.RunUntilDone(ctx, watcherRestartWait)
}

func teamRules(cfg config.Config) []agentsdomain.TeamRule {
	rules := make([]agentsdomain.TeamRule, 0, len(cfg.TeamRules))
	for _, r := range cfg.TeamRules {
		rules = append(rules, agentsdomain.TeamRule{Pattern: r.Pattern, Team: r.Team})
	}
	return rules
}

func historyMaxAge(cfg config.Config) time.Duration {
	days := cfg.HistoryDays
	if days <= 0 {
		days = config.DefaultHistoryDays
	}
	return time.Duration(days) * 24 * time.Hour
}
