package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	xssPayload     = "<script>alert(1)</script>"
	xssEscaped     = "&lt;script&gt;alert(1)&lt;/script&gt;"
	subagentID     = "agent-sub-1"
	terminalID     = "agent-term-1"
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
		d.Terminal = fakeTerminal{sessions: []TerminalSession{
			{ID: subagentID, Project: "thiepmoi", Model: "haiku", Team: "dev", Status: "running", ParentID: testCLISessID, Type: "general-purpose"},
			{ID: terminalID, Project: "demo", Model: "opus", Team: "qa", Status: "finished"},
		}}
	})
}

func pageGet(t *testing.T, env testEnv, target, lang string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Accept-Language", lang)
	rec := httptest.NewRecorder()
	env.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body=%s", rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func TestPageRendersInVietnameseAndEnglish(t *testing.T) {
	env := newEnv(t, nil)
	vi := pageGet(t, env, "/chat", "vi")
	en := pageGet(t, env, "/chat", "en")
	if !strings.Contains(vi, "DASHBOARD QUẢN LÝ") {
		t.Fatalf("vi copy missing")
	}
	if !strings.Contains(en, "DASHBOARD · CHAT ENABLED") {
		t.Fatalf("en copy missing")
	}
}

func TestPageEscapesXSSPayloadsInProjectSummaryAndAudit(t *testing.T) {
	env := xssEnv(t)
	body := pageGet(t, env, "/chat?lead="+testLeadID, "vi")
	if strings.Contains(body, xssPayload) {
		t.Fatalf("raw script payload rendered")
	}
	if !strings.Contains(body, xssEscaped) {
		t.Fatalf("escaped payload missing")
	}
}

func TestPageHasNoInlineStyleOrScript(t *testing.T) {
	env := xssEnv(t)
	body := pageGet(t, env, "/chat?lead="+testLeadID, "vi")
	if strings.Contains(body, " style=") {
		t.Fatal("inline style attribute rendered")
	}
	if strings.Contains(body, "<style") {
		t.Fatal("inline style block rendered")
	}
	if strings.Contains(strings.ToLower(body), "<script>") {
		t.Fatal("inline script block rendered")
	}
}

func TestPageChatLogOnlyWhenLeadSelected(t *testing.T) {
	env := newEnv(t, nil)
	if body := pageGet(t, env, "/chat", "vi"); strings.Contains(body, chatLogMarker) {
		t.Fatal("chat-log present without a selected lead")
	}
	if body := pageGet(t, env, "/chat?lead="+testLeadID, "vi"); !strings.Contains(body, chatLogMarker) {
		t.Fatal("chat-log missing for selected lead")
	}
}

func TestPageIgnoresInvalidOrUnknownLeadParam(t *testing.T) {
	env := newEnv(t, nil)
	for _, target := range []string{"/chat?lead=bad!id", "/chat?lead=unknown", "/chat?lead=" + strings.Repeat("a", 65)} {
		if body := pageGet(t, env, target, "vi"); strings.Contains(body, chatLogMarker) {
			t.Fatalf("%s selected a lead", target)
		}
	}
}

func TestPageTerminalSessionsAreReadOnlyLinks(t *testing.T) {
	env := xssEnv(t)
	body := pageGet(t, env, "/chat", "vi")
	if !strings.Contains(body, `href="/agents/`+terminalID+`"`) {
		t.Fatal("terminal link missing")
	}
	if strings.Contains(body, `id="chat-input"`) {
		t.Fatal("compose box rendered without a selected lead")
	}
}

func TestPageSubagentsFilterByLeadCLISession(t *testing.T) {
	env := xssEnv(t)
	body := pageGet(t, env, "/chat?lead="+testLeadID, "vi")
	if !strings.Contains(body, `href="/agents/`+subagentID+`"`) {
		t.Fatal("subagent of selected lead missing")
	}
	if n := strings.Count(body, `/agents/`+terminalID); n != 1 {
		t.Fatalf("unrelated terminal session appears %d times, want only the read-only list entry", n)
	}
}

func TestPageAuditShowsNewestTenOnly(t *testing.T) {
	entries := make([]domain.AuditEntry, 0, 12)
	for i := 0; i < 12; i++ {
		entries = append(entries, domain.AuditEntry{At: testNow.Add(time.Duration(i) * time.Minute), Tool: "Tool" + strings.Repeat("x", i), Outcome: domain.AuditAllow})
	}
	calls := &fakeCalls{}
	env := newEnv(t, func(d *Deps) { d.Audit = fakeAudit{calls: calls, entries: entries} })
	pageGet(t, env, "/chat", "vi")
	if calls.limit != recentAuditRows {
		t.Fatalf("audit limit %d want %d", calls.limit, recentAuditRows)
	}
}

func TestPageOmitsProjectDirsOfOtherSessions(t *testing.T) {
	other := baseSession()
	other.ID = otherLeadID
	other.Dir = otherDir
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{baseSession(), other}}
	})
	body := pageGet(t, env, "/chat?lead="+testLeadID, "vi")
	if strings.Contains(body, otherDir) || strings.Contains(body, catalogDir) {
		t.Fatal("other session dir or catalog dir rendered")
	}
}

func TestPageHasNoUntranslatedKeys(t *testing.T) {
	env := xssEnv(t)
	body := pageGet(t, env, "/chat?lead="+testLeadID, "en")
	for _, leaked := range []string{"chat.leads.", "chat.context.", "chat.main."} {
		if strings.Contains(body, leaked) {
			t.Fatalf("untranslated key %q leaked into page", leaked)
		}
	}
}

func TestPageShowsPartialAuditNoticeOnlyWhenPartial(t *testing.T) {
	const notice = "Showing part of the history"
	for _, partial := range []bool{true, false} {
		env := newEnv(t, func(d *Deps) { d.Audit = fakeAudit{calls: &fakeCalls{}, partial: partial} })
		body := pageGet(t, env, "/chat", "en")

		if got := strings.Contains(body, notice); got != partial {
			t.Fatalf("partial=%v: notice rendered=%v", partial, got)
		}
	}
}

func TestPageListsAndAuditsOnlyCallerUser(t *testing.T) {
	calls := &fakeCalls{}
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: calls, sessions: []application.SessionInfo{baseSession()}}
		d.Audit = fakeAudit{calls: calls}
		d.UserOf = func(*http.Request) string { return otherUser }
	})
	pageGet(t, env, "/chat", "vi")
	if calls.user != otherUser {
		t.Fatalf("page user = %q want %q", calls.user, otherUser)
	}
}
