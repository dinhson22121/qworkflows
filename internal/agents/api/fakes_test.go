package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	testAgentID = "agent-1"
	testSecret  = "sk-" + "abcdefghijklmnopqrstuvwx"
)

var testNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type fakeGet struct {
	details map[string]application.AgentDetail
}

func (g fakeGet) Execute(id string, query application.MessageQuery, _ time.Time) (application.AgentDetail, bool) {
	detail, ok := g.details[id]
	if !ok {
		return application.AgentDetail{}, false
	}
	detail.Messages, detail.HasMore, detail.NextAfter = pageFake(detail.Messages, query)
	return detail, true
}

func pageFake(messages []domain.Message, query application.MessageQuery) ([]domain.Message, bool, int64) {
	candidates := messagesAfterSeq(messages, query.AfterSeq)
	if query.Tail {
		candidates = messages
	}
	page := candidates
	if query.Tail && len(candidates) > query.Limit {
		page = candidates[len(candidates)-query.Limit:]
	}
	if !query.Tail && query.Limit > 0 && len(candidates) > query.Limit {
		page = candidates[:query.Limit]
	}
	next := query.AfterSeq
	if query.Tail {
		next = 0
	}
	if len(page) > 0 {
		next = page[len(page)-1].Seq
	}
	return page, len(page) < len(candidates), next
}

func messagesAfterSeq(messages []domain.Message, afterSeq int64) []domain.Message {
	out := make([]domain.Message, 0, len(messages))
	for _, msg := range messages {
		if msg.Seq > afterSeq {
			out = append(out, msg)
		}
	}
	return out
}

type fakeList struct{}

func (fakeList) Execute(time.Time) []application.Summary {
	return nil
}

type fakeEvents struct {
	replay     []SequencedEvent
	live       chan SequencedEvent
	subscribed chan int64
	cancelled  chan struct{}
}

func newFakeEvents(replay ...SequencedEvent) *fakeEvents {
	return &fakeEvents{
		replay:     replay,
		live:       make(chan SequencedEvent, 8),
		subscribed: make(chan int64, 1),
		cancelled:  make(chan struct{}),
	}
}

func (f *fakeEvents) Subscribe(lastEventID int64) ([]SequencedEvent, <-chan SequencedEvent, func()) {
	f.subscribed <- lastEventID
	var replay []SequencedEvent
	if lastEventID >= 0 {
		replay = f.replay
	}
	return replay, f.live, func() { close(f.cancelled) }
}

func testSummary(id string) application.Summary {
	return application.Summary{
		ID:           id,
		Kind:         string(domain.KindSubagent),
		ParentID:     "session-1",
		Project:      "demo",
		AgentType:    "qa-scan",
		Description:  "scan repo",
		Model:        "claude-opus-4",
		ModelFamily:  "opus",
		Activity:     application.Activity{Kind: string(domain.ActivityTesting)},
		Status:       string(domain.StatusRunning),
		Duration:     90 * time.Second,
		Tokens:       domain.TokenUsage{Input: 1234, Output: 1},
		Epoch:        3,
		LastActivity: testNow,
	}
}

func testDetail(messages ...domain.Message) application.AgentDetail {
	return application.AgentDetail{Summary: testSummary(testAgentID), Messages: messages}
}

func newTestHandler(t *testing.T, deps Deps) *http.ServeMux {
	t.Helper()
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		t.Fatalf("build renderer: %v", err)
	}
	if deps.Bundle == nil {
		deps.Bundle = bundle
	}
	if deps.Renderer == nil {
		deps.Renderer = renderer
	}
	if deps.Now == nil {
		deps.Now = func() time.Time { return testNow }
	}
	if deps.Get == nil {
		deps.Get = fakeGet{details: map[string]application.AgentDetail{testAgentID: testDetail()}}
	}
	if deps.List == nil {
		deps.List = fakeList{}
	}
	if deps.Events == nil {
		deps.Events = newFakeEvents()
	}
	mux := http.NewServeMux()
	Register(mux, deps)
	return mux
}

func get(t *testing.T, mux http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}
