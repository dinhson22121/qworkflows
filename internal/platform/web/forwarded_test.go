package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRefuseForwardedRejectsProxyHeadersInAnyCase(t *testing.T) {
	headers := []string{"X-Forwarded-For", "x-forwarded-proto", "Forwarded", "Via", "X-Real-Ip", "CF-Connecting-IP", "Cdn-Loop", "Tailscale-User-Login", "X_Forwarded_For"}
	for _, name := range headers {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header[name] = []string{"203.0.113.9"}
		rec := httptest.NewRecorder()

		RefuseForwarded(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			t.Fatalf("%s reached the handler", name)
		})).ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d", name, rec.Code)
		}
	}
}

func TestRefuseForwardedPassesOrdinaryRequests(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	called := false

	RefuseForwarded(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, req)

	if !called || rec.Code != http.StatusNoContent {
		t.Fatalf("called=%v status=%d", called, rec.Code)
	}
}

func TestIsForwardingHeaderIgnoresSimilarNames(t *testing.T) {
	if IsForwardingHeader("Viaduct") || IsForwardingHeader("Cfg-Name") {
		t.Fatal("similar header names refused")
	}
}

func TestAccessIsEmptyUnlessSetInContext(t *testing.T) {
	if got := AccessFrom(t.Context()); got.Remote {
		t.Fatalf("AccessFrom(empty) = %+v", got)
	}
	ctx := WithAccess(t.Context(), Access{Remote: true, DeviceName: "Laptop"})
	if got := AccessFrom(ctx); !got.Remote || got.DeviceName != "Laptop" {
		t.Fatalf("AccessFrom() = %+v", got)
	}
}
