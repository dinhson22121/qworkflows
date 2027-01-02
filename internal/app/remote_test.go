package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	accountsapi "github.com/dinhson22121/qworkflows/internal/accounts/api"
	leadchatdomain "github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/application"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
	"github.com/dinhson22121/qworkflows/internal/remote/infrastructure"
)

type fakeEntries struct {
	entries []leadchatdomain.AuditEntry
	err     error
}

func (f *fakeEntries) Append(entry leadchatdomain.AuditEntry) error {
	f.entries = append(f.entries, entry)
	return f.err
}

func TestRemoteAuditWritesDeviceNamedEntry(t *testing.T) {
	entries := &fakeEntries{}
	now := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	remoteAudit{audit: entries, now: func() time.Time { return now }}.Record("block", "abc123", "Owner PC")

	if len(entries.entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries.entries))
	}
	got := entries.entries[0]
	if got.User != accountsapi.DevicePrincipalKey("Owner PC", "abc123") || got.Summary != "block" || got.Tool != remoteAuditTool || !got.At.Equal(now) {
		t.Fatalf("entry = %+v", got)
	}
}

func TestRemoteAuditSurvivesAppendFailure(t *testing.T) {
	entries := &fakeEntries{err: errAppend}

	remoteAudit{audit: entries, now: time.Now}.Record("remove", "id", "Phone")

	if len(entries.entries) != 1 {
		t.Fatal("append was not attempted")
	}
}

var errAppend = errors.New("disk full")

func TestNewRemoteRuntimeRefusesSymlinkedDirectory(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "remote")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}
	cfg := config.Config{Remote: config.RemoteSettings{Addr: ":8443", Host: "home.example.net", Dir: link}}

	_, err := newRemoteRuntime(cfg, &fakeEntries{})

	if err == nil {
		t.Fatal("remote runtime started on a symlinked directory")
	}
}

func TestRemoteRunReturnsWhenStopped(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "remote")
	cfg := config.Config{Remote: config.RemoteSettings{Addr: "127.0.0.1:0", Host: "home.example.net", Port: "", Dir: dir}}
	runtime, err := newRemoteRuntime(cfg, &fakeEntries{})
	if err != nil {
		t.Fatalf("newRemoteRuntime() error = %v", err)
	}
	runtime.attach(http.NotFoundHandler())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		runtime.run(ctx)
		close(done)
	}()
	cancel()

	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("remote listener did not stop")
	}
}

func TestMaybeRemoteRuntimeIsNilWhenNotConfigured(t *testing.T) {
	runtime, err := maybeRemoteRuntime(config.Config{}, &fakeEntries{})

	if runtime != nil || err != nil {
		t.Fatalf("runtime=%v err=%v", runtime, err)
	}
}

type brokenAuthority struct{}

func (brokenAuthority) Prepare(string, bool, bool) error { return errors.New("ca pair incomplete") }
func (brokenAuthority) ServerCertificate() (*tls.Certificate, error) {
	return nil, errors.New("unused")
}
func (brokenAuthority) DeviceRoots() *x509.CertPool { return x509.NewCertPool() }
func (brokenAuthority) IssueDevice(string, string, domain.Kind) (domain.Download, error) {
	return domain.Download{}, errors.New("unused")
}

func TestRemoteRunReportsOpenFailureInStatus(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "remote")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	store, err := infrastructure.OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	runtime := &remoteRuntime{
		settings: config.RemoteSettings{Addr: "127.0.0.1:0", Host: "home.example.test", Dir: dir},
		service:  application.NewService(store, brokenAuthority{}, remoteAudit{audit: &fakeEntries{}, now: time.Now}, time.Now),
	}

	runtime.run(context.Background())

	if status := runtime.snapshot(); status.Error == "" || status.Listening {
		t.Fatalf("status = %+v", status)
	}
}

func TestRegisterDevicesShowsStartupErrorWithoutRuntime(t *testing.T) {
	mux := http.NewServeMux()
	renderer, _ := web.NewRenderer(web.TemplateFS(), nil)
	bundle, _ := i18n.Load()
	registerDevices(mux, config.Config{Remote: config.RemoteSettings{Addr: "127.0.0.1:1", Host: "h.example.test"}}, nil, errors.New("store damaged"), renderer, bundle)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/devices", nil))

	if !strings.Contains(rec.Body.String(), "store damaged") {
		t.Fatal("startup error is not shown on the devices page")
	}
}

func TestDevicesNavHandlerSetsFlag(t *testing.T) {
	var seen bool
	handler := devicesNavHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = web.DevicesNavFrom(r.Context())
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !seen {
		t.Fatal("nav flag not set")
	}
}
