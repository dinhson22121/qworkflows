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

func TestPageShowsProjectConfigHintWhenNoProjectsConfigured(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Projects = fakeProjects{projects: nil, models: []string{"opus"}}
	})
	body := pageGet(t, env, "/chat", "en")
	if !strings.Contains(body, "QW_LEAD_PROJECTS") {
		t.Fatalf("expected QW_LEAD_PROJECTS guidance when no projects configured")
	}
	if strings.Contains(body, `id="chat-start-project"`) {
		t.Fatalf("should not render empty project select")
	}
}

func TestPageTerminalListShowsRunningFirstThenAtMostFiveRecentAndHistoryLink(t *testing.T) {
	sessions := []TerminalSession{
		{ID: "fin-1", Project: "p1", Model: "opus", Status: "finished"},
		{ID: "fin-2", Project: "p2", Model: "opus", Status: "finished"},
		{ID: "fin-3", Project: "p3", Model: "opus", Status: "finished"},
		{ID: "fin-4", Project: "p4", Model: "opus", Status: "finished"},
		{ID: "fin-5", Project: "p5", Model: "opus", Status: "finished"},
		{ID: "fin-6", Project: "p6", Model: "opus", Status: "finished"},
		{ID: "run-1", Project: "live", Model: "sonnet", Status: "running"},
	}
	env := newEnv(t, func(d *Deps) {
		d.Terminal = fakeTerminal{sessions: sessions}
	})
	body := pageGet(t, env, "/chat", "en")
	runPos := strings.Index(body, `href="/agents/run-1"`)
	fin1Pos := strings.Index(body, `href="/agents/fin-1"`)
	if runPos < 0 || fin1Pos < 0 || runPos > fin1Pos {
		t.Fatalf("running session must appear before finished sessions")
	}
	if strings.Contains(body, `href="/agents/fin-6"`) {
		t.Fatalf("finished sessions should be capped at 5")
	}
	if !strings.Contains(body, `href="/history"`) || !strings.Contains(body, "Sonnet · Running") {
		t.Fatalf("expected history link and capitalized model name")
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
	if calls.limit != recentAuditFetch {
		t.Fatalf("audit limit %d want %d", calls.limit, recentAuditFetch)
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

func TestPageAuditDeduplicatesSameRequestID(t *testing.T) {
	entries := []domain.AuditEntry{
		{At: testNow, RequestID: "req-1", Tool: "Bash", Summary: "ls", Outcome: domain.AuditAllow},
		{At: testNow.Add(time.Second), RequestID: "req-1", Tool: "Bash", Summary: "ls", Outcome: domain.AuditAllow},
		{At: testNow.Add(2 * time.Second), RequestID: "req-2", Tool: "Read", Summary: "a.go", Outcome: domain.AuditAllow},
	}
	env := newEnv(t, func(d *Deps) {
		d.Audit = fakeAudit{calls: &fakeCalls{}, entries: entries}
	})
	body := pageGet(t, env, "/chat", "en")
	if n := strings.Count(body, "Bash ls"); n != 1 {
		t.Fatalf("duplicate req-1 rendered %d times, want 1", n)
	}
	if n := strings.Count(body, "Read a.go"); n != 1 {
		t.Fatalf("req-2 rendered %d times, want 1", n)
	}
}

func TestPageModelSelectShowsCapitalizedLabelAndLowercaseValue(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Projects = fakeProjects{
			projects: []domain.Project{{Name: "demo"}},
			models:   []string{"opus", "sonnet"},
		}
	})
	body := pageGet(t, env, "/chat", "en")
	if !strings.Contains(body, `<option value="opus">Opus</option>`) {
		t.Fatalf("expected capitalized model option for opus")
	}
	if !strings.Contains(body, `<option value="sonnet">Sonnet</option>`) {
		t.Fatalf("expected capitalized model option for sonnet")
	}
}

func TestPageAuditTenRequestsWithTwoEntriesEachShowsTenRows(t *testing.T) {
	entries := make([]domain.AuditEntry, 0, 20)
	for i := 0; i < 10; i++ {
		reqID := "req-" + string(rune('a'+i))
		summary := "cmd-" + string(rune('a'+i))
		entries = append(entries,
			domain.AuditEntry{At: testNow, SessionID: "lead-1", RequestID: reqID, Tool: "Bash", Summary: summary, Outcome: domain.AuditAllow},
			domain.AuditEntry{At: testNow.Add(time.Second), SessionID: "lead-1", RequestID: reqID, Tool: "Bash", Summary: summary, Outcome: domain.AuditAllow},
		)
	}
	env := newEnv(t, func(d *Deps) {
		d.Audit = fakeAudit{calls: &fakeCalls{}, entries: entries}
	})
	body := pageGet(t, env, "/chat", "en")
	for i := 0; i < 10; i++ {
		marker := "Bash cmd-" + string(rune('a'+i))
		if n := strings.Count(body, marker); n != 1 {
			t.Fatalf("entry %q rendered %d times, want 1", marker, n)
		}
	}
}

func TestPageAuditDedupeScopesBySessionID(t *testing.T) {
	entries := []domain.AuditEntry{
		{At: testNow, SessionID: "lead-a", RequestID: "req-1", Tool: "Bash", Summary: "from-a", Outcome: domain.AuditAllow},
		{At: testNow.Add(time.Second), SessionID: "lead-b", RequestID: "req-1", Tool: "Bash", Summary: "from-b", Outcome: domain.AuditAllow},
	}
	env := newEnv(t, func(d *Deps) {
		d.Audit = fakeAudit{calls: &fakeCalls{}, entries: entries}
	})
	body := pageGet(t, env, "/chat", "en")
	if !strings.Contains(body, "Bash from-a") || !strings.Contains(body, "Bash from-b") {
		t.Fatalf("same request_id across different sessions must not collapse")
	}
}

func TestPageShowsStartingWhenModelIsEmpty(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Terminal = fakeTerminal{sessions: []TerminalSession{
			{ID: "term-boot", Project: "demo", Model: "", Status: "running"},
		}}
	})
	en := pageGet(t, env, "/chat", "en")
	if !strings.Contains(en, "Starting · Running") {
		t.Fatalf("expected Starting for empty model in en")
	}
	vi := pageGet(t, env, "/chat", "vi")
	if !strings.Contains(vi, "Đang khởi động · Đang chạy") {
		t.Fatalf("expected Đang khởi động for empty model in vi")
	}
}
