package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	accountsdomain "github.com/dinhson22121/qworkflows/internal/accounts/domain"
	accountsinfra "github.com/dinhson22121/qworkflows/internal/accounts/infrastructure"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

func tinyCharacter(t *testing.T) (string, []byte) {
	t.Helper()
	meta := `{"extensions":{"VRMC_vrm":{"meta":{"name":"<b>Momo</b>","authors":["ann"]}}}}`
	var data bytes.Buffer
	data.WriteString("glTF")
	for _, value := range []uint32{2, uint32(20 + len(meta)), uint32(len(meta))} {
		_ = binary.Write(&data, binary.LittleEndian, value)
	}
	data.WriteString("JSON" + meta)
	path := filepath.Join(t.TempDir(), "own.vrm")
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, data.Bytes()
}

func characterConfig(t *testing.T, setting string) config.Config {
	t.Helper()
	cfg := validConfig(t)
	cfg.AuditLogPath = filepath.Join(t.TempDir(), "audit.jsonl")
	cfg.CompanionVRM = setting
	return cfg
}

func signedIn(t *testing.T, cfg config.Config, method, path, body string) *http.Request {
	t.Helper()
	codec, err := accountsinfra.NewHMACSessionCodec([]byte(cfg.SessionSecret), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	session := accountsdomain.Session{ID: "s1", Email: cfg.AllowedEmails[0], Name: "Dev", ExpiresAt: time.Now().Add(time.Hour)}
	value, err := codec.Encode(session)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "qw_session", Value: value})
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testBaseURL)
	return req
}

func serve(handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

var modelURL = regexp.MustCompile(`data-model-url="([^"]+)"`)

func TestOwnCharacterIsOfferedAndServedToSignedInUsersOnly(t *testing.T) {
	path, data := tinyCharacter(t)
	cfg := characterConfig(t, path)
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, page := range []string{"/", "/workspace", "/chat"} {
		body := serve(application.Handler, signedIn(t, cfg, http.MethodGet, page, "")).Body.String()
		found := modelURL.FindStringSubmatch(body)
		if found == nil || !strings.HasPrefix(found[1], "/companion/character.vrm?v=") {
			t.Fatalf("%s model url = %v", page, found)
		}
		for _, want := range []string{`data-fallback-url="/static/models/companion.vrm"`, "&lt;b&gt;Momo&lt;/b&gt; · ann</span>"} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s", page, want)
			}
		}
	}
	served := serve(application.Handler, signedIn(t, cfg, http.MethodGet, "/companion/character.vrm", ""))
	if served.Code != http.StatusOK || !bytes.Equal(served.Body.Bytes(), data) {
		t.Fatalf("served %d with %d bytes", served.Code, served.Body.Len())
	}
	anonymous := serve(application.Handler, httptest.NewRequest(http.MethodGet, "/companion/character.vrm", nil))
	if anonymous.Code == http.StatusOK || bytes.Contains(anonymous.Body.Bytes(), data) {
		t.Fatalf("anonymous got %d", anonymous.Code)
	}
}

func TestBundledCharacterStaysWhenTheSettingIsEmptyOrBroken(t *testing.T) {
	for name, setting := range map[string]string{"empty": "", "relative": "own.vrm", "missing": "/no/such/own.vrm"} {
		t.Run(name, func(t *testing.T) {
			var lines []string
			old := logf
			logf = func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
			t.Cleanup(func() { logf = old })
			cfg := characterConfig(t, setting)
			application, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}

			body := serve(application.Handler, signedIn(t, cfg, http.MethodGet, "/workspace", "")).Body.String()

			if found := modelURL.FindStringSubmatch(body); found == nil || found[1] != "/static/models/companion.vrm" {
				t.Fatalf("model url = %v", found)
			}
			if strings.Contains(body, "data-fallback-url") || strings.Contains(body, "data-companion-credit") {
				t.Error("the bundled character needs no fallback and no credit")
			}
			warned := strings.Count(strings.Join(lines, "\n"), "QW_COMPANION_VRM")
			if want := min(len(setting), 1); warned != want {
				t.Errorf("warnings = %d, want %d: %q", warned, want, lines)
			}
		})
	}
}

func TestThereIsNoWayToWriteToTheCompanion(t *testing.T) {
	cfg := characterConfig(t, "")
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, page := range []string{"/", "/workspace", "/chat"} {
		body := serve(application.Handler, signedIn(t, cfg, http.MethodGet, page, "")).Body.String()
		for _, gone := range []string{"data-message-box", "data-talk", "lead_message.js", "companion_talk.js"} {
			if strings.Contains(body, gone) {
				t.Errorf("%s still has %q", page, gone)
			}
		}
	}
	state := serve(application.Handler, signedIn(t, cfg, http.MethodGet, "/api/companion", ""))
	talk := serve(application.Handler, signedIn(t, cfg, http.MethodPost, "/api/companion/talk", `{"message":"hi"}`))
	unknown := serve(application.Handler, signedIn(t, cfg, http.MethodPost, "/api/nothing", `{}`))

	if state.Code != http.StatusNotFound || talk.Code != unknown.Code || talk.Code < http.StatusBadRequest {
		t.Fatalf("state = %d talk = %d unknown = %d", state.Code, talk.Code, unknown.Code)
	}
}
