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

	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var (
	scriptTagPattern = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	selectedRowMatch = regexp.MustCompile(`ws-agent-row is-selected" href="[^"]*" data-search="[^"]*" aria-current="true"`)
	currentNavMatch  = regexp.MustCompile(`href="/workspace"[^>]*aria-current="page"`)
	graphNodeMatch   = regexp.MustCompile(`class="ws-pill `)
	wsKeyUsage       = regexp.MustCompile(`"(ws\.[a-z0-9.]+)"`)
)

func TestWorkspaceRendersOKWithRichData(t *testing.T) {
	fake := &fakeWorkspace{ws: richWorkspace()}
	rec := get(t, newWorkspaceTestHandler(t, fake), "/workspace", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{`class="workspace-body"`, `id="live"`, `id="agent-search"`, `id="live-indicator"`, "workspace.js"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if fake.calls != 1 || fake.gotNow != testNow {
		t.Errorf("usecase calls=%d now=%v", fake.calls, fake.gotNow)
	}
}

func TestWorkspaceLimitKPIsRenderOnlyWhenSet(t *testing.T) {
	withoutLimits := richWorkspace()
	withoutLimits.Limits = application.Limits{}

	hidden := getWorkspace(t, &fakeWorkspace{ws: withoutLimits}, "/workspace")
	if strings.Contains(hidden, "Hạn mức 5 giờ") || strings.Contains(hidden, "Hạn mức 7 ngày") {
		t.Error("limit KPIs rendered without limits")
	}

	shown := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")
	for _, want := range []string{"Hạn mức 5 giờ", "Hạn mức 7 ngày", "64%", "38%"} {
		if !strings.Contains(shown, want) {
			t.Errorf("limit output missing %q", want)
		}
	}
}

func TestWorkspaceShowsOneLimitWithoutTheOther(t *testing.T) {
	onlyFive := richWorkspace()
	onlyFive.Limits.SevenDay = nil

	body := getWorkspace(t, &fakeWorkspace{ws: onlyFive}, "/workspace")

	if !strings.Contains(body, "Hạn mức 5 giờ") || strings.Contains(body, "Hạn mức 7 ngày") {
		t.Error("want only the 5-hour limit")
	}
}

func TestWorkspaceSelectedRowIsMarkedCurrent(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace?agent=agent-1")

	if !selectedRowMatch.MatchString(body) {
		t.Fatal("selected agent row missing is-selected and aria-current")
	}
	if !strings.Contains(body, `href="/workspace?agent=agent-2"`) {
		t.Error("unselected agent row link missing")
	}
}

func TestWorkspaceTerminalOnlyWithSelectedAgent(t *testing.T) {
	selected := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace?agent=agent-1")
	for _, want := range []string{
		`id="terminal"`,
		`data-agent-id="agent-1"`,
		`data-messages-url="/api/agents/agent-1/messages"`,
		`data-stream-url="/api/events?agent=agent-1"`,
		`data-label-lines="%d dòng`,
		"Hội thoại · tdd-guide",
	} {
		if !strings.Contains(selected, want) {
			t.Errorf("terminal output missing %q", want)
		}
	}

	empty := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")
	if strings.Contains(empty, `id="terminal"`) {
		t.Error("terminal rendered without a selected agent")
	}
	if !strings.Contains(empty, "Chọn một agent để xem hội thoại") {
		t.Error("empty-state message missing")
	}
}

func TestWorkspaceUnknownSelectedAgentFallsBackToID(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace?agent=ghost-9")

	if !strings.Contains(body, `data-agent-id="ghost-9"`) {
		t.Error("terminal should still render for an unknown selected id")
	}
	if !strings.Contains(body, `<h2 id="h-chat" class="qw-panel-title">ghost-9</h2>`) {
		t.Error("terminal title should fall back to the id")
	}
}

func TestWorkspaceInvalidAgentParamIsIgnored(t *testing.T) {
	cases := map[string]string{
		"invalid characters": "/workspace?agent=bad%20id",
		"too long":           "/workspace?agent=" + strings.Repeat("a", 129),
		"script payload":     "/workspace?agent=%3Cscript%3E",
		"missing":            "/workspace",
	}
	for name, target := range cases {
		t.Run(name, func(t *testing.T) {
			fake := &fakeWorkspace{ws: richWorkspace()}
			getWorkspace(t, fake, target)
			if fake.gotID != "" {
				t.Errorf("usecase received %q, want empty", fake.gotID)
			}
		})
	}
}

func TestWorkspaceValidAgentParamReachesUseCase(t *testing.T) {
	fake := &fakeWorkspace{ws: richWorkspace()}
	getWorkspace(t, fake, "/workspace?agent=dev.lead_01-a")
	if fake.gotID != "dev.lead_01-a" {
		t.Errorf("usecase received %q", fake.gotID)
	}
}

func TestWorkspaceGraphRendersOneNodePerGraphNode(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")
	if got := len(graphNodeMatch.FindAllString(body, -1)); got != 4 {
		t.Errorf("graph pills = %d, want 4", got)
	}
}

func TestWorkspaceGraphCapsNodesAtTwelve(t *testing.T) {
	ws := richWorkspace()
	ws.Graph.Nodes = make([]application.GraphNode, 14)
	for i := range ws.Graph.Nodes {
		ws.Graph.Nodes[i] = application.GraphNode{Type: "general-purpose", Family: "haiku"}
	}
	body := getWorkspace(t, &fakeWorkspace{ws: ws}, "/workspace")
	if got := len(graphNodeMatch.FindAllString(body, -1)); got != graphMaxNodes {
		t.Errorf("graph pills = %d, want %d", got, graphMaxNodes)
	}
}

func TestWorkspaceEscapesUntrustedText(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")

	if strings.Contains(body, wsXSSPayload) {
		t.Fatal("raw XSS payload rendered unescaped")
	}
	if !strings.Contains(body, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Error("escaped payload not found")
	}
}

func TestWorkspaceHasNoInlineStylesOrScripts(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")

	if strings.Contains(body, " style=") {
		t.Error("output contains a style attribute")
	}
	if strings.Contains(strings.ToLower(body), "<style") {
		t.Error("output contains a <style> element")
	}
	for _, tag := range scriptTagPattern.FindAllString(body, -1) {
		if !strings.Contains(tag, " src=") {
			t.Errorf("output contains an inline script tag %q", tag)
		}
	}
}

func TestWorkspaceRendersFeedAndModels(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")
	for _, want := range []string{
		"Nhận việc TM-18",
		"Hoàn tất · 7 test PASS",
		"ws-fill bg-opus pct-68",
		"≈$2.17",
		"73.200",
		"Opus chiếm 68%",
		"12,4K",
		`title="12.400"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestWorkspaceNavMarksWorkspaceCurrent(t *testing.T) {
	body := getWorkspace(t, &fakeWorkspace{ws: richWorkspace()}, "/workspace")
	if !currentNavMatch.MatchString(body) {
		t.Error("workspace nav link is not marked aria-current")
	}
	if !strings.Contains(body, `action="/auth/logout"`) {
		t.Error("logout form missing")
	}
}

func TestWorkspaceRendersEnglishFromAcceptLanguage(t *testing.T) {
	body := getWorkspaceEnglish(t, richWorkspace())

	for _, want := range []string{"Running agents", "Tokens by model"} {
		if !strings.Contains(body, want) {
			t.Errorf("english body missing %q", want)
		}
	}
	if strings.Contains(body, "Sơ đồ đội") {
		t.Error("vietnamese title leaked into english page")
	}
}

func TestWorkspaceEnglishTerminalEmptyState(t *testing.T) {
	body := getWorkspaceEnglish(t, richWorkspace())
	if !strings.Contains(body, "Select an agent to view its conversation") {
		t.Error("english empty-state message missing")
	}
}

func getWorkspaceEnglish(t *testing.T, ws application.Workspace) string {
	t.Helper()
	handler := newWorkspaceTestHandler(t, &fakeWorkspace{ws: ws})
	return get(t, handler, "/workspace", map[string]string{"Accept-Language": "en"}).Body.String()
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
	gotLeadID string
	gotForce  bool
	result    ChatPanelResult
	err       error
}

func (f *fakeChatPanel) RenderPanel(_ *http.Request, _ web.Page, leadID string, forceAgent bool) (ChatPanelResult, error) {
	f.gotLeadID = leadID
	f.gotForce = forceAgent
	return f.result, f.err
}

func TestWorkspaceRendersChatPanelOutsideLiveAndLinksManagedAgent(t *testing.T) {
	chat := &fakeChatPanel{
		result: ChatPanelResult{
			HTML:             template.HTML(`<div id="chat-root">chat-body</div>`),
			HasSelectedLead:  true,
			SelectedLeadID:   "lead-1",
			LeadByCLISession: map[string]string{"agent-1": "lead-1"},
		},
	}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{
		Workspace: &fakeWorkspace{ws: richWorkspace()},
		Chat:      chat,
		Renderer:  mustRenderer(t),
		Bundle:    mustBundle(t),
		Now:       func() time.Time { return testNow },
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspace?lead=lead-1", nil))
	body := rec.Body.String()

	if rec.Code != http.StatusOK || chat.gotLeadID != "lead-1" || chat.gotForce {
		t.Fatalf("code=%d lead=%q force=%v", rec.Code, chat.gotLeadID, chat.gotForce)
	}
	if !strings.Contains(body, `id="chat-root"`) || strings.Contains(body, `id="terminal"`) {
		t.Fatalf("expected chat panel instead of read-only terminal")
	}
	if !strings.Contains(body, `href="/workspace?lead=lead-1"`) {
		t.Fatalf("expected agent row to link to managed lead")
	}
	if strings.Contains(body, `href="/chat"`) {
		t.Fatalf("nav must not contain /chat link")
	}
	if !strings.Contains(body, `id="qw-chat-badge"`) {
		t.Fatalf("expected approval badge on workspace nav")
	}
}

func TestWorkspaceAgentQueryForcesReadOnlyTerminalWithChatHead(t *testing.T) {
	chat := &fakeChatPanel{
		result: ChatPanelResult{
			HasLeads: true,
			HeadHTML: template.HTML(`<div class="chat-bar">chips</div>`),
		},
	}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{
		Workspace: &fakeWorkspace{ws: richWorkspace()},
		Chat:      chat,
		Renderer:  mustRenderer(t),
		Bundle:    mustBundle(t),
		Now:       func() time.Time { return testNow },
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspace?agent=agent-1", nil))
	body := rec.Body.String()

	if !chat.gotForce {
		t.Fatal("expected forceAgent=true for ?agent= query")
	}
	if !strings.Contains(body, `id="chat-root"`) || !strings.Contains(body, `class="chat-bar"`) || !strings.Contains(body, `id="terminal"`) {
		t.Fatal("expected chip bar and read-only terminal when managed leads exist")
	}
}

func TestWorkspaceAgentQueryWithoutLeadsPutsNewButtonInHeading(t *testing.T) {
	chat := &fakeChatPanel{
		result: ChatPanelResult{
			NewButtonHTML: template.HTML(`<button id="chat-new-toggle">+ New lead</button>`),
			StartFormHTML: template.HTML(`<form id="chat-start" hidden></form>`),
			Labels:        `{}`,
		},
	}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, WorkspaceDeps{
		Workspace: &fakeWorkspace{ws: richWorkspace()},
		Chat:      chat,
		Renderer:  mustRenderer(t),
		Bundle:    mustBundle(t),
		Now:       func() time.Time { return testNow },
	})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspace?agent=agent-1", nil))
	body := rec.Body.String()

	if strings.Contains(body, `class="chat-bar"`) {
		t.Fatal("must not render empty chat-bar when there are no managed leads")
	}
	if !strings.Contains(body, `id="chat-root"`) || !strings.Contains(body, `id="chat-new-toggle"`) || !strings.Contains(body, `id="chat-start"`) || !strings.Contains(body, `id="terminal"`) {
		t.Fatal("expected inline new-lead button, start form, and read-only terminal")
	}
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
