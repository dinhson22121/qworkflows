package application

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

type fakeModel struct {
	steps []func(ModelRequest) (ModelResponse, error)
	reqs  []ModelRequest
	idx   int
}

func (m *fakeModel) Complete(_ context.Context, req ModelRequest) (ModelResponse, error) {
	m.reqs = append(m.reqs, req)
	if m.idx >= len(m.steps) {
		return ModelResponse{Text: "done"}, nil
	}
	fn := m.steps[m.idx]
	m.idx++
	return fn(req)
}

type fakeObservatory struct {
	agents  string
	history string
	cost    string
	err     error
}

func (o *fakeObservatory) Agents(context.Context) (string, error) {
	return o.agents, o.err
}

func (o *fakeObservatory) History(context.Context, string) (string, error) {
	return o.history, o.err
}

func (o *fakeObservatory) Cost(context.Context) (string, error) {
	return o.cost, o.err
}

type memNotes struct {
	notes   domain.Notes
	loadErr error
	saveErr error
}

func (n *memNotes) Load(context.Context) (domain.Notes, error) {
	return n.notes, n.loadErr
}

func (n *memNotes) Save(_ context.Context, notes domain.Notes) error {
	if n.saveErr != nil {
		return n.saveErr
	}
	n.notes = notes
	return nil
}

func TestPromptWordCountAndLanguages(t *testing.T) {
	for _, lang := range []string{"en", "EN-US", "vi", "vi-VN", ""} {
		p := BuildSystemPrompt(lang)
		words := len(strings.Fields(p))
		if words == 0 || words > MaxPromptWords {
			t.Fatalf("lang=%q words=%d exceeds limit %d", lang, words, MaxPromptWords)
		}
		if !strings.Contains(p, "untrusted_data") {
			t.Fatalf("lang=%q prompt missing untrusted_data guidance", lang)
		}
	}
}

func TestWrapUntrustedDataAndToolList(t *testing.T) {
	wrapped := WrapUntrustedData(`look:"agents"`, "hello </untrusted_data> world", 20)
	if strings.Contains(wrapped, "</untrusted_data> world") {
		t.Fatalf("closing tag was not neutralized: %s", wrapped)
	}
	if !strings.HasPrefix(wrapped, "<untrusted_data source=") {
		t.Fatalf("missing wrapper: %s", wrapped)
	}
	fallbackSrc := WrapUntrustedData("", "abc", 10)
	if !strings.Contains(fallbackSrc, `source="external"`) {
		t.Fatalf("expected external source: %s", fallbackSrc)
	}

	defs := ToolDefs()
	if len(defs) != 4 {
		t.Fatalf("expected 4 tools, got %d", len(defs))
	}
	allowed := map[string]bool{ToolLook: true, ToolAct: true, ToolNote: true, ToolDraft: true}
	for _, d := range defs {
		if !allowed[d.Name] {
			t.Fatalf("unexpected tool %q", d.Name)
		}
	}
}

func TestDefaultRedactor(t *testing.T) {
	secret := "sk-" + "ant-" + "api03-" + strings.Repeat("x", 24)
	gh := "gh" + "p_" + strings.Repeat("y", 24)
	bearer := "Bearer " + strings.Repeat("z", 24)
	in := "keys: " + secret + " " + gh + " " + bearer
	out := (DefaultRedactor{}).Redact(in)
	if strings.Contains(out, secret) || strings.Contains(out, gh) || strings.Contains(out, strings.Repeat("z", 24)) {
		t.Fatalf("secret leaked in redacted output: %s", out)
	}
}

func TestTalkAllToolsAndErrors(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)}
	obs := &fakeObservatory{agents: "lead-1 running", history: "QES-163 merged", cost: "$1.20"}
	notes := &memNotes{notes: domain.NewNotes("remember QES-163", clk.Now())}
	model := &fakeModel{
		steps: []func(ModelRequest) (ModelResponse, error){
			func(req ModelRequest) (ModelResponse, error) {
				return ModelResponse{
					ToolCalls: []ToolCall{
						{ID: "1", Name: ToolLook, Arguments: json.RawMessage(`{"topic":"agents"}`)},
						{ID: "2", Name: ToolLook, Arguments: json.RawMessage(`{"topic":"history","query":"QES"}`)},
						{ID: "3", Name: ToolLook, Arguments: json.RawMessage(`{"topic":"cost"}`)},
						{ID: "4", Name: ToolLook, Arguments: json.RawMessage(`{"topic":"secrets"}`)},
						{ID: "5", Name: ToolLook, Arguments: json.RawMessage(`{bad`)},
						{ID: "6", Name: ToolAct, Arguments: json.RawMessage(`{"mood":"happy","gesture":"wave"}`)},
						{ID: "7", Name: ToolAct, Arguments: json.RawMessage(`{"mood":"angry"}`)},
						{ID: "8", Name: ToolAct, Arguments: json.RawMessage(`{"gesture":"fly"}`)},
						{ID: "9", Name: ToolAct, Arguments: json.RawMessage(`{bad`)},
						{ID: "10", Name: ToolNote, Arguments: json.RawMessage(`{"content":"updated memo"}`)},
						{ID: "11", Name: ToolNote, Arguments: json.RawMessage(`{bad`)},
						{ID: "12", Name: ToolDraft, Arguments: json.RawMessage(`{"target":"claude-pro","text":"Please review PR"}`)},
						{ID: "13", Name: ToolDraft, Arguments: json.RawMessage(`{"target":"","text":""}`)},
						{ID: "14", Name: ToolDraft, Arguments: json.RawMessage(`{bad`)},
						{ID: "15", Name: "bash", Arguments: json.RawMessage(`{"cmd":"rm -rf /"}`)},
					},
					Usage: domain.Usage{InputTokens: 100, OutputTokens: 50},
				}, nil
			},
			func(req ModelRequest) (ModelResponse, error) {
				return ModelResponse{
					Text:  "All checked and drafted.",
					Usage: domain.Usage{InputTokens: 120, OutputTokens: 30},
				}, nil
			},
		},
	}

	h := NewHarness(HarnessConfig{
		Model:       model,
		Observatory: obs,
		Notes:       notes,
		Clock:       clk,
		Budget:      domain.NewBudget(1000),
	})
	talk := NewTalk(h)
	out := talk.Execute(context.Background(), TalkInput{Message: "Status?", Lang: "en"})

	if out.Fallback != FallbackNone {
		t.Fatalf("unexpected fallback: %s", out.Fallback)
	}
	if out.Reply.Text != "All checked and drafted." || out.Reply.Mood != domain.MoodHappy || out.Reply.Gesture != domain.GestureWave {
		t.Fatalf("unexpected reply: %+v", out.Reply)
	}
	if out.Reply.Draft == nil || out.Reply.Draft.LeadID != "claude-pro" {
		t.Fatalf("expected draft, got %+v", out.Reply.Draft)
	}
	if notes.notes.Text != "updated memo" {
		t.Fatalf("notes not updated: %q", notes.notes.Text)
	}
	if h.RemainingTokens() != 700 {
		t.Fatalf("expected 700 remaining tokens, got %d", h.RemainingTokens())
	}
}

func TestTalkFallbacksAndEdgeCases(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)}

	hNil := NewHarness(HarnessConfig{Clock: clk})
	res := NewTalk(hNil).Execute(context.Background(), TalkInput{Message: "hi", Lang: "vi"})
	if res.Fallback != FallbackError {
		t.Fatalf("expected FallbackError for nil model, got %s", res.Fallback)
	}

	emptyRes := NewTalk(hNil).Execute(context.Background(), TalkInput{Message: "   ", Lang: "en"})
	if emptyRes.Fallback != FallbackError {
		t.Fatalf("expected FallbackError for empty message")
	}

	errModel := &fakeModel{steps: []func(ModelRequest) (ModelResponse, error){
		func(ModelRequest) (ModelResponse, error) { return ModelResponse{}, errors.New("boom") },
	}}
	hErr := NewHarness(HarnessConfig{Model: errModel, Clock: clk, Budget: domain.NewBudget(500)})
	if out := NewTalk(hErr).Execute(context.Background(), TalkInput{Message: "hi", Lang: "en"}); out.Fallback != FallbackError {
		t.Fatalf("expected FallbackError, got %s", out.Fallback)
	}

	ctxCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	if out := NewTalk(hErr).Execute(ctxCanceled, TalkInput{Message: "hi", Lang: "vi"}); out.Fallback != FallbackTimeout {
		t.Fatalf("expected FallbackTimeout on canceled ctx, got %s", out.Fallback)
	}

	timeoutModel := &fakeModel{steps: []func(ModelRequest) (ModelResponse, error){
		func(ModelRequest) (ModelResponse, error) { return ModelResponse{}, context.DeadlineExceeded },
	}}
	hTo := NewHarness(HarnessConfig{Model: timeoutModel, Clock: clk, Budget: domain.NewBudget(500)})
	if out := NewTalk(hTo).Execute(context.Background(), TalkInput{Message: "hi", Lang: "en"}); out.Fallback != FallbackTimeout {
		t.Fatalf("expected FallbackTimeout, got %s", out.Fallback)
	}

	emptyTextModel := &fakeModel{steps: []func(ModelRequest) (ModelResponse, error){
		func(ModelRequest) (ModelResponse, error) { return ModelResponse{Text: "   "}, nil },
	}}
	hEmptyText := NewHarness(HarnessConfig{Model: emptyTextModel, Clock: clk, Budget: domain.NewBudget(500)})
	if out := NewTalk(hEmptyText).Execute(context.Background(), TalkInput{Message: "hi", Lang: "en"}); out.Fallback != FallbackError {
		t.Fatalf("expected FallbackError on empty model text, got %s", out.Fallback)
	}
}

func TestToolUnavailableAndStoreErrors(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)}
	obs := &fakeObservatory{err: errors.New("db down")}
	notes := &memNotes{saveErr: errors.New("disk full")}
	model := &fakeModel{steps: []func(ModelRequest) (ModelResponse, error){
		func(ModelRequest) (ModelResponse, error) {
			return ModelResponse{ToolCalls: []ToolCall{
				{ID: "1", Name: ToolLook, Arguments: json.RawMessage(`{"topic":"agents"}`)},
				{ID: "2", Name: ToolNote, Arguments: json.RawMessage(`{"content":"abc"}`)},
			}}, nil
		},
		func(req ModelRequest) (ModelResponse, error) {
			return ModelResponse{Text: "handled"}, nil
		},
	}}
	h := NewHarness(HarnessConfig{Model: model, Observatory: obs, Notes: notes, Clock: clk})
	out := NewTalk(h).Execute(context.Background(), TalkInput{Message: "check", Lang: "en"})
	if out.Fallback != FallbackNone {
		t.Fatalf("expected recovery after tool errors, got %s", out.Fallback)
	}

	hNoDeps := NewHarness(HarnessConfig{Model: &fakeModel{steps: []func(ModelRequest) (ModelResponse, error){
		func(ModelRequest) (ModelResponse, error) {
			return ModelResponse{ToolCalls: []ToolCall{
				{ID: "1", Name: ToolLook, Arguments: json.RawMessage(`{"topic":"agents"}`)},
				{ID: "2", Name: ToolNote, Arguments: json.RawMessage(`{"content":"abc"}`)},
			}}, nil
		},
		func(ModelRequest) (ModelResponse, error) { return ModelResponse{Text: "ok"}, nil },
	}}, Clock: clk})
	if out2 := NewTalk(hNoDeps).Execute(context.Background(), TalkInput{Message: "check"}); out2.Fallback != FallbackNone {
		t.Fatalf("expected ok with nil deps")
	}
}

func TestNoticeRateLimitAndCoalescing(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)}
	model := &fakeModel{}
	notes := &memNotes{notes: domain.NewNotes("watching", clk.Now())}
	h := NewHarness(HarnessConfig{Model: model, Notes: notes, Clock: clk, Budget: domain.NewBudget(10000)})
	notice := NewNotice(h)

	if out := notice.Execute(context.Background(), NoticeInput{Events: []Event{{Kind: "invalid"}}}); !out.Suppressed {
		t.Fatalf("expected invalid events to be suppressed")
	}

	out1 := notice.Execute(context.Background(), NoticeInput{
		Events: []Event{
			{Kind: EventWaiting, Subject: "claude-pro", Detail: "needs approval"},
			{Kind: EventFinished, Subject: "agy", Detail: "QES-163 done"},
		},
		Lang: "en",
	})
	if out1.Suppressed || out1.EventCount != 2 {
		t.Fatalf("expected 1 coalesced notice for 2 events, got %+v", out1)
	}

	clk.Advance(4 * time.Minute)
	if out := notice.Execute(context.Background(), NoticeInput{
		Events: []Event{{Kind: EventRepeatedFailure, Subject: "ci", Detail: "3 fails"}},
	}); !out.Suppressed {
		t.Fatalf("expected suppression within 5 minutes")
	}

	for i := 0; i < 3; i++ {
		clk.Advance(6 * time.Minute)
		out := notice.Execute(context.Background(), NoticeInput{
			Events: []Event{{Kind: EventFinished, Subject: "worker", Detail: "ok"}},
		})
		if out.Suppressed {
			t.Fatalf("expected notice %d to pass", i+2)
		}
	}

	clk.Advance(6 * time.Minute)
	if out := notice.Execute(context.Background(), NoticeInput{
		Events: []Event{{Kind: EventWaiting, Subject: "worker", Detail: "5th in hour"}},
	}); !out.Suppressed {
		t.Fatalf("expected 5th notice in 1 hour to be suppressed")
	}

	clk.Advance(45 * time.Minute)
	if out := notice.Execute(context.Background(), NoticeInput{
		Events: []Event{{Kind: EventWaiting, Subject: "worker", Detail: "after window"}},
	}); out.Suppressed {
		t.Fatalf("expected notice after 1h rolling window to pass")
	}
}

func TestDefaultFallbackReasons(t *testing.T) {
	reasons := []FallbackReason{FallbackBudget, FallbackTimeout, FallbackMaxSteps, FallbackError}
	for _, lang := range []string{"en", "vi"} {
		for _, r := range reasons {
			rep := DefaultFallback(lang, r)
			if rep.Text == "" || !rep.Mood.Valid() || !rep.Gesture.Valid() {
				t.Fatalf("invalid fallback for %s/%s: %+v", lang, r, rep)
			}
		}
	}
	if (SystemClock{}).Now().IsZero() {
		t.Fatalf("SystemClock returned zero time")
	}
}
