package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	accountsapi "github.com/dinhson22121/qworkflows/internal/accounts/api"
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	leadchatapi "github.com/dinhson22121/qworkflows/internal/leadchat/api"
	leadchatapp "github.com/dinhson22121/qworkflows/internal/leadchat/application"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	leadchatinfra "github.com/dinhson22121/qworkflows/internal/leadchat/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const leadIDBytes = 12

type leadchatModule struct {
	deps     leadchatapi.Deps
	sessions *leadchatapp.Sessions
	cancel   context.CancelFunc
}

func newLeadchatModule(cfg config.Config, agents agentsapp.ListAgents, renderer *web.Renderer, bundle *i18n.Bundle) (leadchatModule, error) {
	logf("lead chat audit log: %s", cfg.AuditLogPath)
	audit, err := leadchatinfra.NewFileAuditLog(cfg.AuditLogPath)
	if err != nil {
		return leadchatModule{}, err
	}
	catalog, skipped := leadchatdomain.NewCatalog(cfg.LeadProjects)
	for _, dir := range skipped {
		logf("lead project skipped: %s", dir)
	}
	root, cancel := context.WithCancel(context.Background())
	sessions := leadchatapp.NewSessions(root, &leadchatinfra.CLILauncher{Bin: cfg.ClaudeBin}, catalog, audit, agentsdomain.Redact, newLeadID, time.Now)
	deps := leadchatapi.Deps{
		Start:     leadchatapp.StartLead{Sessions: sessions},
		Send:      leadchatapp.SendMessage{Sessions: sessions},
		Decide:    leadchatapp.DecidePermission{Sessions: sessions},
		Stop:      leadchatapp.StopLead{Sessions: sessions},
		List:      leadchatapp.ListLeads{Sessions: sessions},
		Subscribe: leadchatapp.SubscribeLead{Sessions: sessions},
		Audit:     leadchatapp.ListAudit{Sessions: sessions},
		Projects:  leadchatapp.ListProjects{Sessions: sessions},
		Terminal:  terminalAdapter{agents: agents, leads: leadchatapp.ListLeads{Sessions: sessions}},
		Redact:    agentsdomain.Redact,
		UserOf:    sessionEmail,
		Renderer:  renderer,
		Bundle:    bundle,
		Now:       time.Now,
	}
	return leadchatModule{deps: deps, sessions: sessions, cancel: cancel}, nil
}

func (m leadchatModule) run(ctx context.Context) {
	<-ctx.Done()
	m.sessions.StopAll()
	m.cancel()
}

func newLeadID() string {
	buf := make([]byte, leadIDBytes)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func sessionEmail(r *http.Request) string {
	session, ok := accountsapi.SessionFrom(r.Context())
	if !ok {
		return ""
	}
	return session.Email
}

type terminalAdapter struct {
	agents agentsapp.ListAgents
	leads  leadchatapp.ListLeads
}

func (a terminalAdapter) Execute(now time.Time) []leadchatapi.TerminalSession {
	managed := map[string]bool{}
	for _, lead := range a.leads.Execute() {
		managed[lead.CLISessionID] = true
	}
	var out []leadchatapi.TerminalSession
	for _, s := range a.agents.Execute(now) {
		if s.Kind == string(agentsdomain.KindLead) && managed[s.ID] {
			continue
		}
		out = append(out, leadchatapi.TerminalSession{
			ID: s.ID, Project: s.Project, Model: s.ModelFamily, Team: s.Team, Status: s.Status,
			Duration: s.Duration, ParentID: s.ParentID, Tokens: s.Tokens.Total(), Type: s.AgentType,
		})
	}
	return out
}
