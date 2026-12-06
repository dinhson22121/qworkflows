package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestLoginPageRendersEnglishWhenLanguageCookieIsEnglish(t *testing.T) {
	fx := newFixture(t, false)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/login", &http.Cookie{Name: i18n.CookieName, Value: "en"}))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`<html lang="en">`, "Sign in with Google", `href="/auth/google"`, `href="/static/login.css"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
}

func TestLoginPageRendersVietnameseByDefault(t *testing.T) {
	fx := newFixture(t, false)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/login"))

	body := rec.Body.String()
	if !strings.Contains(body, `<html lang="vi">`) || !strings.Contains(body, "Đăng nhập bằng Google") {
		t.Fatalf("expected vietnamese login page, got body without vi strings")
	}
}

func TestLoginPageShowsDeniedCardWithoutEmailWhenQueryRequestsIt(t *testing.T) {
	fx := newFixture(t, false)

	rec := fx.serve(fx.root, newRequest(http.MethodGet, "/login?error=denied", &http.Cookie{Name: i18n.CookieName, Value: "en"}))

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(body, "This email is not on the allowlist") {
		t.Fatal("expected generic denied message")
	}
	if strings.Contains(body, "Sign in with Google") {
		t.Fatal("denied card must not offer the google button")
	}
}

func TestLanguageSwitchStoresValidLanguageAndIgnoresUnknown(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		wantSet bool
	}{
		{name: "supported language stored", code: "en", wantSet: true},
		{name: "unknown language ignored", code: "fr", wantSet: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fx := newFixture(t, false)

			rec := fx.serve(fx.root, newRequest(http.MethodGet, "/auth/lang/"+tt.code))

			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
				t.Fatalf("status = %d location = %q, want 303 /login", rec.Code, rec.Header().Get("Location"))
			}
			cookie := cookieNamed(rec, i18n.CookieName)
			if tt.wantSet != (cookie != nil) {
				t.Fatalf("language cookie present = %v, want %v", cookie != nil, tt.wantSet)
			}
			if cookie != nil && (cookie.Value != tt.code || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode) {
				t.Fatalf("language cookie = %+v", cookie)
			}
		})
	}
}
