package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func serveStatic(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	StaticHandler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func TestStaticHandlerCachesOnlyTheArt(t *testing.T) {
	art := serveStatic(t, "/static/art/leaf.png")
	if art.Code != http.StatusOK || art.Header().Get("Cache-Control") != artCacheControl {
		t.Fatalf("art: code %d, cache %q", art.Code, art.Header().Get("Cache-Control"))
	}
	css := serveStatic(t, "/static/app.css")
	if css.Code != http.StatusOK || css.Header().Get("Cache-Control") != "" {
		t.Fatalf("css: code %d, cache %q", css.Code, css.Header().Get("Cache-Control"))
	}
}

func TestStaticHandlerDoesNotCacheMissingArt(t *testing.T) {
	missing := serveStatic(t, "/static/art/missing.png")
	if missing.Code != http.StatusNotFound || missing.Header().Get("Cache-Control") != "" {
		t.Fatalf("missing art: code %d, cache %q", missing.Code, missing.Header().Get("Cache-Control"))
	}
}

func TestStaticHandlerServesVRMModelWithContentTypeAndCache(t *testing.T) {
	model := serveStatic(t, "/static/models/companion.vrm")
	if model.Code != http.StatusOK {
		t.Fatalf("model: code %d", model.Code)
	}
	if ct := model.Header().Get("Content-Type"); ct != "model/gltf-binary" {
		t.Fatalf("model content-type = %q, want model/gltf-binary", ct)
	}
	if cc := model.Header().Get("Cache-Control"); cc != artCacheControl {
		t.Fatalf("model cache = %q, want %q", cc, artCacheControl)
	}
	engine := serveStatic(t, "/static/vendor/companion3d-engine.min.mjs")
	if engine.Code != http.StatusOK {
		t.Fatalf("engine: code %d", engine.Code)
	}
	if ct := engine.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("engine content-type = %q, want javascript", ct)
	}
	missing := serveStatic(t, "/static/models/missing.vrm")
	if missing.Code != http.StatusNotFound || missing.Header().Get("Cache-Control") != "" {
		t.Fatalf("missing model: code %d, cache %q", missing.Code, missing.Header().Get("Cache-Control"))
	}
}

func TestStylesOnlyUseEmbeddedArtAndKnownTokens(t *testing.T) {
	files, err := fs.Glob(assets, "assets/static/*.css")
	if err != nil {
		t.Fatal(err)
	}
	var styles strings.Builder
	for _, name := range files {
		content, err := assets.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		styles.Write(content)
	}
	css := styles.String()
	for _, match := range regexp.MustCompile(`url\(([^)]+)\)`).FindAllStringSubmatch(css, -1) {
		if response := serveStatic(t, match[1]); response.Code != http.StatusOK {
			t.Errorf("%s is not embedded: %d", match[1], response.Code)
		}
	}
	for _, match := range regexp.MustCompile(`var\((--[\w-]+)`).FindAllStringSubmatch(css, -1) {
		if !strings.Contains(css, match[1]+":") {
			t.Errorf("token %s is not defined", match[1])
		}
	}
}
