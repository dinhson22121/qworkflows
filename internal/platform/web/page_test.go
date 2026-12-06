package web

import (
	"net/http/httptest"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestNewPageTranslatesForRequestLanguage(t *testing.T) {
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Language", "en")

	page := NewPage(bundle, r, "login.title", "login", "a.js")

	if page.Lang != "en" || page.Title != "qworkflows — sign in" || page.T("nav.logout") != "Sign out" || page.Scripts[0] != "a.js" {
		t.Fatalf("unexpected page %+v", page)
	}
}
