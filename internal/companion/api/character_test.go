package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
)

type memoryCharacter struct {
	body string
	gone *bool
}

func (m memoryCharacter) Inspect(string) (application.CharacterFile, error) {
	return application.CharacterFile{Version: "v1"}, nil
}

func (m memoryCharacter) Open(string, string) (application.CharacterContent, error) {
	if *m.gone {
		return application.CharacterContent{}, os.ErrNotExist
	}
	data := struct {
		io.ReadSeeker
		io.Closer
	}{strings.NewReader(m.body), io.NopCloser(nil)}
	return application.CharacterContent{Data: data, Modified: time.Unix(1_700_000_000, 0)}, nil
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(at time.Time) error {
	d.deadline = at
	return nil
}

func characterMux(t *testing.T, gone *bool) *http.ServeMux {
	t.Helper()
	character, err := application.LoadCharacter(memoryCharacter{body: "model-bytes", gone: gone}, "/own.vrm")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterCharacter(mux, character)
	return mux
}

func fetchCharacter(mux *http.ServeMux, header, value string) *deadlineRecorder {
	req := httptest.NewRequest(http.MethodGet, CharacterPath+"?v=v1", nil)
	if header != "" {
		req.Header.Set(header, value)
	}
	rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	mux.ServeHTTP(rec, req)
	return rec
}

func TestCharacterIsStreamedWithPrivateCaching(t *testing.T) {
	gone := false
	rec := fetchCharacter(characterMux(t, &gone), "", "")

	if rec.Code != http.StatusOK || rec.Body.String() != "model-bytes" {
		t.Fatalf("got %d %q", rec.Code, rec.Body)
	}
	want := map[string]string{"Content-Type": "model/gltf-binary", "Cache-Control": "private, max-age=31536000, immutable", "Etag": `"v1"`}
	for name, value := range want {
		if got := rec.Header().Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	if time.Until(rec.deadline) < 5*time.Minute {
		t.Errorf("write deadline %v leaves a slow link too little time", rec.deadline)
	}
}

func TestCharacterAnswersNotModified(t *testing.T) {
	gone := false
	rec := fetchCharacter(characterMux(t, &gone), "If-None-Match", `"v1"`)

	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("got %d with %d bytes", rec.Code, rec.Body.Len())
	}
}

func TestCharacterThatIsGoneIsNotCached(t *testing.T) {
	gone := true
	rec := fetchCharacter(characterMux(t, &gone), "", "")

	if rec.Code != http.StatusNotFound || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestNoCharacterNoRoute(t *testing.T) {
	mux := http.NewServeMux()
	RegisterCharacter(mux, nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, CharacterPath, nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}
