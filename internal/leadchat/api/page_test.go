package api

import (
	"fmt"
	"go/parser"
	"go/token"
	"html"
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	xssPayload     = "<script>alert(1)</script>"
	xssEscaped     = "&lt;script&gt;alert(1)&lt;/script&gt;"
	chatLogMarker  = `id="chat-log"`
	xssProjectName = "evil" + xssPayload
	subagentID     = "sub-1"
)

type fakeRecorded struct {
	agents []application.RecordedAgent
}

func (f fakeRecorded) Recent(time.Time) []application.RecordedAgent { return f.agents }

func (f fakeRecorded) Find(id string, _ time.Time) (application.RecordedAgent, bool) {
	for _, a := range f.agents {
		if a.ID == id {
			return a, true
		}
	}
	return application.RecordedAgent{}, false
}

type fakeCompanion struct {
	html template.HTML
	err  error
}

func (f fakeCompanion) Render(*http.Request, web.Page) (template.HTML, error) {
	return f.html, f.err
}

func xssEnv(t *testing.T) testEnv {
	t.Helper()
	session := baseSession()
	session.Project = xssProjectName
	session.Dir = "/home/u/" + xssPayload
	return newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{session}}
		d.Projects = fakeProjects{projects: []domain.Project{{Name: xssProjectName}}, models: []string{"opus"}}
		d.Audit = fakeAudit{calls: &fakeCalls{}, entries: []domain.AuditEntry{{
			At: testNow, Tool: "Bash", Summary: xssPayload, Outcome: domain.AuditAllow,
		}}}
	})
}

func chatBody(t *testing.T, env testEnv, target string) string {
	t.Helper()
	rec := env.get(t, target)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
	}
	return rec.Body.String()
}

func TestChatPageRequiresAuthentication(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.UserOf = func(*http.Request) string { return "" }
	})
	rec := env.get(t, "/chat?lead="+testLeadID)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestLeadIndexIsEmptyWhenUnauthenticated(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.UserOf = func(*http.Request) string { return "" }
	})
	byCLI, waiting := NewLeadIndex(env.deps).Index(httptest.NewRequest(http.MethodGet, "/workspace", nil))
	if len(byCLI) != 0 || len(waiting) != 0 {
		t.Fatalf("unauthenticated index leaked data: %v %v", byCLI, waiting)
	}
}

func TestLeadIndexMapsManagedLeadsAndWaitingApprovals(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{
			{ID: "lead-1", CLISessionID: "cli-1", State: domain.StateWaitingApproval},
			{ID: "lead-2", CLISessionID: "cli-2", State: domain.StateBusy},
		}}
	})
	byCLI, waiting := NewLeadIndex(env.deps).Index(httptest.NewRequest(http.MethodGet, "/workspace", nil))
	if byCLI["cli-1"] != "lead-1" || byCLI["cli-2"] != "lead-2" || !waiting["cli-1"] || waiting["cli-2"] {
		t.Fatalf("index = %v / %v", byCLI, waiting)
	}
}

func TestChatPageSelectionOrderWaitingThenNewestThenFallback(t *testing.T) {
	older := application.SessionInfo{ID: "leadold", Project: "a", State: domain.StateIdle, StartedAt: testNow.Add(-2 * time.Hour)}
	newest := application.SessionInfo{ID: "lead-new", Project: "b", State: domain.StateBusy, StartedAt: testNow.Add(-10 * time.Minute)}
	waiting := application.SessionInfo{ID: "lead-wait", Project: "c", State: domain.StateWaitingApproval, StartedAt: testNow.Add(-time.Hour)}
	list := []application.SessionInfo{older, newest, waiting}

	cases := map[string]struct {
		target string
		want   string
	}{
		"waiting wins":       {"/chat", "lead-wait"},
		"requested lead":     {"/chat?lead=leadold", "leadold"},
		"unknown lead blank": {"/chat?lead=missing", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := newEnv(t, func(d *Deps) {
				d.List = fakeList{calls: &fakeCalls{}, sessions: list}
			})
			body := chatBody(t, env, tc.target)
			got := ""
			if strings.Contains(body, `data-lead-id="`) {
				got = between(body, `id="chat-root" class="chat-root" data-lead-id="`, `"`)
			}
			if got != tc.want {
				t.Fatalf("selected lead = %q, want %q", got, tc.want)
			}
		})
	}
}

func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	rest := s[i+len(start):]
	j := strings.Index(rest, end)
	if j < 0 {
		return ""
	}
	return rest[:j]
}

func TestChatPageRendersLeadThreadsAndContextInBothLanguages(t *testing.T) {
	env := newEnv(t, nil)
	vi := chatBody(t, env, "/chat?lead="+testLeadID)
	en := chatBodyWithLang(t, env, "en", "/chat?lead="+testLeadID)

	for _, want := range []string{chatLogMarker, `href="/chat?lead=` + testLeadID + `"`, `id="chat-context"`, `data-group="leads"`} {
		if !strings.Contains(vi, want) || !strings.Contains(en, want) {
			t.Fatalf("page missing %q", want)
		}
	}
	for _, leaked := range []string{">chat.threads.", ">chat.context.", ">chat.page.", ">chat.new."} {
		if strings.Contains(en, leaked) || strings.Contains(vi, leaked) {
			t.Fatalf("untranslated key %q leaked", leaked)
		}
	}
}

func chatBodyWithLang(t *testing.T, env testEnv, lang, target string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Accept-Language", lang)
	rec := httptest.NewRecorder()
	env.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s (%s) status = %d", target, lang, rec.Code)
	}
	return rec.Body.String()
}

func TestChatPageEscapesXSSAndHasNoInlineStyleOrScript(t *testing.T) {
	body := chatBody(t, xssEnv(t), "/chat?lead="+testLeadID)
	if strings.Contains(body, xssPayload) {
		t.Fatal("raw script payload rendered")
	}
	if !strings.Contains(body, xssEscaped) {
		t.Fatal("escaped payload missing")
	}
	if strings.Contains(body, " style=") {
		t.Fatal("inline style rendered")
	}
	assertOnlyPageScripts(t, body)
}

func TestChatPageNewLeadShowsStartFormOrProjectConfigHint(t *testing.T) {
	env := newEnv(t, nil)
	body := chatBody(t, env, "/chat?new=1")
	if !strings.Contains(body, `id="chat-start"`) || strings.Contains(body, `id="chat-log"`) {
		t.Fatal("/chat?new=1 must show the start form and no conversation")
	}

	empty := newEnv(t, func(d *Deps) {
		d.Projects = fakeProjects{projects: nil, models: []string{"opus"}}
	})
	body = chatBody(t, empty, "/chat?new=1")
	if !strings.Contains(body, "QW_LEAD_PROJECTS") || strings.Contains(body, `id="chat-start-project"`) {
		t.Fatal("expected QW_LEAD_PROJECTS hint without select")
	}
}

func TestChatPageAgentIsReadOnlyAndLinksWorkspace(t *testing.T) {
	agent := application.RecordedAgent{
		ID: subagentID, Project: "thiepmoi", Branch: "feat/QES-149-chat-page", Ticket: "QES-149",
		Source: application.SourceAgy, Model: "Haiku 5.5", Status: "running", Description: "review", Tokens: 1200,
		FirstSeen: testNow,
	}
	env := newEnv(t, func(d *Deps) {
		d.Agents = fakeRecorded{agents: []application.RecordedAgent{agent}}
	})
	body := chatBody(t, env, "/chat?agent="+subagentID)

	for _, want := range []string{`id="terminal"`, `data-messages-url="/api/agents/sub-1/messages"`, `/workspace?agent=sub-1`, "review", `href="/history?selected=sub-1"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("agent page missing %q", want)
		}
	}
	if strings.Contains(body, `id="chat-input"`) || strings.Contains(body, `id="chat-log"`) {
		t.Fatal("agent page must not offer a composer")
	}
}

func TestChatPageRecentThreadsExcludeManagedLeadsAndAreCapped(t *testing.T) {
	var agents []application.RecordedAgent
	for i := range recentLimit + 5 {
		agents = append(agents, application.RecordedAgent{ID: "a" + strings.Repeat("x", i%3), LastActivity: testNow.Add(time.Duration(i) * time.Minute)})
	}
	agents = append(agents, application.RecordedAgent{ID: "cli-1", LastActivity: testNow.Add(time.Hour)})
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{{ID: "lead-1", CLISessionID: "cli-1", State: domain.StateIdle, StartedAt: testNow}}}
		d.Agents = fakeRecorded{agents: agents}
	})
	body := chatBody(t, env, "/chat?new=1")
	if strings.Contains(body, `href="/chat?agent=cli-1"`) {
		t.Fatal("managed lead appeared under Recent")
	}
	if got := strings.Count(body, `href="/chat?agent=`); got != recentLimit {
		t.Fatalf("recent threads = %d, want %d", got, recentLimit)
	}
}

func TestChatPageRendersCompanionCardOutsideContextRegion(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Companion = fakeCompanion{html: template.HTML(`<section id="card-marker" data-companion-card></section>`)}
	})
	body := chatBody(t, env, "/chat?lead="+testLeadID)
	slot := strings.Index(body, `id="chat-companion-slot"`)
	ctx := strings.Index(body, `id="chat-context"`)
	marker := strings.Index(body, `id="card-marker"`)
	if slot < 0 || marker < slot || ctx < 0 || marker < ctx {
		t.Fatalf("companion card not rendered in the slot after context (slot=%d ctx=%d card=%d)", slot, ctx, marker)
	}
}

func TestChatPageSurvivesCompanionFailure(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Companion = fakeCompanion{err: errCompanion{}}
	})
	if body := chatBody(t, env, "/chat?lead="+testLeadID); !strings.Contains(body, `id="chat-log"`) {
		t.Fatal("companion error must not break the page")
	}
}

type errCompanion struct{}

func (errCompanion) Error() string { return "companion down" }

func TestContextRowsOmitValuesThatDoNotExist(t *testing.T) {
	page := web.Page{}
	page.T = func(key string, _ ...any) string { return key }
	page.DateTime = func(time.Time) string { return "dt" }
	page.Num = func(n int64) string { return "n" }
	facts := contextFacts{project: "p", source: application.SourceAgy, tokens: 0}

	rows := facts.rows(page)

	for _, row := range rows {
		if row.Value == "" {
			t.Fatalf("empty row kept: %+v", row)
		}
		if row.Label == "chat.context.tokens" || row.Label == "chat.context.branch" {
			t.Fatalf("missing value rendered: %+v", row)
		}
	}
}

func TestChatPageDoesNotRenderUnknownAgentAsSelected(t *testing.T) {
	env := newEnv(t, nil)
	body := chatBody(t, env, "/chat?agent=nope")
	if strings.Contains(body, `id="terminal"`) {
		t.Fatal("unknown agent must not open a terminal")
	}
}

func TestLeadchatDoesNotImportDashboard(t *testing.T) {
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
			if strings.Contains(imp.Path.Value, "internal/dashboard") {
				t.Errorf("%s imports %s", path, imp.Path.Value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCLIWaitingMapKeysOnlyLeadsWaitingForApproval(t *testing.T) {
	sessions := []application.SessionInfo{
		{ID: "lead-1", CLISessionID: "cli-1", State: domain.StateWaitingApproval},
		{ID: "lead-2", CLISessionID: "cli-2", State: domain.StateBusy},
		{ID: "lead-3", State: domain.StateWaitingApproval},
	}

	got := cliWaitingMap(sessions)

	if len(got) != 1 || !got["cli-1"] {
		t.Fatalf("waiting map = %v, want only cli-1", got)
	}
}

func TestChatPageThreadsViewShowsNoConversation(t *testing.T) {
	env := newEnv(t, nil)
	body := chatBody(t, env, "/chat?threads=1")
	if strings.Contains(body, `id="chat-log"`) || !strings.Contains(body, `data-open="threads"`) {
		t.Fatal("threads=1 must show the thread list alone")
	}
}

func TestLeadThreadsKeepFiveNewestStoppedAndNameLeadsByFirstMessage(t *testing.T) {
	var sessions []application.SessionInfo
	for i := range 7 {
		sessions = append(sessions, application.SessionInfo{
			ID: fmt.Sprintf("stopped%d", i), Project: "p", State: domain.StateStopped, StartedAt: testNow.Add(time.Duration(i) * time.Minute),
		})
	}
	sessions = append(sessions, application.SessionInfo{ID: "busy1", Project: "p", State: domain.StateBusy, StartedAt: testNow, Title: "Review QES-142"})
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: sessions}
	})
	body := chatBody(t, env, "/chat?threads=1")

	visible := body
	if i := strings.Index(body, `<details class="chat-more">`); i >= 0 {
		visible = body[:i]
	}
	if got := strings.Count(visible, `class="chat-thread chat-lead`); got != 6 {
		t.Fatalf("lead rows outside the disclosure = %d, want 1 active + 5 newest stopped", got)
	}
	if !strings.Contains(body, "(2)") {
		t.Fatal("older stopped leads must sit behind a show-more control")
	}
	if !strings.Contains(body, "Review QES-142") {
		t.Fatal("lead title must be the first message")
	}
	if !strings.Contains(body, `data-lead-id="stopped0"`) {
		t.Fatal("older stopped lead must still be in the list behind the control")
	}
}

var scriptTagPattern = regexp.MustCompile(`<script[^>]*>`)

var ownScriptTag = regexp.MustCompile(`^<script src="/static/[A-Za-z0-9_.-]+\.js" defer>$`)

func assertOnlyPageScripts(t *testing.T, body string) {
	t.Helper()
	tags := scriptTagPattern.FindAllString(body, -1)
	if len(tags) == 0 {
		t.Fatal("page has no scripts")
	}
	for _, tag := range tags {
		if !ownScriptTag.MatchString(tag) {
			t.Fatalf("script tag is not one of the page's own external scripts: %s", tag)
		}
	}
}

func TestChatPageLinksEscapeAgentAndLeadIDs(t *testing.T) {
	odd := "a&b#c d"
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{{ID: odd, Project: "p", State: domain.StateIdle, StartedAt: testNow}}}
		d.Agents = fakeRecorded{agents: []application.RecordedAgent{{ID: odd, Project: "p", LastActivity: testNow}}}
	})
	body := chatBody(t, env, "/chat?threads=1")

	for _, want := range []string{"/chat?lead=a%26b%23c+d", "/chat?agent=a%26b%23c+d"} {
		if !strings.Contains(hrefValues(body), want) {
			t.Fatalf("link %q missing; hrefs: %s", want, hrefValues(body))
		}
	}
}

func hrefValues(body string) string {
	var out []string
	for _, raw := range regexp.MustCompile(`href="(/chat\?[^"]*)"`).FindAllStringSubmatch(body, -1) {
		out = append(out, html.UnescapeString(raw[1]))
	}
	return strings.Join(out, "\n")
}

func TestSourceChipIsSkippedWhenUnknownAndReadableWhenNamed(t *testing.T) {
	page := web.Page{T: func(key string, _ ...any) string {
		if key == "chat.source.custom_tool" {
			return "chat.source.custom_tool"
		}
		return key
	}}

	if got := sourceText(page, ""); got != "" {
		t.Fatalf("empty source produced %q", got)
	}
	if got := sourceText(page, "custom_tool"); got != "custom tool" {
		t.Fatalf("fallback = %q, want readable custom tool", got)
	}
	if got := chipsOf(chipView{Text: "p"}, chipView{Text: ""}); len(got) != 1 {
		t.Fatalf("empty chip kept: %+v", got)
	}
}

func TestLeadIndexKeysLeadsWithoutCLISessionByLeadID(t *testing.T) {
	leadByKey, waitingByKey := indexByKey([]application.SessionInfo{
		{ID: "lead-fresh", State: domain.StateWaitingApproval},
		{ID: "lead-known", CLISessionID: "cli-9", State: domain.StateBusy},
	})
	if leadByKey["lead-fresh"] != "lead-fresh" || !waitingByKey["lead-fresh"] {
		t.Fatalf("lead without CLI session not indexed by its lead id: %v %v", leadByKey, waitingByKey)
	}
	if leadByKey["cli-9"] != "lead-known" || waitingByKey["cli-9"] {
		t.Fatalf("known CLI session indexed wrongly: %v %v", leadByKey, waitingByKey)
	}
}
