package api

import (
	"net/http/httptest"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

func mustWorkspacePage(t *testing.T) web.Page {
	t.Helper()
	return web.NewPage(mustBundle(t), httptest.NewRequest("GET", "/workspace", nil), wsKeyTitle, workspaceBodyClass)
}
