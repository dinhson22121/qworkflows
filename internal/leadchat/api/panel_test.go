package api

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func panelFor(t *testing.T, sessions []application.SessionInfo, query PanelQuery) (PanelContent, string) {
	t.Helper()
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: sessions}
		d.Agents = fakeRecorded{agents: []application.RecordedAgent{{ID: "term-1", Project: "p", Status: "running", LastActivity: testNow}}}
	})
	request := httptest.NewRequest(http.MethodGet, "/workspace", nil)
	content := NewPanel(env.deps).Content(request, web.NewPage(env.deps.Bundle, request, chatTitleKey, ""), query)
	body := ""
	if content.Body != nil {
		body = string(content.Body(template.HTML(`<p id="foot"></p>`)))
	}
	return content, body
}

var panelSessions = []application.SessionInfo{
	{ID: "leadidle", CLISessionID: "cli-idle", State: domain.StateIdle, StartedAt: testNow},
	{ID: "leadwait", CLISessionID: "cli-wait", State: domain.StateWaitingApproval, StartedAt: testNow.Add(-1)},
}

func TestPanelPrefersTheWaitingLeadThenTheLatestAtWork(t *testing.T) {
	waiting, _ := panelFor(t, panelSessions, PanelQuery{Fallback: "term-1"})
	latest, _ := panelFor(t, panelSessions[:1], PanelQuery{Fallback: "term-1"})
	managed, _ := panelFor(t, panelSessions[:1], PanelQuery{Agent: "cli-idle"})

	if waiting.LeadID != "leadwait" || latest.AgentID != "term-1" || latest.Mode != modeAgent || managed.LeadID != "leadidle" {
		t.Fatalf("waiting %+v latest %+v managed %+v", waiting, latest, managed)
	}
}

func TestPanelBodyWritesOnlyToTheLeadItShows(t *testing.T) {
	content, body := panelFor(t, panelSessions, PanelQuery{Lead: "leadidle"})

	for _, want := range []string{`data-messages-url="/api/leads/leadidle/messages"`, `data-lead-id="leadidle"`, `data-lead-href="/workspace?lead="`, `id="chat-input"`, `id="foot"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s", want)
		}
	}
	if strings.Contains(body, "leadwait") || !strings.Contains(string(content.Tools), `id="chat-stop"`) || content.AgentID != "cli-idle" {
		t.Fatalf("content = %+v", content)
	}
}

func TestPanelIsReadOnlyForATerminalAgentAndStartsNewLeadsInPlace(t *testing.T) {
	agent, body := panelFor(t, nil, PanelQuery{Agent: "term-1"})
	fresh, form := panelFor(t, nil, PanelQuery{New: true})

	if agent.Mode != modeAgent || strings.Contains(body, `id="chat-input"`) || !strings.Contains(body, `href="/workspace?new=1"`) || !strings.Contains(body, `id="terminal"`) {
		t.Fatalf("agent panel = %s", body)
	}
	if fresh.Mode != modeNew || !strings.Contains(form, `id="chat-start"`) || !strings.Contains(form, `data-lead-href="/workspace?lead="`) {
		t.Fatalf("new panel = %s", form)
	}
}
