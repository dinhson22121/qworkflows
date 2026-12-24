package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	testUser      = "dev@example.com"
	otherUser     = "other@example.com"
	testLeadID    = "lead1"
	testSecret    = "sk-" + "abcdefghijklmnopqrstuvwx"
	testCLISessID = "cli-session-1"
	testRedacted  = "[redacted]"
)

var testNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type fakeCalls struct {
	user      string
	id        string
	text      string
	project   string
	model     string
	requestID string
	allow     bool
	limit     int
	afterSeq  int64
}

type fakeStart struct {
	calls *fakeCalls
	info  application.SessionInfo
	err   error
}

func (f fakeStart) Execute(_ context.Context, user, project, model string) (application.SessionInfo, error) {
	f.calls.user, f.calls.project, f.calls.model = user, project, model
	return f.info, f.err
}

type fakeSend struct {
	calls *fakeCalls
	err   error
}

func (f fakeSend) Execute(user, id, text string) error {
	f.calls.user, f.calls.id, f.calls.text = user, id, text
	return f.err
}

type fakeDecide struct {
	calls *fakeCalls
	err   error
}

func (f fakeDecide) Execute(user, id, requestID string, allow bool) error {
	f.calls.user, f.calls.id, f.calls.requestID, f.calls.allow = user, id, requestID, allow
	return f.err
}

type fakeAnswer struct {
	calls   *fakeCalls
	answers *[]domain.QuestionAnswer
	err     error
}

func (f fakeAnswer) Execute(user, id, requestID string, answers []domain.QuestionAnswer) error {
	f.calls.user, f.calls.id, f.calls.requestID = user, id, requestID
	*f.answers = answers
	return f.err
}

type fakeStop struct {
	calls *fakeCalls
	err   error
}

func (f fakeStop) Execute(user, id string) error {
	f.calls.user, f.calls.id = user, id
	return f.err
}

type fakeList struct {
	calls    *fakeCalls
	sessions []application.SessionInfo
}

func (f fakeList) Execute(user string) []application.SessionInfo {
	f.calls.user = user
	return f.sessions
}

type fakeSubscribe struct {
	calls *fakeCalls
	sub   application.Subscription
	err   error
}

func (f fakeSubscribe) Execute(user, id string, afterSeq int64) (application.Subscription, error) {
	f.calls.user, f.calls.id, f.calls.afterSeq = user, id, afterSeq
	return f.sub, f.err
}

type fakeAudit struct {
	calls   *fakeCalls
	entries []domain.AuditEntry
	partial bool
}

func (f fakeAudit) Execute(user string, limit int) application.AuditPage {
	f.calls.user, f.calls.limit = user, limit
	entries := f.entries
	if limit < len(entries) {
		entries = entries[:limit]
	}
	return application.AuditPage{Entries: entries, Partial: f.partial}
}

type fakeProjects struct {
	projects []domain.Project
	models   []string
}

func (f fakeProjects) Execute() ([]domain.Project, []string) {
	return f.projects, f.models
}

type fakeTerminal struct {
	sessions []TerminalSession
}

func (f fakeTerminal) Execute(time.Time) []TerminalSession {
	return f.sessions
}

type testEnv struct {
	mux   *http.ServeMux
	calls *fakeCalls
	deps  Deps
}

func baseSession() application.SessionInfo {
	return application.SessionInfo{
		ID:           testLeadID,
		Project:      "thiepmoi",
		Model:        "opus",
		Dir:          "/secret/projects/thiepmoi-wt",
		CLISessionID: testCLISessID,
		State:        domain.StateBusy,
		StartedAt:    testNow,
		PendingIDs:   []string{"req-1"},
	}
}

func newEnv(t *testing.T, mutate func(*Deps)) testEnv {
	t.Helper()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		t.Fatalf("build renderer: %v", err)
	}
	calls := &fakeCalls{}
	deps := Deps{
		Start:     fakeStart{calls: calls, info: baseSession()},
		Send:      fakeSend{calls: calls},
		Decide:    fakeDecide{calls: calls},
		Answer:    fakeAnswer{calls: calls, answers: &[]domain.QuestionAnswer{}},
		Stop:      fakeStop{calls: calls},
		List:      fakeList{calls: calls, sessions: []application.SessionInfo{baseSession()}},
		Subscribe: fakeSubscribe{calls: calls, sub: application.Subscription{Info: baseSession()}},
		Audit:     fakeAudit{calls: calls},
		Projects:  fakeProjects{projects: []domain.Project{{Name: "thiepmoi", Dir: "/secret/projects/thiepmoi"}}, models: []string{"opus", "sonnet"}},
		Terminal:  fakeTerminal{},
		UserOf:    func(*http.Request) string { return testUser },
		Renderer:  renderer,
		Bundle:    bundle,
		Now:       func() time.Time { return testNow },
	}
	if mutate != nil {
		mutate(&deps)
	}
	mux := http.NewServeMux()
	Register(mux, deps)
	return testEnv{mux: mux, calls: calls, deps: deps}
}

func (e testEnv) do(t *testing.T, method, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e testEnv) get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(t, http.MethodGet, target, "", "")
}

func (e testEnv) postJSON(t *testing.T, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	return e.do(t, http.MethodPost, target, "application/json", body)
}
