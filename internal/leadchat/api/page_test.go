package api

import (
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
)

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

func renderPanelFor(t *testing.T, env testEnv, lang, leadID string, forceAgent bool) PanelResult {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/workspace", nil)
	req.Header.Set("Accept-Language", lang)
	page := web.NewPage(env.deps.Bundle, req, "ws.title", "workspace-body").WithNav("workspace")
	res, err := NewPanel(env.deps).RenderPanel(req, page, leadID, forceAgent)
	if err != nil {
		t.Fatalf("RenderPanel: %v", err)
	}
	return res
}

func TestChatRouteRedirectsToWorkspaceWithValidatedLead(t *testing.T) {
	env := newEnv(t, nil)
	cases := []struct {
		target string
		want   string
	}{
		{"/chat", "/workspace?panel=chat"},
		{"/chat?lead=" + testLeadID, "/workspace?panel=chat&lead=" + testLeadID},
		{"/chat?lead=bad!id", "/workspace?panel=chat"},
		{"/chat?lead=" + strings.Repeat("a", 65), "/workspace?panel=chat"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		rec := httptest.NewRecorder()
		env.mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != tc.want {
			t.Fatalf("GET %s = %d %q, want 303 %q", tc.target, rec.Code, rec.Header().Get("Location"), tc.want)
		}
	}
}

func TestChatRouteRequiresAuthentication(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.UserOf = func(*http.Request) string { return "" }
	})
	req := httptest.NewRequest(http.MethodGet, "/chat?lead="+testLeadID, nil)
	rec := httptest.NewRecorder()
	env.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestPanelReturnsEmptyWhenUnauthenticated(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.UserOf = func(*http.Request) string { return "" }
	})
	res := renderPanelFor(t, env, "en", testLeadID, false)
	if res.HasSelectedLead || res.HTML != "" || res.HeadHTML != "" || len(res.LeadByCLISession) != 0 {
		t.Fatalf("unauthenticated panel leaked data: %+v", res)
	}
}

func TestPanelSelectionOrderWaitingThenNewestThenFallback(t *testing.T) {
	older := application.SessionInfo{ID: "lead-old", Project: "a", State: domain.StateIdle, StartedAt: testNow.Add(-2 * time.Hour)}
	newest := application.SessionInfo{ID: "lead-new", Project: "b", State: domain.StateBusy, StartedAt: testNow.Add(-10 * time.Minute), CLISessionID: "cli-b"}
	waiting := application.SessionInfo{ID: "lead-wait", Project: "c", State: domain.StateWaitingApproval, StartedAt: testNow.Add(-time.Hour)}

	envWaiting := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{older, newest, waiting}}
	})
	res := renderPanelFor(t, envWaiting, "en", "", false)
	if !res.HasSelectedLead || res.SelectedLeadID != "lead-wait" {
		t.Fatalf("waiting selection = %+v, want lead-wait", res.SelectedLeadID)
	}
	if res.LeadByCLISession["cli-b"] != "lead-new" {
		t.Fatalf("LeadByCLISession = %v", res.LeadByCLISession)
	}

	envNewest := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{older, newest}}
	})
	res = renderPanelFor(t, envNewest, "en", "", false)
	if !res.HasSelectedLead || res.SelectedLeadID != "lead-new" {
		t.Fatalf("newest selection = %+v, want lead-new", res.SelectedLeadID)
	}

	stopped := application.SessionInfo{ID: testLeadID, Project: "d", State: domain.StateStopped, StartedAt: testNow}
	envStopped := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{stopped}}
	})
	if res = renderPanelFor(t, envStopped, "en", "", false); res.HasSelectedLead {
		t.Fatalf("a stopped lead was opened by default: %q", res.SelectedLeadID)
	}
	if res = renderPanelFor(t, envStopped, "en", testLeadID, false); res.SelectedLeadID != testLeadID {
		t.Fatalf("a stopped lead cannot be opened by its link")
	}

	resForced := renderPanelFor(t, envNewest, "en", "", true)
	if resForced.HasSelectedLead || resForced.HeadHTML == "" {
		t.Fatalf("forceAgent should return HeadHTML without selected lead")
	}

	envEmpty := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: nil}
	})
	res = renderPanelFor(t, envEmpty, "en", "", false)
	if res.HasSelectedLead || res.HasLeads || res.HeadHTML != "" || res.NewButtonHTML == "" || res.StartFormHTML == "" {
		t.Fatalf("empty leads should return inline button and form without chip bar: %+v", res)
	}
}

func TestPanelRendersBothLanguagesAndClosedContextDetails(t *testing.T) {
	env := newEnv(t, nil)
	vi := string(renderPanelFor(t, env, "vi", testLeadID, false).HTML)
	en := string(renderPanelFor(t, env, "en", testLeadID, false).HTML)

	for _, want := range []string{chatLogMarker, `href="/workspace?lead=` + testLeadID + `"`, `<details id="chat-context" class="chat-details">`, "Phiên này"} {
		if !strings.Contains(vi, want) {
			t.Fatalf("vi panel missing %q", want)
		}
	}
	if !strings.Contains(en, "This session") || strings.Contains(en, `id="chat-context" open`) {
		t.Fatalf("en panel missing closed context details")
	}
	for _, leaked := range []string{"chat.leads.", "chat.context.", "chat.main."} {
		if strings.Contains(en, leaked) || strings.Contains(vi, leaked) {
			t.Fatalf("untranslated key %q leaked", leaked)
		}
	}
}

func TestPanelEscapesXSSAndHasNoInlineStyleOrScript(t *testing.T) {
	env := xssEnv(t)
	body := string(renderPanelFor(t, env, "vi", testLeadID, false).HTML)
	if strings.Contains(body, xssPayload) {
		t.Fatal("raw script payload rendered")
	}
	if !strings.Contains(body, xssEscaped) {
		t.Fatal("escaped payload missing")
	}
	if strings.Contains(body, " style=") || strings.Contains(body, "<script") {
		t.Fatal("inline style or script rendered")
	}
}

func TestPanelShowsProjectConfigHintWhenNoProjectsConfigured(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Projects = fakeProjects{projects: nil, models: []string{"opus"}}
	})
	body := string(renderPanelFor(t, env, "en", testLeadID, false).HTML)
	if !strings.Contains(body, "QW_LEAD_PROJECTS") || strings.Contains(body, `id="chat-start-project"`) {
		t.Fatalf("expected QW_LEAD_PROJECTS hint without select")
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
