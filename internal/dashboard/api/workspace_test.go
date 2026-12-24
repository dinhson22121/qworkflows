package api

import (
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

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

func TestWorkspaceRendersMockupLayoutWithoutChatByDefault(t *testing.T) {
	body := getWorkspaceWith(t, richWorkspace(), "/workspace", nil)

	for _, want := range []string{`class="ws-card ws-agents"`, `class="ws-graph-svg"`, `class="ws-card ws-companion qw-companion"`, `class="ws-console-lines"`, `id="ws-head-live"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s", want)
		}
	}
	if strings.Contains(body, `class="ws-card ws-conversation"`) {
		t.Error("chat panel rendered without a choice")
	}
	if !strings.Contains(body, `href="/workspace" aria-current="page"`) || strings.Contains(body, `href="/chat" aria-current`) {
		t.Error("workspace nav must be current by default")
	}
}

func TestWorkspaceAgentCardsShowModelChipAndCommand(t *testing.T) {
	ws := richWorkspace()
	ws.Agents[0].Activity = application.Activity{Kind: "testing", Detail: "go test ./..."}

	body := getWorkspaceWith(t, ws, "/workspace", nil)

	for _, want := range []string{`class="ws-chip ws-chip-working"`, `class="ws-cmd ws-mono"`, `data-tone="working"`, `data-family="haiku"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %s", want)
		}
	}
}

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

func TestWorkspaceCompanionShowsStateAndLinksWaitingLead(t *testing.T) {
	ws := richWorkspace()
	ws.Companion = application.Companion{State: application.CompanionNeeds, Situation: application.SituationWaiting, Agent: application.WorkspaceAgent{ID: "agent-1", Type: "lead", Model: "claude-opus-4-6", Family: "opus"}}
	chat := &fakeChatPanel{result: ChatPanelResult{LeadByCLISession: map[string]string{"agent-1": "lead-9"}}}

	body := getWorkspaceWithHeaders(t, ws, "/workspace", chat, englishHeaders)

	if !regexp.MustCompile(`<p title="[^"]*is waiting for your approval\.">`).MatchString(body) {
		t.Error("companion bubble text must carry the full text in title")
	}
	for _, want := range []string{"Needs you", "is waiting for your approval.", `class="qw-companion-link" href="/chat?lead=lead-9"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestWorkspaceChatQueriesRedirectToChatPage(t *testing.T) {
	cases := map[string]string{
		"/workspace?panel=chat":                    "/chat",
		"/workspace?panel=chat&new=1":              "/chat?new=1",
		"/workspace?panel=chat&lead=lead-1":        "/chat?lead=lead-1",
		"/workspace?lead=lead-1":                   "/chat?lead=lead-1",
		"/workspace?new=1":                         "/chat?new=1",
		"/workspace?panel=chat&agent=agent-1":      "/chat?agent=agent-1",
		"/workspace?panel=chat&lead=x%20y&agent=a": "/chat?lead=x+y",
	}
	for target, want := range cases {
		rec := httptest.NewRecorder()
		mux := http.NewServeMux()
		RegisterWorkspace(mux, WorkspaceDeps{Workspace: &fakeWorkspace{ws: richWorkspace()}, Renderer: mustRenderer(t), Bundle: mustBundle(t), Now: func() time.Time { return testNow }})
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
			t.Errorf("%s -> %d %q, want 303 %q", target, rec.Code, rec.Header().Get("Location"), want)
		}
	}
}

func TestWorkspaceAgentQueryOpensReadOnlyTerminal(t *testing.T) {
	body := getWorkspaceWith(t, richWorkspace(), "/workspace?agent=agent-1", &fakeChatPanel{})

	if !strings.Contains(body, `id="terminal"`) || !strings.Contains(body, `class="ws-card ws-conversation"`) {
		t.Fatal("agent query must open the terminal panel")
	}
	if strings.Contains(body, `data-companion-card`) {
		t.Error("terminal panel must replace the companion column")
	}
}

func TestWorkspaceTerminalButtonClosesPanelWhenOpen(t *testing.T) {
	ws := richWorkspace()
	ws.TerminalID = "lead-1"

	closed := getWorkspaceWith(t, ws, "/workspace", nil)
	open := getWorkspaceWith(t, ws, "/workspace?agent=lead-1", &fakeChatPanel{})

	if !strings.Contains(closed, `href="/workspace?agent=lead-1"`) {
		t.Error("closed panel: Terminal must open the latest lead terminal")
	}
	if !strings.Contains(open, `class="ws-btn" href="/workspace"`) {
		t.Error("open panel: Terminal must close the panel")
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

func TestWorkspaceEscapesUntrustedText(t *testing.T) {
	ws := richWorkspace()
	ws.Console = []application.ConsoleLine{{At: testNow, Type: "x", Kind: "tool", Detail: wsXSSPayload}}

	body := getWorkspaceWith(t, ws, "/workspace", nil)

	if strings.Contains(body, wsXSSPayload) {
		t.Fatal("untrusted text rendered unescaped")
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

	if !strings.Contains(body, "AI Companion") || !strings.Contains(body, "Tokens today:") {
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
