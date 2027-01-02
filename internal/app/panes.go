package app

import (
	"context"
	"path/filepath"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	panesapi "github.com/dinhson22121/qworkflows/internal/panes/api"
	panesapp "github.com/dinhson22121/qworkflows/internal/panes/application"
	panesdomain "github.com/dinhson22121/qworkflows/internal/panes/domain"
	panesinfra "github.com/dinhson22121/qworkflows/internal/panes/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

const paneAuditTool = "tmux"

type auditAppender interface {
	Append(entry leadchatdomain.AuditEntry) error
}

type panesModule struct {
	deps panesapi.Deps
}

func newPanesModule(cfg config.Config, agents agentLister, audit auditAppender) panesModule {
	tmux := panesinfra.Tmux{}
	var locator panesapp.Locator = hostLeadLocator{
		agents: agents,
		inner: panesinfra.Locator{
			Tmux:      tmux,
			ClaudeDir: filepath.Dir(cfg.TranscriptsDir),
			AgyDir:    cfg.AgyDir,
		},
	}
	if cfg.TmuxMode == config.TmuxOff {
		locator = unreachableLocator{}
	}
	ports := panesapp.Ports{
		Locator:  locator,
		Screen:   panesinfra.Screen{Tmux: tmux},
		Keyboard: panesinfra.Keyboard{Tmux: tmux},
		Journal:  paneJournal{audit: audit, now: time.Now},
		Redact:   agentsdomain.Redact,
		Pause:    time.Sleep,
		Locks:    &panesapp.Locks{},
		Writable: cfg.TmuxMode == config.TmuxWrite,
	}
	return panesModule{deps: panesapi.Deps{
		View:   panesapp.ViewPane{Ports: ports},
		Send:   panesapp.SendMessage{Ports: ports},
		Press:  panesapp.PressKey{Ports: ports},
		UserOf: sessionEmail,
	}}
}

type hostLeadLocator struct {
	agents agentLister
	inner  panesapp.Locator
}

func (l hostLeadLocator) Find(ctx context.Context, sessionID string) (panesdomain.Target, error) {
	if !isHostLead(l.agents.Execute(time.Now()), sessionID) {
		return panesdomain.Target{}, panesapp.ErrNotFound
	}
	return l.inner.Find(ctx, sessionID)
}

func isHostLead(summaries []agentsapp.Summary, sessionID string) bool {
	for _, s := range summaries {
		if s.ID == sessionID {
			return s.Kind == string(agentsdomain.KindLead) && s.Sandbox == hostSource
		}
	}
	return false
}

type unreachableLocator struct{}

func (unreachableLocator) Find(context.Context, string) (panesdomain.Target, error) {
	return panesdomain.Target{}, panesapp.ErrNotFound
}

type paneJournal struct {
	audit auditAppender
	now   func() time.Time
}

func (j paneJournal) Record(input panesapp.Input) error {
	return j.audit.Append(leadchatdomain.AuditEntry{
		At:        j.now(),
		User:      input.User,
		SessionID: input.SessionID,
		Project:   input.Pane,
		Tool:      paneAuditTool,
		Summary:   input.Summary,
		Outcome:   auditOutcomeOf(input.Outcome),
		By:        auditByUser,
	})
}

const auditByUser = "user"

func auditOutcomeOf(outcome panesapp.Outcome) leadchatdomain.AuditOutcome {
	switch outcome {
	case panesapp.OutcomeAnswered:
		return leadchatdomain.AuditAnswered
	case panesapp.OutcomeCancelled:
		return leadchatdomain.AuditCancelled
	case panesapp.OutcomeFailed:
		return leadchatdomain.AuditDeliveryFailed
	default:
		return leadchatdomain.AuditAllow
	}
}
