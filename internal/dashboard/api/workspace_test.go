package api

import (
	"go/parser"
	"go/token"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var (
	scriptTagPattern = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	wsKeyUsage       = regexp.MustCompile(`"(ws\.[a-z0-9.]+)"`)
)

func getWorkspaceWith(t *testing.T, ws application.Workspace, target string, chat ChatPanel) string {
	t.Helper()
	return getWorkspaceWithHeaders(t, ws, target, chat, nil)
}

func getWorkspaceWithHeaders(t *testing.T, ws application.Workspace, target string, chat ChatPanel, headers map[string]string) string {
	t.Helper()
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{
		Workspace: &fakeWorkspace{ws: ws},
		Chat:      chat,
		Renderer:  mustRenderer(t),
		Bundle:    mustBundle(t),
		Now:       func() time.Time { return testNow },
	})
	rec := get(t, mux, target, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	return rec.Body.String()
}

var englishHeaders = map[string]string{"Accept-Language": "en"}

func TestWorkspaceGraphRendersLeadsSubagentsAndHiddenCount(t *testing.T) {
	ws := richWorkspace()
	ws.Graph.HiddenSubagents = 4

	body := getWorkspaceWithHeaders(t, ws, "/workspace", nil, englishHeaders)

	if got := strings.Count(body, `class="ws-node-link"`); got != 4 {
		t.Errorf("node links = %d, want 4 (1 lead + 3 subagents)", got)
	}
	if !strings.Contains(body, "4 subagents not shown") {
		t.Error("hidden subagent count missing")
	}
	if got := strings.Count(body, `class="ws-node-state"`); got != 4 {
		t.Errorf("node state lines = %d, want 4", got)
	}
	if !strings.Contains(body, `class="ws-tag"`) {
		t.Error("delegating label missing")
	}
}

func TestWorkspaceGraphEmptyStateWithoutLeads(t *testing.T) {
	body := getWorkspaceWithHeaders(t, application.Workspace{}, "/workspace", nil, englishHeaders)

	if strings.Contains(body, `class="ws-graph-svg"`) || !strings.Contains(body, "No agents running") {
		t.Error("empty graph must show the empty state instead of an svg")
	}
}

func TestWorkspaceInvalidAgentParamIsIgnored(t *testing.T) {
	fake := &fakeWorkspace{ws: richWorkspace()}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{Workspace: fake, Renderer: mustRenderer(t), Bundle: mustBundle(t), Now: func() time.Time { return testNow }})

	get(t, mux, "/workspace?agent=%3Cscript%3E", nil)

	if fake.gotID != "" {
		t.Fatalf("invalid agent reached the use case: %q", fake.gotID)
	}
}

func TestWorkspaceHasNoInlineStylesOrScripts(t *testing.T) {
	body := getWorkspaceWith(t, richWorkspace(), "/workspace?agent=agent-1", &fakeChatPanel{})

	if strings.Contains(body, ` style="`) {
		t.Error("inline style attribute found")
	}
	for _, tag := range scriptTagPattern.FindAllString(body, -1) {
		if !strings.Contains(tag, " src=") {
			t.Errorf("inline script tag: %s", tag)
		}
	}
}

func TestWorkspaceRendersEnglishFromAcceptLanguage(t *testing.T) {
	handler := newWorkspaceTestHandler(t, &fakeWorkspace{ws: richWorkspace()})
	body := get(t, handler, "/workspace", map[string]string{"Accept-Language": "en"}).Body.String()

	if !strings.Contains(body, `aria-label="Open several"`) || !strings.Contains(body, "active") || !strings.Contains(body, "tokens") {
		t.Error("english labels missing")
	}
}

func TestWorkspaceDefaultsNowWhenNil(t *testing.T) {
	fake := &fakeWorkspace{ws: richWorkspace()}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{
		Workspace: fake,
		Renderer:  mustRenderer(t),
		Bundle:    mustBundle(t),
	})
	before := time.Now()
	get(t, mux, "/workspace", nil)
	if fake.gotNow.Before(before) {
		t.Errorf("now = %v, want at or after %v", fake.gotNow, before)
	}
}

func TestWorkspaceTemplateKeysExistInBothLocales(t *testing.T) {
	bundle := mustBundle(t)
	src, err := fs.ReadFile(web.TemplateFS(), "workspace.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, match := range wsKeyUsage.FindAllStringSubmatch(string(src), -1) {
		for _, lang := range []i18n.Lang{i18n.VI, i18n.EN} {
			if !hasLocaleKey(bundle, lang, match[1]) {
				t.Errorf("%s locale missing key %q", lang, match[1])
			}
		}
	}
}

func TestWorkspaceLocaleKeySetsMatch(t *testing.T) {
	bundle := mustBundle(t)
	vi := wsKeySet(bundle, i18n.VI)
	en := wsKeySet(bundle, i18n.EN)
	if len(vi) == 0 || len(vi) != len(en) {
		t.Fatalf("ws key counts vi=%d en=%d", len(vi), len(en))
	}
	for key := range vi {
		if !en[key] {
			t.Errorf("en locale missing %q", key)
		}
	}
}

func hasLocaleKey(bundle *i18n.Bundle, lang i18n.Lang, key string) bool {
	return wsKeySet(bundle, lang)[key]
}

func wsKeySet(bundle *i18n.Bundle, lang i18n.Lang) map[string]bool {
	keys := map[string]bool{}
	for _, key := range bundle.Keys(lang) {
		if strings.HasPrefix(key, "ws.") {
			keys[key] = true
		}
	}
	return keys
}

func radarWorkspace() application.Workspace {
	ws := richWorkspace()
	ws.TerminalID = "lead-1"
	ws.Recent = []agentsapp.Summary{
		{ID: "lead-1", Kind: agentsapp.KindLead, Status: agentsapp.StatusRunning, FirstSeen: testNow, LastActivity: testNow, Activity: agentsapp.Activity{Kind: "tool", Detail: wsXSSPayload}},
		{ID: "agent-1", ParentID: "lead-1", Kind: agentsapp.KindSubagent, AgentType: "tdd-guide", Description: "Check the totals", Status: agentsapp.StatusRunning, FirstSeen: testNow, LastActivity: testNow},
		{ID: "stranger", Kind: agentsapp.KindLead, Description: "Another lead's work", Status: agentsapp.StatusRunning, FirstSeen: testNow, LastActivity: testNow},
	}
	return ws
}

func TestWorkspaceShowsTheGraphAndThePanelOfTheLatestAgent(t *testing.T) {
	body := getWorkspaceWithHeaders(t, radarWorkspace(), "/workspace", nil, englishHeaders)

	for _, want := range []string{`class="ws-graph-svg"`, `data-agent-id="lead-1"`, `href="/workspace?agent=agent-1"`, `data-address="/workspace?agent=lead-1"`, `data-tab-choice="activity"`, `id="ws-panel-count" class="ws-count">2<`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s", want)
		}
	}
	for _, gone := range []string{"data-companion-card", "data-message-box", "ws-agents-list", "companion_talk.js", "companion3d.js"} {
		if strings.Contains(body, gone) {
			t.Errorf("workspace still has %s", gone)
		}
	}
	if !strings.Contains(body, `href="/workspace" aria-current="page"`) || strings.Contains(body, `href="/chat"><`) {
		t.Error("menu must show Workspace as current and no Chat entry")
	}
}

func TestPanelActivityAndConsoleBelongToTheChosenAgentOnly(t *testing.T) {
	body := getWorkspaceWithHeaders(t, radarWorkspace(), "/workspace?agent=lead-1", nil, englishHeaders)

	if !strings.Contains(body, "Check the totals") || strings.Contains(body, "Another lead&#39;s work") {
		t.Error("activity must hold this agent and its subagents only")
	}
	if strings.Contains(body, wsXSSPayload) {
		t.Fatal("untrusted text rendered unescaped")
	}
}

type fakePanel struct {
	got    PanelRequest
	result PanelResult
}

func (f *fakePanel) Panel(_ *http.Request, _ web.Page, request PanelRequest) PanelResult {
	f.got = request
	return f.result
}

func TestWorkspacePanelGetsTheChoiceAndTheLastConsoleLine(t *testing.T) {
	panel := &fakePanel{result: PanelResult{Mode: panelModeLead, Title: "Lead · Opus", LeadID: "lead-9", AgentID: "lead-1", Body: func(footer template.HTML) template.HTML { return "<div id=\"the-chat\">" + footer + "</div>" }}}
	mux := http.NewServeMux()
	ws := radarWorkspace()
	RegisterWorkspace(mux, WorkspaceDeps{Workspace: &fakeWorkspace{ws: ws}, Panel: panel, Renderer: mustRenderer(t), Bundle: mustBundle(t), Now: func() time.Time { return testNow }})

	body := get(t, mux, "/workspace?lead=lead-9", englishHeaders).Body.String()

	if panel.got != (PanelRequest{Lead: "lead-9", Fallback: "lead-1"}) {
		t.Errorf("panel asked with %+v", panel.got)
	}
	for _, want := range []string{`data-address="/workspace?lead=lead-9"`, `href="/chat?lead=lead-9"`, `id="the-chat"`, `id="ws-panel-last"`, `id="ws-panel-delegated"`, `id="ws-panel-running"`, "Expand console ↗"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s", want)
		}
	}
}

func TestPanelShowsAtMostTwoNewestRunningDelegatedSubagentsInChat(t *testing.T) {
	ws := richWorkspace()
	ws.TerminalID = "lead-1"
	ws.Recent = []agentsapp.Summary{
		{ID: "lead-1", Kind: agentsapp.KindLead, Status: agentsapp.StatusRunning, FirstSeen: testNow, LastActivity: testNow},
		{ID: "sub-new-1", ParentID: "lead-1", Kind: agentsapp.KindSubagent, AgentType: "general", Model: "claude-sonnet-4-5", ModelFamily: "sonnet", Tokens: agentsdomain.TokenUsage{Input: 12000}, Status: agentsapp.StatusRunning, FirstSeen: testNow, LastActivity: testNow},
		{ID: "sub-new-2", ParentID: "lead-1", Kind: agentsapp.KindSubagent, AgentType: "Explore", Model: "claude-haiku-4-5", ModelFamily: "haiku", Tokens: agentsdomain.TokenUsage{Input: 8000}, Status: agentsapp.StatusRunning, FirstSeen: testNow.Add(-time.Minute), LastActivity: testNow.Add(-time.Minute)},
		{ID: "sub-old-3", ParentID: "lead-1", Kind: agentsapp.KindSubagent, AgentType: "Plan", Model: "claude-opus-4-5", ModelFamily: "opus", Tokens: agentsdomain.TokenUsage{Input: 5000}, Status: agentsapp.StatusRunning, FirstSeen: testNow.Add(-2 * time.Minute), LastActivity: testNow.Add(-2 * time.Minute)},
		{ID: "sub-done", ParentID: "lead-1", Kind: agentsapp.KindSubagent, AgentType: "tdd-guide", Model: "claude-sonnet-4-5", ModelFamily: "sonnet", Tokens: agentsdomain.TokenUsage{Input: 4000}, Status: agentsapp.StatusFinished, FirstSeen: testNow, LastActivity: testNow},
	}
	panel := &fakePanel{result: PanelResult{Mode: panelModeAgent, Title: "Lead · Opus", AgentID: "lead-1", Body: func(footer template.HTML) template.HTML { return `<div id="the-chat">` + footer + `</div>` }}}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{Workspace: &fakeWorkspace{ws: ws}, Panel: panel, Renderer: mustRenderer(t), Bundle: mustBundle(t), Now: func() time.Time { return testNow }})

	body := get(t, mux, "/workspace?agent=lead-1", englishHeaders).Body.String()

	if got := strings.Count(body, `class="ws-del-row"`); got != 2 {
		t.Fatalf("delegated rows = %d, want 2", got)
	}
	for _, want := range []string{"sub-new-1", "sub-new-2", "Delegated to", "Inspect console", "ws-chip-dot", "ws-tab-dot"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if strings.Contains(body, `href="/workspace?agent=sub-old-3">Inspect console`) || strings.Contains(body, `href="/workspace?agent=sub-done">Inspect console`) {
		t.Error("third or finished subagent must not appear in the chat delegated strip")
	}
}

func TestOldPanelLinksOpenTheWorkspaceWithThatConversation(t *testing.T) {
	cases := map[string]string{
		"/workspace?panel=chat":                    "/workspace",
		"/workspace?panel=chat&new=1":              "/workspace?new=1",
		"/workspace?panel=chat&lead=lead-1":        "/workspace?lead=lead-1",
		"/workspace?panel=chat&agent=agent-1":      "/workspace?agent=agent-1",
		"/workspace?panel=chat&lead=x%20y&agent=a": "/workspace?lead=x+y",
	}
	handler := newWorkspaceTestHandler(t, &fakeWorkspace{ws: richWorkspace()})
	for target, want := range cases {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf("%s -> %d %q, want 303 %q", target, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

type fakeChatPanel struct {
	result ChatPanelResult
}

func (f *fakeChatPanel) Index(_ *http.Request) ChatPanelResult {
	return f.result
}

func TestDashboardDoesNotImportLeadchat(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		for _, imp := range file.Imports {
			if strings.Contains(imp.Path.Value, "internal/leadchat") {
				t.Errorf("%s imports %s", path, imp.Path.Value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
