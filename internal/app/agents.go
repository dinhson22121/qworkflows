package app

import (
	"context"
	"path/filepath"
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
	snapshotSaveInterval = time.Minute
	watcherRestartWait   = 5 * time.Second
	statusClockInterval  = time.Second
	agyTranscriptsDir    = "brain"
	agyHistoryFile       = "history.jsonl"
)

type agentsModule struct {
	apiDeps   agentsapi.Deps
	list      agentsapp.ListAgents
	watcher   *agentsinfra.Watcher
	agy       *agentsinfra.Watcher
	statuses  *agentsapp.PublishStatusChanges
	sandboxes *agentsinfra.SandboxWatchers
	snapshots *agentsinfra.SnapshotCoordinator
	publisher agentsapp.EventPublisher
}

func newAgentsModule(cfg config.Config, renderer *web.Renderer, bundle *i18n.Bundle) agentsModule {
	repo := agentsinfra.NewMemoryRepository()
	broker := agentsinfra.NewBroker(brokerHistory, brokerBuffer)
	sessions := &agentsinfra.OpenSessions{AgyDir: cfg.AgyDir, ClaudeDir: filepath.Dir(cfg.TranscriptsDir)}
	list := agentsapp.ListAgents{Repo: repo, Sessions: sessions}
	loader := agentsinfra.NewCachedTranscriptLoader(agentsinfra.FileTranscriptLoader{SandboxesDir: cfg.SandboxesDir})
	get := agentsapp.GetAgent{Repo: repo, Loader: loader}
	reading := agentsapp.NewReadingProgress(broker)
	store := &agentsinfra.FileSnapshotStore{Path: cfg.SnapshotFile}
	snapshots := agentsinfra.NewSnapshotCoordinator(store, repo, snapshotSaveInterval, time.Now, nil)
	restore := agentsapp.RestoreSnapshot{Repo: repo, Publisher: broker, Now: time.Now}
	maxAge := historyMaxAge(cfg)
	newWatcher := func(sandbox, root string) *agentsinfra.Watcher {
		return &agentsinfra.Watcher{
			Root:         root,
			Sandbox:      sandbox,
			Transcripts:  agentsapp.IngestTranscript{Repo: repo, Publisher: broker, Now: time.Now, CompactAfter: compactMessagesAfter},
			Meta:         agentsapp.IngestMeta{Repo: repo, Publisher: broker, Now: time.Now},
			Restore:      restore,
			Snapshots:    snapshots,
			Reading:      reading,
			Tailer:       agentsinfra.NewTailer(),
			MaxAge:       maxAge,
			CompactAfter: compactMessagesAfter,
		}
	}
	agyWatcher := newWatcher(hostSource, filepath.Join(cfg.AgyDir, agyTranscriptsDir))
	agyWatcher.Classify = agentsdomain.ClassifyAgySource
	agyWatcher.WatchDir = agentsdomain.IsAgyDirWatched
	agyWatcher.Transcripts = agentsapp.IngestTranscript{
		Repo: repo, Publisher: broker, Now: time.Now, CompactAfter: compactMessagesAfter,
		Workspaces: &agentsinfra.AgyWorkspaces{HistoryPath: filepath.Join(cfg.AgyDir, agyHistoryFile)},
	}
	return agentsModule{
		agy:       agyWatcher,
		list:      list,
		apiDeps:   agentsapi.Deps{Events: broker, List: list, Get: get, Reading: reading, Renderer: renderer, Bundle: bundle, Now: time.Now},
		watcher:   newWatcher(hostSource, cfg.TranscriptsDir),
		statuses:  agentsapp.NewPublishStatusChanges(repo, broker, sessions),
		sandboxes: &agentsinfra.SandboxWatchers{Dir: cfg.SandboxesDir, NewWatcher: newWatcher},
		snapshots: snapshots,
		publisher: broker,
	}
}

func (m agentsModule) run(ctx context.Context) {
	m.watcher.RunUntilDone(ctx, watcherRestartWait)
}

func (m agentsModule) runAgy(ctx context.Context) {
	m.agy.RunWhenPresent(ctx, watcherRestartWait)
}

func (m agentsModule) runStatusClock(ctx context.Context) {
	agentsinfra.RunStatusClock(ctx, statusClockInterval, m.statuses)
}

func (m agentsModule) runSnapshots(ctx context.Context) {
	m.snapshots.Run(ctx)
}

func historyMaxAge(cfg config.Config) time.Duration {
	days := cfg.HistoryDays
	if days <= 0 {
		days = config.DefaultHistoryDays
	}
	return time.Duration(days) * 24 * time.Hour
}
