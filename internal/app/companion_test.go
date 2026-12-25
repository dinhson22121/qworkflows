package app

import (
	"context"
	accountsdomain "github.com/dinhson22121/qworkflows/internal/accounts/domain"
	accountsinfra "github.com/dinhson22121/qworkflows/internal/accounts/infrastructure"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	companionapp "github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

func companionConfig(t *testing.T, script string) config.Config {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\ncat > /dev/null\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := validConfig(t)
	cfg.AuditLogPath = filepath.Join(dir, "audit.jsonl")
	cfg.LimitsFile = filepath.Join(dir, "home", "limits.json")
	cfg.ClaudeBin = bin
	cfg.CompanionAgent = true
	cfg.CompanionModel = "fake-model"
	cfg.CompanionDailyTokens = 1000
	return cfg
}

func signedIn(t *testing.T, cfg config.Config, method, path, body string) *http.Request {
	t.Helper()
	clock := time.Now
	codec, err := accountsinfra.NewHMACSessionCodec([]byte(cfg.SessionSecret), clock)
	if err != nil {
		t.Fatal(err)
	}
	session := accountsdomain.Session{ID: "s1", Email: cfg.AllowedEmails[0], Name: "Dev", ExpiresAt: clock().Add(time.Hour)}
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

func TestCompanionTalksKeepsHerFilesPrivateAndAuditsTokensOnly(t *testing.T) {
	cfg := companionConfig(t, `echo '{"result":"xin chao chu nha","usage":{"input_tokens":2,"cache_creation_input_tokens":691,"output_tokens":196}}'`)
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	reply := serve(application.Handler, signedIn(t, cfg, http.MethodPost, "/api/companion/talk", `{"message":"question-text"}`))
	state := serve(application.Handler, signedIn(t, cfg, http.MethodGet, "/api/companion", ""))

	if reply.Code != http.StatusOK || !strings.Contains(reply.Body.String(), "xin chao chu nha") || !strings.Contains(state.Body.String(), `"tokens_used":889`) {
		t.Fatalf("reply = %d %s state = %s", reply.Code, reply.Body, state.Body)
	}
	ledger, err := os.Stat(filepath.Join(filepath.Dir(cfg.LimitsFile), "companion-tokens.json"))
	if err != nil || ledger.Mode().Perm() != 0o600 {
		t.Fatalf("ledger: %v %v", ledger, err)
	}
	audit, err := os.ReadFile(cfg.AuditLogPath)
	if err != nil || !strings.Contains(string(audit), "total=889") || strings.Contains(string(audit), "question-text") || strings.Contains(string(audit), "xin chao") {
		t.Fatalf("audit = %s %v", audit, err)
	}
}

func TestCompanionNeedsASessionAndTheSameOrigin(t *testing.T) {
	cfg := companionConfig(t, "exit 1")
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	anonymous := httptest.NewRequest(http.MethodGet, "/api/companion", nil)
	foreign := signedIn(t, cfg, http.MethodPost, "/api/companion/talk", `{"message":"hi"}`)
	foreign.Header.Set("Origin", "http://evil.example")

	if got := serve(application.Handler, anonymous).Code; got != http.StatusUnauthorized {
		t.Errorf("anonymous = %d", got)
	}
	if got := serve(application.Handler, foreign).Code; got != http.StatusForbidden {
		t.Errorf("foreign origin = %d", got)
	}
}

func TestCompanionIsOffUnlessAskedFor(t *testing.T) {
	cfg := validConfig(t)
	cfg.AuditLogPath = filepath.Join(t.TempDir(), "audit.jsonl")
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	state := serve(application.Handler, signedIn(t, cfg, http.MethodGet, "/api/companion", ""))
	talk := serve(application.Handler, signedIn(t, cfg, http.MethodPost, "/api/companion/talk", `{"message":"hi"}`))

	if !strings.Contains(state.Body.String(), `"on":false`) || talk.Code != http.StatusNotFound {
		t.Fatalf("state = %s talk = %d", state.Body, talk.Code)
	}
}

func TestShutdownEndsARunningCompanionCall(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	cfg := companionConfig(t, "touch "+marker+"; sleep 30")
	application, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	wait := application.RunBackground(ctx)
	done := make(chan struct{})
	go func() {
		serve(application.Handler, signedIn(t, cfg, http.MethodPost, "/api/companion/talk", `{"message":"hi"}`))
		close(done)
	}()
	for range 200 {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	start := time.Now()
	stop()

	if !wait(10*time.Second) || time.Since(start) > 8*time.Second {
		t.Fatal("background did not stop")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the request did not end")
	}
}

func TestCompanionSeesAgentsRedactedAndShort(t *testing.T) {
	adapter := observatoryAdapter{now: time.Now, line: shortLine}
	secret := "sk_" + "live_" + strings.Repeat("a", 24)

	got := adapter.line("first\nAPI_KEY=" + secret + " " + strings.Repeat("x", 500))

	if strings.Contains(got, secret) || strings.Contains(got, "\n") || len([]rune(got)) > maxViewLine {
		t.Fatalf("line = %q", got)
	}
	if _, ok := any(adapter).(companionapp.Observatory); !ok {
		t.Fatal("adapter is not an observatory")
	}
}
