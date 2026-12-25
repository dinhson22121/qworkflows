package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type stubModel struct {
	block chan struct{}
	seen  chan context.Context
}

func (s stubModel) Complete(ctx context.Context, _ application.ModelRequest) (application.ModelResponse, error) {
	if s.seen != nil {
		s.seen <- ctx
		<-s.block
	}
	return application.ModelResponse{Text: "All steady.", Usage: domain.Usage{InputTokens: 20, OutputTokens: 10}}, ctx.Err()
}

type keep struct{}

func (keep) Redact(text string) string { return text }

type noSignals struct{}

func (noSignals) Signals(context.Context, string) []application.Signal { return nil }

func companion(t *testing.T, model application.Model, shutdown context.Context) *http.ServeMux {
	t.Helper()
	h, err := application.NewHarness(application.HarnessConfig{
		Model:    model,
		Redactor: keep{},
		Phrases:  func(string, application.FallbackReason) string { return "later" },
		Budget:   domain.NewBudget(1000),
	})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, Deps{
		Harness: h,
		Watcher: application.NewWatcher(application.NewNotice(h), noSignals{}),
		UserOf:  func(r *http.Request) string { return r.Header.Get("X-User") },
		Root:    shutdown,
	})
	return mux
}

func call(mux *http.ServeMux, method, path, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-User", "a@example.test")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func talk(mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	return call(mux, http.MethodPost, "/api/companion/talk", "application/json", body)
}

func TestTalkThenStateShowsTheConversationAndTheTokens(t *testing.T) {
	mux := companion(t, stubModel{}, context.Background())

	reply := talk(mux, `{"message":"status?"}`)
	state := call(mux, http.MethodGet, "/api/companion?watch=1", "", "")

	var got ReplyDTO
	var now StateDTO
	if err := json.Unmarshal(reply.Body.Bytes(), &got); err != nil || got.Text != "All steady." {
		t.Fatalf("reply = %d %s", reply.Code, reply.Body)
	}
	if err := json.Unmarshal(state.Body.Bytes(), &now); err != nil {
		t.Fatal(err)
	}
	if !now.On || now.TokensUsed != 30 || now.TokensLimit != 1000 || now.Busy || len(now.Lines) != 2 || now.Lines[0].Role != "owner" {
		t.Fatalf("state = %s", state.Body)
	}
	if state.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("state may be cached")
	}
}

func TestTalkRefusesWhatItCannotTake(t *testing.T) {
	mux := companion(t, stubModel{}, context.Background())
	for _, tc := range []struct {
		contentType, body, code string
		status                  int
	}{
		{"text/plain", `{"message":"hi"}`, "unsupported_media_type", http.StatusUnsupportedMediaType},
		{"application/json", `{bad`, "invalid_json", http.StatusBadRequest},
		{"application/json", `{"message":"hi","extra":1}`, "invalid_json", http.StatusBadRequest},
		{"application/json", `{"message":"hi"}{}`, "invalid_json", http.StatusBadRequest},
		{"application/json", `{"message":"  "}`, "empty_text", http.StatusBadRequest},
		{"application/json", `{"message":"` + strings.Repeat("a", MaxMessageRunes+1) + `"}`, "text_too_long", http.StatusRequestEntityTooLarge},
		{"application/json", `{"message":"` + strings.Repeat("a", maxBodyBytes) + `"}`, "text_too_long", http.StatusRequestEntityTooLarge},
	} {
		rec := call(mux, http.MethodPost, "/api/companion/talk", tc.contentType, tc.body)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) {
			t.Errorf("%.40s: %d %s", tc.body, rec.Code, rec.Body)
		}
	}
}

func TestSecondMessageIsToldSheIsBusyAndShutdownEndsTheFirst(t *testing.T) {
	root, stop := context.WithCancel(context.Background())
	model := stubModel{block: make(chan struct{}), seen: make(chan context.Context)}
	mux := companion(t, model, root)
	done := make(chan *httptest.ResponseRecorder)
	go func() { done <- talk(mux, `{"message":"one"}`) }()
	ctx := <-model.seen

	second := talk(mux, `{"message":"two"}`)
	stop()
	<-ctx.Done()
	close(model.block)
	<-done

	if second.Code != http.StatusConflict || !strings.Contains(second.Body.String(), "companion_busy") {
		t.Fatalf("second = %d %s", second.Code, second.Body)
	}
}

func TestOffSaysSo(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, Deps{})

	state := call(mux, http.MethodGet, "/api/companion?watch=1", "", "")
	reply := talk(mux, `{"message":"hi"}`)

	if state.Code != http.StatusOK || strings.TrimSpace(state.Body.String()) != `{"on":false,"tokens_used":0,"tokens_limit":0,"busy":false,"lines":[]}` {
		t.Fatalf("state = %d %s", state.Code, state.Body)
	}
	if reply.Code != http.StatusNotFound || !strings.Contains(reply.Body.String(), "companion_off") {
		t.Fatalf("reply = %d %s", reply.Code, reply.Body)
	}
}

func TestTheReplyCarriesTheQuestionAsItWasKept(t *testing.T) {
	mux := companion(t, stubModel{}, context.Background())

	rec := talk(mux, `{"message":"  how many?  "}`)

	if !strings.Contains(rec.Body.String(), `"question":"how many?"`) {
		t.Fatalf("reply = %s", rec.Body)
	}
}
