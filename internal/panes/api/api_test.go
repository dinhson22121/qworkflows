package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const testUser = "owner@example.com"

type fakeView struct {
	view application.PaneView
	err  error
	id   string
}

func (f *fakeView) Execute(_ context.Context, id string) (application.PaneView, error) {
	f.id = id
	return f.view, f.err
}

type fakeSend struct {
	view application.PaneView
	err  error
	user string
	id   string
	text string
}

func (f *fakeSend) Execute(_ context.Context, user, id, text string) (application.PaneView, error) {
	f.user, f.id, f.text = user, id, text
	return f.view, f.err
}

type fakePress struct {
	view     application.PaneView
	err      error
	key      string
	question string
}

func (f *fakePress) Execute(_ context.Context, _, _, key, question string) (application.PaneView, error) {
	f.key, f.question = key, question
	return f.view, f.err
}

type rig struct {
	view  *fakeView
	send  *fakeSend
	press *fakePress
	mux   *http.ServeMux
}

func newRig(t *testing.T) rig {
	t.Helper()
	r := rig{
		view:  &fakeView{view: application.PaneView{Name: "claude-pro", Screen: "line", Columns: 80, Writable: true, Tool: domain.ToolClaudeCode}},
		send:  &fakeSend{view: application.PaneView{Name: "claude-pro", Screen: "sent", Writable: true}},
		press: &fakePress{view: application.PaneView{Name: "claude-pro", Screen: "pressed", Writable: true}},
	}
	r.mux = http.NewServeMux()
	Register(r.mux, Deps{View: r.view, Send: r.send, Press: r.press, UserOf: userFromHeader})
	return r
}

func userFromHeader(r *http.Request) string {
	return r.Header.Get("X-Test-User")
}

func do(t *testing.T, r rig, method, path, body, contentType string, authed bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if authed {
		req.Header.Set("X-Test-User", testUser)
	}
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	return body["error"]
}

func TestViewReturnsPaneJSONWithNoStore(t *testing.T) {
	r := newRig(t)
	rec := do(t, r, http.MethodGet, "/api/panes/s-1", "", "", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Errorf("headers = %v", rec.Header())
	}
	var got paneJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != "claude-pro" || got.Screen != "line" || got.Columns != 80 || !got.Writable || got.Tool != domain.ToolClaudeCode || got.Question != "" {
		t.Errorf("body = %+v", got)
	}
	if r.view.id != "s-1" {
		t.Errorf("session id = %q", r.view.id)
	}
}

func TestEveryRouteNeedsASession(t *testing.T) {
	r := newRig(t)
	for _, route := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/panes/s-1", ""},
		{http.MethodPost, "/api/panes/s-1/messages", `{"text":"x"}`},
		{http.MethodPost, "/api/panes/s-1/keys", `{"key":"escape"}`},
	} {
		rec := do(t, r, route.method, route.path, route.body, "application/json", false)
		if rec.Code != http.StatusUnauthorized || errorCode(t, rec) != "unauthorized" {
			t.Errorf("%s %s = %d", route.method, route.path, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s missing no-store", route.path)
		}
	}
}

func TestMessageIsSentForTheUser(t *testing.T) {
	r := newRig(t)
	rec := do(t, r, http.MethodPost, "/api/panes/s-1/messages", `{"text":"hello"}`, "application/json", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body)
	}
	if r.send.user != testUser || r.send.id != "s-1" || r.send.text != "hello" {
		t.Errorf("send = %+v", r.send)
	}
	var got paneJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Screen != "sent" {
		t.Errorf("body = %s", rec.Body)
	}
}

func TestKeyIsPressedWithQuestion(t *testing.T) {
	r := newRig(t)
	rec := do(t, r, http.MethodPost, "/api/panes/s-1/keys", `{"key":"2","question":"abc123"}`, "application/json", true)
	if rec.Code != http.StatusOK || r.press.key != "2" || r.press.question != "abc123" {
		t.Fatalf("status = %d, press = %+v", rec.Code, r.press)
	}
}

func TestBadBodiesAreInvalidRequests(t *testing.T) {
	r := newRig(t)
	cases := map[string]struct {
		path, body, contentType string
	}{
		"not json":          {"/api/panes/s-1/messages", "{", "application/json"},
		"unknown field":     {"/api/panes/s-1/messages", `{"text":"x","extra":1}`, "application/json"},
		"two values":        {"/api/panes/s-1/messages", `{"text":"x"}{}`, "application/json"},
		"wrong content":     {"/api/panes/s-1/messages", `{"text":"x"}`, "text/plain"},
		"no content type":   {"/api/panes/s-1/keys", `{"key":"escape"}`, ""},
		"unknown key field": {"/api/panes/s-1/keys", `{"key":"escape","extra":true}`, "application/json"},
	}
	for name, c := range cases {
		rec := do(t, r, http.MethodPost, c.path, c.body, c.contentType, true)
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
			t.Errorf("%s: status = %d body %s", name, rec.Code, rec.Body)
		}
	}
}

func TestOversizedBodyIsRejected(t *testing.T) {
	r := newRig(t)
	body := `{"text":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	rec := do(t, r, http.MethodPost, "/api/panes/s-1/messages", body, "application/json", true)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_request" {
		t.Fatalf("status = %d body %.80s", rec.Code, rec.Body)
	}
}

func TestUseCaseErrorsMapToTheContract(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{application.ErrNotFound, http.StatusNotFound, "pane_not_found"},
		{application.ErrUnavailable, http.StatusServiceUnavailable, "pane_unavailable"},
		{application.ErrWritingOff, http.StatusForbidden, "writing_off"},
		{domain.ErrEmptyText, http.StatusBadRequest, "text_empty"},
		{domain.ErrTextTooLong, http.StatusBadRequest, "text_too_long"},
		{application.ErrKeyNotAllowed, http.StatusBadRequest, "key_not_allowed"},
		{application.ErrQuestionOpen, http.StatusConflict, "question_open"},
		{application.ErrQuestionChanged, http.StatusConflict, "question_changed"},
		{application.ErrPaneBusy, http.StatusConflict, "pane_busy"},
		{errors.New("disk on fire"), http.StatusInternalServerError, "internal_error"},
	}
	for _, c := range cases {
		r := newRig(t)
		r.send.err = c.err
		rec := do(t, r, http.MethodPost, "/api/panes/s-1/messages", `{"text":"x"}`, "application/json", true)
		if rec.Code != c.status || errorCode(t, rec) != c.code {
			t.Errorf("%v: status = %d code = %q, want %d %q", c.err, rec.Code, errorCode(t, rec), c.status, c.code)
		}
		if strings.Contains(rec.Body.String(), "disk on fire") {
			t.Errorf("error text leaked: %s", rec.Body)
		}
	}
}

func TestViewAndKeyErrorsUseTheSameMapping(t *testing.T) {
	r := newRig(t)
	r.view.err = application.ErrNotFound
	if rec := do(t, r, http.MethodGet, "/api/panes/s-1", "", "", true); rec.Code != http.StatusNotFound {
		t.Errorf("view status = %d", rec.Code)
	}
	r.press.err = application.ErrQuestionChanged
	if rec := do(t, r, http.MethodPost, "/api/panes/s-1/keys", `{"key":"1"}`, "application/json", true); rec.Code != http.StatusConflict {
		t.Errorf("press status = %d", rec.Code)
	}
}

func TestDefaultUserOfIsNoUser(t *testing.T) {
	r := newRig(t)
	mux := http.NewServeMux()
	Register(mux, Deps{View: r.view, Send: r.send, Press: r.press})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/panes/s-1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func viewOnlyRequest(t *testing.T, r rig, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Test-User", testUser)
	req = req.WithContext(web.WithAccess(req.Context(), web.Access{Remote: true, DeviceID: "d", DeviceName: "Phone", ViewOnly: true}))
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	return rec
}

func TestViewOnlyDeviceSeesReadOnlyPaneAndCannotWrite(t *testing.T) {
	r := newRig(t)

	view := viewOnlyRequest(t, r, http.MethodGet, "/api/panes/s-1", "")
	var got paneJSON
	if err := json.Unmarshal(view.Body.Bytes(), &got); err != nil || view.Code != http.StatusOK || got.Writable {
		t.Fatalf("view status=%d writable=%v body=%s", view.Code, got.Writable, view.Body)
	}
	send := viewOnlyRequest(t, r, http.MethodPost, "/api/panes/s-1/messages", `{"text":"hi"}`)
	keys := viewOnlyRequest(t, r, http.MethodPost, "/api/panes/s-1/keys", `{"key":"1","question":"q"}`)

	if send.Code != http.StatusForbidden || errorCode(t, send) != codeWritingOff {
		t.Errorf("send status=%d body=%s", send.Code, send.Body)
	}
	if keys.Code != http.StatusForbidden || errorCode(t, keys) != codeWritingOff {
		t.Errorf("keys status=%d body=%s", keys.Code, keys.Body)
	}
	if r.send.text != "" || r.press.key != "" {
		t.Error("view-only device reached a write use case")
	}
}
