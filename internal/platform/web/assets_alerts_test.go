package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

func TestNotFoundPageLoadsAlertsScriptForTheSidebarButton(t *testing.T) {
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load bundle: %v", err)
	}
	renderer, err := NewRenderer(TemplateFS(), nil)
	if err != nil {
		t.Fatalf("renderer: %v", err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/unknown", nil)
	req.Header.Set("Accept-Language", "en")

	RenderNotFound(renderer, bundle, rec, req)

	if !strings.Contains(rec.Body.String(), alertsScript) {
		t.Fatalf("404 page does not load %s; the alerts button would be dead", alertsScript)
	}
}
