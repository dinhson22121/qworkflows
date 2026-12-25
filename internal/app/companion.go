package app

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	companionapi "github.com/dinhson22121/qworkflows/internal/companion/api"
	companionapp "github.com/dinhson22121/qworkflows/internal/companion/application"
	companiondomain "github.com/dinhson22121/qworkflows/internal/companion/domain"
	companioninfra "github.com/dinhson22121/qworkflows/internal/companion/infrastructure"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	companionNotesFile  = "companion-notes.txt"
	companionLedgerFile = "companion-tokens.json"
	companionTick       = 30 * time.Second
	companionPhraseKey  = "companion.fallback."
	auditToolCompanion  = "companion"
	auditOutcomeUsage   = leadchatdomain.AuditOutcome("usage")
)

type companionModule struct {
	deps    companionapi.Deps
	harness *companionapp.Harness
	watcher *companionapp.Watcher
	root    context.Context
	cancel  context.CancelFunc
}

type auditAppender interface {
	Append(entry leadchatdomain.AuditEntry) error
}

func newCompanionModule(cfg config.Config, agents agentsapp.ListAgents, chat leadchatModule, bundle *i18n.Bundle) (companionModule, error) {
	if !cfg.CompanionAgent {
		return companionModule{}, nil
	}
	model, err := companioninfra.NewClaudeCLIModel(companioninfra.ClaudeCLIModelConfig{Bin: cfg.ClaudeBin, Model: cfg.CompanionModel})
	if err != nil {
		return companionModule{}, err
	}
	dir := filepath.Dir(cfg.LimitsFile)
	view := newObservatoryAdapter(cfg, agents, chat.deps.List)
	harness, err := companionapp.NewHarness(companionapp.HarnessConfig{
		Model:       model,
		Observatory: view,
		Notes:       companioninfra.NewFileNotesStore(filepath.Join(dir, companionNotesFile)),
		Ledger:      companioninfra.NewFileLedger(filepath.Join(dir, companionLedgerFile)),
		Redactor:    agentsRedactor{},
		Phrases:     companionPhrases(bundle),
		Audit:       companionAudit{log: chat.audit, now: time.Now},
		Budget:      companiondomain.NewBudget(cfg.CompanionDailyTokens),
	})
	if err != nil {
		return companionModule{}, fmt.Errorf("start companion: %w", err)
	}
	watcher := companionapp.NewWatcher(companionapp.NewNotice(harness), signalAdapter{view: view})
	root, cancel := context.WithCancel(context.Background())
	deps := companionapi.Deps{Harness: harness, Watcher: watcher, UserOf: sessionEmail, LangOf: requestLang, Root: root}
	logf("companion agent on: model %s, %d tokens a day", cfg.CompanionModel, cfg.CompanionDailyTokens)
	return companionModule{deps: deps, harness: harness, watcher: watcher, root: root, cancel: cancel}, nil
}

func (m companionModule) run(ctx context.Context) {
	if m.harness == nil {
		return
	}
	stop := context.AfterFunc(ctx, m.cancel)
	defer stop()
	ticker := time.NewTicker(companionTick)
	defer ticker.Stop()
	for {
		select {
		case <-m.root.Done():
			m.harness.Wait()
			return
		case <-ticker.C:
			m.watcher.Tick(m.root)
		}
	}
}

func requestLang(r *http.Request) string {
	return string(i18n.FromRequest(r))
}

type agentsRedactor struct{}

func (agentsRedactor) Redact(text string) string { return agentsdomain.Redact(text) }

func companionPhrases(bundle *i18n.Bundle) companionapp.Phrases {
	return func(lang string, reason companionapp.FallbackReason) string {
		code, ok := i18n.Parse(lang)
		if !ok {
			code = i18n.EN
		}
		return bundle.T(code, companionPhraseKey+string(reason))
	}
}

type companionAudit struct {
	log auditAppender
	now func() time.Time
}

func (a companionAudit) Turn(user, kind string, meter companiondomain.Meter) {
	summary := fmt.Sprintf("%s tokens total=%d input=%d cache_creation=%d cache_read=%d output=%d", kind, meter.TotalTokens(), meter.InputTokens, meter.CacheCreationTokens, meter.CachedTokens, meter.OutputTokens)
	err := a.log.Append(leadchatdomain.AuditEntry{At: a.now(), By: user, Tool: auditToolCompanion, Summary: summary, Outcome: auditOutcomeUsage})
	if err != nil {
		logf("companion audit: %v", err)
	}
}
