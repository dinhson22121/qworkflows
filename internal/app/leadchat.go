package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	accountsapi "github.com/dinhson22121/qworkflows/internal/accounts/api"
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	dashboarddomain "github.com/dinhson22121/qworkflows/internal/dashboard/domain"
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
	audit    *leadchatinfra.FileAuditLog
}

func newLeadchatModule(cfg config.Config, agents agentsapp.ListAgents, publisher agentsapp.EventPublisher, renderer *web.Renderer, bundle *i18n.Bundle) (leadchatModule, error) {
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
	sessions := leadchatapp.NewSessions(root, &leadchatinfra.CLILauncher{Bin: cfg.ClaudeBin}, catalog, audit, agentsdomain.Redact, commandLine{}, newLeadID, time.Now)
	sessions.SetNotifier(leadsNotifier{publisher: publisher})
	deps := leadchatapi.Deps{
		Start:     leadchatapp.StartLead{Sessions: sessions},
		Send:      leadchatapp.SendMessage{Sessions: sessions},
		Decide:    leadchatapp.DecidePermission{Sessions: sessions},
		Answer:    leadchatapp.AnswerQuestion{Sessions: sessions},
		Stop:      leadchatapp.StopLead{Sessions: sessions},
		List:      leadchatapp.ListLeads{Sessions: sessions},
		Subscribe: leadchatapp.SubscribeLead{Sessions: sessions},
		Audit:     leadchatapp.ListAudit{Sessions: sessions},
		Projects:  leadchatapp.ListProjects{Sessions: sessions},
		Agents:    recordedAgentsAdapter{agents: agents},
		Terminal:  terminalAdapter{agents: agents, sessions: sessions},
		Redact:    agentsdomain.Redact,
		UserOf:    sessionEmail,
		Renderer:  renderer,
		Bundle:    bundle,
		Now:       time.Now,
	}
	return leadchatModule{deps: deps, sessions: sessions, cancel: cancel, audit: audit}, nil
}

func (m leadchatModule) run(ctx context.Context) {
	<-ctx.Done()
	m.sessions.StopAll()
	m.cancel()
}

type commandLine struct {
	state agentsdomain.LineState
}

func (c commandLine) Redact(text string) string { return c.state.Redact(text) }

func (c commandLine) Open(text string) (int, bool) { return c.state.Open(text) }

func (c commandLine) After(released string) leadchatapp.CommandLine {
	return commandLine{c.state.After(released)}
}

type leadsNotifier struct {
	publisher agentsapp.EventPublisher
}

func (n leadsNotifier) LeadsChanged() {
	n.publisher.Publish(agentsapp.Event{Kind: agentsapp.EventLeadsChanged})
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
	agents   agentsapp.ListAgents
	sessions *leadchatapp.Sessions
}

func (a terminalAdapter) Execute(now time.Time) []leadchatapi.TerminalSession {
	managed := a.sessions.ManagedCLISessionIDs()
	var out []leadchatapi.TerminalSession
	for _, s := range a.agents.Execute(now) {
		if s.Kind == string(agentsdomain.KindLead) && managed[s.ID] {
			continue
		}
		out = append(out, leadchatapi.TerminalSession{
			ID: s.ID, Project: s.Project, Model: s.ModelFamily, Status: s.Status,
			Duration: s.Duration, ParentID: s.ParentID, Tokens: s.Tokens.Total(), Type: cmp.Or(s.AgentType, s.Kind),
		})
	}
	return out
}

type recordedAgentsAdapter struct {
	agents agentsapp.ListAgents
}

func (a recordedAgentsAdapter) Recent(now time.Time) []leadchatapp.RecordedAgent {
	summaries := a.agents.Execute(now)
	out := make([]leadchatapp.RecordedAgent, 0, len(summaries))
	for _, s := range summaries {
		out = append(out, recordedAgentOf(s))
	}
	return out
}

func (a recordedAgentsAdapter) Find(id string, now time.Time) (leadchatapp.RecordedAgent, bool) {
	for _, s := range a.agents.Execute(now) {
		if s.ID == id {
			return recordedAgentOf(s), true
		}
	}
	return leadchatapp.RecordedAgent{}, false
}

func recordedAgentOf(s agentsapp.Summary) leadchatapp.RecordedAgent {
	return leadchatapp.RecordedAgent{
		ID:           s.ID,
		ParentID:     s.ParentID,
		Project:      s.Project,
		Branch:       s.Branch,
		Ticket:       dashboarddomain.TicketKey(s.Branch),
		Source:       sourceOf(s.Tool),
		AgentType:    s.AgentType,
		Description:  s.Description,
		Model:        agentsdomain.ModelDisplayName(s.Model),
		Status:       s.Status,
		Tokens:       s.Tokens.Total(),
		FirstSeen:    s.FirstSeen,
		LastActivity: s.LastActivity,
		Duration:     s.Duration,
	}
}

func sourceOf(tool string) string {
	if tool == agentsdomain.ToolAgy {
		return leadchatapp.SourceAgy
	}
	return leadchatapp.SourceClaudeCode
}
