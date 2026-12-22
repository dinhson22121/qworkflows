package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestParseThemeAcceptsKnownModesAndRejectsUnknown(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want Theme
		ok   bool
	}{
		{"system", "system", ThemeSystem, true},
		{"uppercase light", "LIGHT", ThemeLight, true},
		{"trimmed dark", " dark ", ThemeDark, true},
		{"unknown sepia", "sepia", "", false},
		{"empty", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseTheme(tc.raw)
			if got != tc.want || ok != tc.ok {
				t.Errorf("ParseTheme(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestThemeFromRequestDefaultsToSystemForMissingOrUnknown(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := ThemeFromRequest(req); got != ThemeSystem {
		t.Errorf("missing cookie = %q, want system", got)
	}
	req.AddCookie(&http.Cookie{Name: ThemeCookieName, Value: "bogus"})
	if got := ThemeFromRequest(req); got != ThemeSystem {
		t.Errorf("unknown cookie = %q, want system", got)
	}
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.AddCookie(&http.Cookie{Name: ThemeCookieName, Value: "dark"})
	if got := ThemeFromRequest(req2); got != ThemeDark {
		t.Errorf("dark cookie = %q, want dark", got)
	}
}

func TestRenderNotFoundRendersHTMLForPagesAndPlainForAPI(t *testing.T) {
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	renderer, err := NewRenderer(TemplateFS(), nil)
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/unknown", nil)
	req.Header.Set("Accept-Language", "en")
	RenderNotFound(renderer, bundle, rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Page not found") || !strings.Contains(rec.Body.String(), `href="/"`) {
		t.Errorf("body missing translated 404 content: %s", rec.Body.String())
	}

	apiRec := httptest.NewRecorder()
	apiReq := httptest.NewRequest(http.MethodGet, "/api/unknown", nil)
	RenderNotFound(renderer, bundle, apiRec, apiReq)
	if apiRec.Code != http.StatusNotFound || strings.Contains(apiRec.Body.String(), "<html") {
		t.Errorf("api 404 should stay plain text, got %d %q", apiRec.Code, apiRec.Body.String())
	}
}

func TestFaviconHandlerServesSVG(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/favicon.svg", nil)
	FaviconHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "image/svg+xml") {
		t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Errorf("body missing svg")
	}
}
