package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

var viewOnlyAccess = web.Access{Remote: true, DeviceID: "d", DeviceName: "Phone", ViewOnly: true}

func (e testEnv) doAs(t *testing.T, access web.Access, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(web.WithAccess(context.Background(), access))
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func TestViewOnlyDeviceCannotStartSendDecideOrStop(t *testing.T) {
	env := newEnv(t, nil)
	routes := []struct{ name, method, target string }{
		{"start", http.MethodPost, "/api/leads"},
		{"send", http.MethodPost, pathMessages},
		{"decide", http.MethodPost, "/api/leads/" + testLeadID + "/permissions/req-1"},
		{"stop", http.MethodPost, "/api/leads/" + testLeadID + "/stop"},
	}
	for _, route := range routes {
		rec := env.doAs(t, viewOnlyAccess, route.method, route.target, `{"text":"hi","project":"p","model":"opus","allow":true}`)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), codeViewOnly) {
			t.Errorf("%s: status=%d body=%s", route.name, rec.Code, rec.Body)
		}
	}
	if env.calls.text != "" || env.calls.id != "" {
		t.Errorf("view-only device reached a write use case: %+v", env.calls)
	}
}

func TestViewOnlyDeviceReadsChatWithoutComposer(t *testing.T) {
	env := newEnv(t, nil)

	rec := env.doAs(t, viewOnlyAccess, http.MethodGet, "/chat?lead="+testLeadID, "")
	body := rec.Body.String()

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(body, `id="chat-input"`) || strings.Contains(body, `id="chat-stop"`) {
		t.Fatal("view-only page still shows the composer or stop button")
	}
	if !strings.Contains(body, chatLogMarker) {
		t.Fatal("view-only page lost the conversation log")
	}
}
