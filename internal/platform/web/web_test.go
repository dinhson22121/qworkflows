package web

import (
	"html/template"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

const testLayout = `{{define "layout"}}<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<link rel="stylesheet" href="/static/app.css">
</head>
<body class="{{.BodyClass}}">
{{template "content" .}}
{{range .Scripts}}<script src="/static/{{.}}" defer></script>
{{end}}</body>
</html>{{end}}`

type testPageData struct {
	Page
	Message string
}

func testPage() Page {
	return Page{Lang: "en", Title: "Dashboard", BodyClass: "dark"}
}

func TestOriginOfExtractsSchemeAndHost(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		want   string
		wantOK bool
	}{
		{name: "strips path and query", rawURL: "https://example.com/path?q=1", want: "https://example.com", wantOK: true},
		{name: "keeps explicit port", rawURL: "http://localhost:8090/login", want: "http://localhost:8090", wantOK: true},
		{name: "relative url has no origin", rawURL: "/relative/path", want: "", wantOK: false},
		{name: "malformed url", rawURL: "http://[::1", want: "", wantOK: false},
		{name: "empty string", rawURL: "", want: "", wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := OriginOf(tt.rawURL)

			if got != tt.want || ok != tt.wantOK {
				t.Errorf("OriginOf(%q) = (%q, %v), want (%q, %v)", tt.rawURL, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestIsSameOriginEvaluatesOriginHeaderRefererAndFetchSite(t *testing.T) {
	const allowed = "https://qw.example.com"
	tests := []struct {
		name    string
		headers map[string]string
		want    bool
	}{
		{name: "matching origin header", headers: map[string]string{"Origin": allowed}, want: true},
		{name: "foreign origin header", headers: map[string]string{"Origin": "http://evil.example"}, want: false},
		{name: "origin header takes precedence over referer", headers: map[string]string{"Origin": "http://evil.example", "Referer": allowed + "/page"}, want: false},
		{name: "matching referer without origin", headers: map[string]string{"Referer": allowed + "/page?x=1"}, want: true},
		{name: "foreign referer without origin", headers: map[string]string{"Referer": "http://evil.example/page"}, want: false},
		{name: "unparseable referer", headers: map[string]string{"Referer": "/relative"}, want: false},
		{name: "fetch site same-origin", headers: map[string]string{"Sec-Fetch-Site": "same-origin"}, want: true},
		{name: "fetch site cross-site", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}, want: false},
		{name: "no identifying headers", headers: map[string]string{}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/submit", nil)
			for key, value := range tt.headers {
				req.Header.Set(key, value)
			}

			got := IsSameOrigin(req, allowed)

			if got != tt.want {
				t.Errorf("IsSameOrigin() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRequireSameOriginEnforcesOriginOnUnsafeMethods(t *testing.T) {
	const allowed = "http://127.0.0.1:8090"
	tests := []struct {
		name       string
		method     string
		origin     string
		wantStatus int
		wantCalled bool
	}{
		{name: "GET from foreign origin passes", method: http.MethodGet, origin: "http://evil.example", wantStatus: http.StatusOK, wantCalled: true},
		{name: "HEAD from foreign origin passes", method: http.MethodHead, origin: "http://evil.example", wantStatus: http.StatusOK, wantCalled: true},
		{name: "OPTIONS from foreign origin passes", method: http.MethodOptions, origin: "http://evil.example", wantStatus: http.StatusOK, wantCalled: true},
		{name: "POST from foreign origin is forbidden", method: http.MethodPost, origin: "http://evil.example", wantStatus: http.StatusForbidden, wantCalled: false},
		{name: "DELETE without origin is forbidden", method: http.MethodDelete, origin: "", wantStatus: http.StatusForbidden, wantCalled: false},
		{name: "POST from same origin passes", method: http.MethodPost, origin: allowed, wantStatus: http.StatusOK, wantCalled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})
			handler := RequireSameOrigin(allowed, next)
			req := httptest.NewRequest(tt.method, "/resource", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if called != tt.wantCalled {
				t.Errorf("next called = %v, want %v", called, tt.wantCalled)
			}
		})
	}
}

func TestSecurityHeadersSetsHardeningHeaders(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := SecurityHeaders(next, false)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	csp := rec.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Fatal("Content-Security-Policy header missing")
	}
	if strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP %q must not allow unsafe-inline", csp)
	}
	if !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP %q missing default-src 'none'", csp)
	}
	headers := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "same-origin",
		"X-Frame-Options":        "DENY",
	}
	for name, want := range headers {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestHealthHandlerReportsOK(t *testing.T) {
	rec := httptest.NewRecorder()

	HealthHandler(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if got := rec.Body.String(); got != `{"status":"ok"}` {
		t.Errorf("body = %q", got)
	}
}

func TestStaticHandlerServesEmbeddedAssets(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "existing stylesheet", path: "/static/app.css", wantStatus: http.StatusOK},
		{name: "missing asset", path: "/static/missing.js", wantStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			StaticHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestStaticHandlerReturnsStylesheetBody(t *testing.T) {
	rec := httptest.NewRecorder()

	StaticHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/app.css", nil))

	if rec.Body.Len() == 0 {
		t.Error("app.css body is empty")
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Errorf("Content-Type = %q, want text/css", rec.Header().Get("Content-Type"))
	}
}

func TestTemplateFSExposesEmbeddedTemplates(t *testing.T) {
	templates := TemplateFS()

	if templates == nil {
		t.Fatal("TemplateFS() = nil")
	}
	if _, err := fs.Stat(templates, "layout.html"); err != nil {
		t.Errorf("layout.html not found in TemplateFS: %v", err)
	}
}

func newTestFiles(extra fstest.MapFS) fstest.MapFS {
	files := fstest.MapFS{
		"layout.html":       {Data: []byte(testLayout)},
		"x.html":            {Data: []byte(`{{define "content"}}{{template "nav" .}}<main>{{.Message}}</main>{{end}}`)},
		"partials/nav.html": {Data: []byte(`{{define "nav"}}<nav>{{.Title}}</nav>{{end}}`)},
	}
	for name, file := range extra {
		files[name] = file
	}
	return files
}

func TestNewRendererBuildsPagesFromFS(t *testing.T) {
	files := newTestFiles(nil)

	renderer, err := NewRenderer(files, template.FuncMap{})

	if err != nil {
		t.Fatalf("NewRenderer() error = %v", err)
	}
	if renderer == nil || len(renderer.pages) != 1 {
		t.Fatalf("renderer pages = %v, want exactly x.html", renderer)
	}
}

func TestNewRendererReturnsErrorForInvalidTemplates(t *testing.T) {
	tests := []struct {
		name  string
		files fstest.MapFS
	}{
		{
			name: "page with broken syntax",
			files: fstest.MapFS{
				"layout.html": {Data: []byte(testLayout)},
				"broken.html": {Data: []byte(`{{define "content"}}{{.Title`)},
			},
		},
		{
			name: "page without layout file",
			files: fstest.MapFS{
				"page.html": {Data: []byte(`{{define "content"}}hi{{end}}`)},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			renderer, err := NewRenderer(tt.files, nil)

			if err == nil {
				t.Fatalf("NewRenderer() = %v, want error", renderer)
			}
		})
	}
}

func TestRendererRenderWritesLayoutWithEscapedData(t *testing.T) {
	renderer, err := NewRenderer(newTestFiles(nil), nil)
	if err != nil {
		t.Fatalf("NewRenderer() error = %v", err)
	}
	data := testPageData{Page: testPage(), Message: "<script>alert(1)</script>"}
	rec := httptest.NewRecorder()

	renderer.Render(rec, http.StatusCreated, "x.html", data)

	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Dashboard</title>") {
		t.Errorf("body missing rendered title: %s", body)
	}
	if !strings.Contains(body, `<body class="dark">`) {
		t.Errorf("body missing body class: %s", body)
	}
	if !strings.Contains(body, "<nav>Dashboard</nav>") {
		t.Errorf("body missing partial output: %s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Errorf("message not escaped: %s", body)
	}
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Errorf("raw script injected into body: %s", body)
	}
}

func TestRendererRenderIncludesPageScripts(t *testing.T) {
	renderer, err := NewRenderer(newTestFiles(nil), nil)
	if err != nil {
		t.Fatalf("NewRenderer() error = %v", err)
	}
	page := testPage()
	page.Scripts = []string{"app.js"}
	rec := httptest.NewRecorder()

	renderer.Render(rec, http.StatusOK, "x.html", testPageData{Page: page})

	if !strings.Contains(rec.Body.String(), `<script src="/static/app.js" defer></script>`) {
		t.Errorf("body missing script tag: %s", rec.Body.String())
	}
}

func TestRendererRenderFailsForUnknownPage(t *testing.T) {
	renderer, err := NewRenderer(newTestFiles(nil), nil)
	if err != nil {
		t.Fatalf("NewRenderer() error = %v", err)
	}
	rec := httptest.NewRecorder()

	renderer.Render(rec, http.StatusOK, "missing.html", testPageData{Page: testPage()})

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "template not found") {
		t.Errorf("body = %q, want template not found", rec.Body.String())
	}
}

func TestRendererRenderFailsWhenExecutionErrors(t *testing.T) {
	files := newTestFiles(fstest.MapFS{
		"bad.html": {Data: []byte(`{{define "content"}}{{.NoSuchField}}{{end}}`)},
	})
	renderer, err := NewRenderer(files, nil)
	if err != nil {
		t.Fatalf("NewRenderer() error = %v", err)
	}
	rec := httptest.NewRecorder()

	renderer.Render(rec, http.StatusOK, "bad.html", testPageData{Page: testPage()})

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "render error") {
		t.Errorf("body = %q, want render error", rec.Body.String())
	}
}
