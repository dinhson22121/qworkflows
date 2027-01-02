package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func TestRemoteDeviceIsPrincipalWithoutCookieOrSession(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /workspace", func(http.ResponseWriter, *http.Request) {})
	var gotName, gotEmail string
	captured := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account, _ := web.AccountFromContext(r.Context())
		gotName = account.Name
		session, ok := SessionFrom(r.Context())
		if !ok {
			t.Error("device request has no session principal")
		}
		gotEmail = session.Email
	})
	req := httptest.NewRequest(http.MethodGet, "/workspace", nil)
	req = req.WithContext(web.WithAccess(req.Context(), web.Access{Remote: true, DeviceID: "abc", DeviceName: "Owner PC"}))

	RequireAuth(Deps{}, mux)(captured).ServeHTTP(httptest.NewRecorder(), req)

	if gotName != "Owner PC" {
		t.Fatalf("account name = %q", gotName)
	}
	if gotEmail != "device:owner pc#abc" {
		t.Fatalf("session identity = %q, want a non-empty key naming the device", gotEmail)
	}
}
