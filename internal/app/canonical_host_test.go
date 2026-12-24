package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalhostSignInRedirectsToConfiguredAddressBeforeLoginCookie(t *testing.T) {
	handler := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/auth/google", nil)
	req.Host = "localhost:8090"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTemporaryRedirect {
		t.Fatalf("status = %d, want 307", rec.Code)
	}
	if got := rec.Header().Get("Location"); got != testBaseURL+"/auth/google" {
		t.Fatalf("location = %q, want %q", got, testBaseURL+"/auth/google")
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "qw_login" {
			t.Fatal("login cookie must not be set on the alias host")
		}
	}
}

func TestConfiguredAddressSignInSetsLoginCookie(t *testing.T) {
	handler := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/auth/google", nil)
	req.Host = "127.0.0.1:8090"
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	var found bool
	for _, cookie := range rec.Result().Cookies() {
		found = found || cookie.Name == "qw_login"
	}
	if !found {
		t.Fatal("login cookie missing on the configured host")
	}
}
