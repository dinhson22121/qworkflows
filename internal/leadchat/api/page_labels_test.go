package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func TestRequestsCancelledByAStopReadAsStopped(t *testing.T) {
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	for _, lang := range []string{"vi", "en"} {
		r := httptest.NewRequest(http.MethodGet, "/chat", nil)
		r.AddCookie(&http.Cookie{Name: "qw_lang", Value: lang})
		page := web.NewPage(bundle, r, keyLeadTitle, "")

		if got, want := page.T(prefixDecision+"cancelled"), page.T(prefixState+"stopped"); !strings.EqualFold(got, want) {
			t.Fatalf("%s: cancelled reads %q, want %q", lang, got, want)
		}
	}
}
