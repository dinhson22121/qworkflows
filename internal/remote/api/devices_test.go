package api

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/platform/config"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

type devicesFixture struct {
	*fixture
	mux *http.ServeMux
}

func newDevicesFixture(t *testing.T, configured bool) *devicesFixture {
	t.Helper()
	f := startFixture(t, DefaultLimits)
	renderer, err := web.NewRenderer(web.TemplateFS(), nil)
	if err != nil {
		t.Fatalf("NewRenderer() error = %v", err)
	}
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("i18n.Load() error = %v", err)
	}
	deps := DevicesDeps{Manager: f.service, Renderer: renderer, Bundle: bundle, Runtime: func() RuntimeStatus { return RuntimeStatus{Listening: true} }}
	deps.Settings = config.RemoteSettings{Addr: "127.0.0.1:8443", Host: "remote.example.test", Port: "8443", URL: "https://remote.example.test:8443"}
	if !configured {
		deps.Manager = nil
		deps.Settings = config.RemoteSettings{}
	}
	mux := http.NewServeMux()
	RegisterDevices(mux, deps)
	return &devicesFixture{fixture: f, mux: mux}
}

func (d *devicesFixture) settings() config.RemoteSettings {
	return config.RemoteSettings{Addr: "127.0.0.1:8443", Host: testHost, Port: "8443", URL: "https://" + testHost + ":8443"}
}

func (d *devicesFixture) serve(method, target string, form url.Values, access *web.Access) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if access != nil {
		req = req.WithContext(web.WithAccess(req.Context(), *access))
	}
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)
	return rec
}

func localAccess() *web.Access { return nil }

func remoteAccess(viewOnly bool) *web.Access {
	return &web.Access{Remote: true, DeviceID: "x", DeviceName: "Phone", ViewOnly: viewOnly}
}

func TestPageExplainsSetUpWhenRemoteIsNotConfigured(t *testing.T) {
	d := newDevicesFixture(t, false)

	rec := d.serve(http.MethodGet, "/devices", nil, localAccess())

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "QW_REMOTE_ADDR") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPageRendersStatusAndNoInlineScriptOrStyle(t *testing.T) {
	d := newDevicesFixture(t, true)

	rec := d.serve(http.MethodGet, "/devices", nil, localAccess())
	body := rec.Body.String()

	if rec.Code != http.StatusOK || !strings.Contains(body, "Remote port") {
		t.Fatalf("status=%d", rec.Code)
	}
	if strings.Contains(body, "<script>") || strings.Contains(body, " style=") || strings.Contains(body, "innerHTML") {
		t.Fatal("page has inline script or style")
	}
}

func TestAddCreatesDeviceShowsPasswordOnceAndServesFiles(t *testing.T) {
	d := newDevicesFixture(t, true)
	form := url.Values{"name": {"Owner PC"}, "kind": {"windows"}, "access": {"write"}}

	rec := d.serve(http.MethodPost, "/devices", form, localAccess())
	body := rec.Body.String()

	if rec.Code != http.StatusOK || !strings.Contains(body, "Import-PfxCertificate") {
		t.Fatalf("add status=%d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("one-time page is cacheable")
	}
	token, file := hiddenValue(t, body, "token"), hiddenValue(t, body, "file")
	dl := d.serve(http.MethodPost, "/devices/download", url.Values{"token": {token}, "file": {file}}, localAccess())
	if dl.Code != http.StatusOK || dl.Header().Get("Cache-Control") != "no-store" || len(dl.Body.Bytes()) == 0 {
		t.Fatalf("download status=%d headers=%v", dl.Code, dl.Header())
	}
	again := d.serve(http.MethodPost, "/devices/download", url.Values{"token": {token}, "file": {file}}, localAccess())
	if again.Code != http.StatusGone {
		t.Fatalf("second download status = %d", again.Code)
	}
}

func hiddenValue(t *testing.T, body, name string) string {
	t.Helper()
	marker := `name="` + name + `" value="`
	start := strings.Index(body, marker)
	if start < 0 {
		t.Fatalf("no %s field", name)
	}
	start += len(marker)
	end := strings.Index(body[start:], `"`)
	return body[start : start+end]
}

func TestAddRejectsUnsafeNameWithReason(t *testing.T) {
	d := newDevicesFixture(t, true)

	rec := d.serve(http.MethodPost, "/devices", url.Values{"name": {`Bob"`}, "kind": {"other"}, "access": {"view"}}, localAccess())

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "1 to 40") {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestAddRejectsUnknownKindAndAccess(t *testing.T) {
	d := newDevicesFixture(t, true)

	badKind := d.serve(http.MethodPost, "/devices", url.Values{"name": {"A"}, "kind": {"android"}, "access": {"view"}}, localAccess())
	badAccess := d.serve(http.MethodPost, "/devices", url.Values{"name": {"A"}, "kind": {"other"}, "access": {"admin"}}, localAccess())

	if badKind.Code != http.StatusBadRequest || badAccess.Code != http.StatusBadRequest {
		t.Fatalf("kind=%d access=%d", badKind.Code, badAccess.Code)
	}
}

func TestChangeAccessRemoveAndBlockLocally(t *testing.T) {
	d := newDevicesFixture(t, true)
	added, err := d.service.AddDevice("Laptop", domain.AccessView, domain.KindOther)
	if err != nil {
		t.Fatalf("AddDevice() error = %v", err)
	}
	id := added.Device.ID

	change := d.serve(http.MethodPost, "/devices/"+id+"/access", url.Values{"access": {"write"}}, localAccess())
	if change.Code != http.StatusSeeOther || d.service.Devices()[0].Access != domain.AccessWrite {
		t.Fatalf("change status=%d", change.Code)
	}
	block := d.serve(http.MethodPost, "/devices/block", url.Values{"blocked": {"1"}}, localAccess())
	if block.Code != http.StatusSeeOther {
		t.Fatalf("block status=%d", block.Code)
	}
	if _, blocked := d.service.Status(); !blocked {
		t.Fatal("not blocked")
	}
	remove := d.serve(http.MethodPost, "/devices/"+id+"/remove", nil, localAccess())
	missing := d.serve(http.MethodPost, "/devices/nope/remove", nil, localAccess())

	if remove.Code != http.StatusSeeOther || len(d.service.Devices()) != 0 || missing.Code != http.StatusNotFound {
		t.Fatalf("remove=%d missing=%d", remove.Code, missing.Code)
	}
}

func TestDeviceManagementIsRefusedForRemoteRequests(t *testing.T) {
	d := newDevicesFixture(t, true)
	added, _ := d.service.AddDevice("Laptop", domain.AccessWrite, domain.KindOther)
	id := added.Device.ID
	remote := remoteAccess(false)
	cases := []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodGet, "/devices", nil},
		{http.MethodPost, "/devices", url.Values{"name": {"X"}, "kind": {"other"}, "access": {"view"}}},
		{http.MethodPost, "/devices/" + id + "/access", url.Values{"access": {"view"}}},
		{http.MethodPost, "/devices/" + id + "/remove", nil},
		{http.MethodPost, "/devices/download", url.Values{"token": {"t"}, "file": {"f"}}},
	}
	for _, tc := range cases {
		if rec := d.serve(tc.method, tc.path, tc.form, remote); rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s from a remote device: status %d", tc.method, tc.path, rec.Code)
		}
	}
	if len(d.service.Devices()) != 1 {
		t.Fatal("remote request changed the device list")
	}
}

func TestRemoteWriteDeviceMayBlockButViewDeviceMayNot(t *testing.T) {
	d := newDevicesFixture(t, true)

	view := d.serve(http.MethodPost, "/devices/block", url.Values{"blocked": {"1"}}, remoteAccess(true))
	if view.Code != http.StatusForbidden || view.Body.String() != "device_view_only\n" {
		t.Fatalf("view device block = %d %q", view.Code, view.Body.String())
	}
	if _, blocked := d.service.Status(); blocked {
		t.Fatal("view device blocked access")
	}

	write := d.serve(http.MethodPost, "/devices/block", url.Values{"blocked": {"1"}}, remoteAccess(false))
	if write.Code != http.StatusNoContent {
		t.Fatalf("write device block = %d", write.Code)
	}
	if _, blocked := d.service.Status(); !blocked {
		t.Fatal("write device could not block")
	}
}

type routeRecorder struct {
	patterns []string
}

func (r *routeRecorder) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	r.patterns = append(r.patterns, pattern)
}

func TestEveryDeviceRouteIsCollectedAndRefusedWithoutCertificate(t *testing.T) {
	d := newDevicesFixture(t, true)
	recorder := &routeRecorder{}
	RegisterDevices(recorder, DevicesDeps{Manager: d.service, Settings: d.settings()})
	if len(recorder.patterns) == 0 {
		t.Fatal("no routes recorded")
	}
	gate := NewGate(GateOptions{Service: d.service, Host: testHost, Origin: testOrigin, Now: time.Now, Next: d.mux})

	for _, pattern := range recorder.patterns {
		method, path := splitPattern(pattern)
		req := httptest.NewRequest(method, "https://"+testHost+path, nil)
		rec := httptest.NewRecorder()
		gate.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s reached the handler without a certificate: status %d", pattern, rec.Code)
		}
	}
}

func splitPattern(pattern string) (string, string) {
	method, path, found := strings.Cut(pattern, " ")
	if !found {
		return http.MethodGet, pattern
	}
	return method, strings.ReplaceAll(strings.ReplaceAll(path, "{id}", "abc"), "{$}", "")
}

func TestRemoteWriteDeviceBlockGoesThroughGate(t *testing.T) {
	d := newDevicesFixture(t, true)
	cert, _ := d.fixture.enroll("Phone", domain.AccessWrite)
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatalf("ParseCertificate() error = %v", err)
	}
	gate := NewGate(GateOptions{Service: d.service, Host: testHost, Origin: testOrigin, Now: time.Now, Next: d.mux})
	req := httptest.NewRequest(http.MethodPost, "https://"+testHost+"/devices/block", strings.NewReader("blocked=1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", testOrigin)
	req.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{parsed}}
	rec := httptest.NewRecorder()

	gate.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("remote block status = %d body=%q", rec.Code, rec.Body.String())
	}
	if _, blocked := d.service.Status(); !blocked {
		t.Fatal("remote write device could not block")
	}
}

func TestNoticeFromQueryAcceptsOnlyKnownKeys(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/devices?notice=devices.notice.removed", nil)
	other := httptest.NewRequest(http.MethodGet, "/devices?notice=<script>", nil)

	if noticeFromQuery(req) != "devices.notice.removed" || noticeFromQuery(other) != "" {
		t.Fatal("notice query not restricted")
	}
}

func TestBlockWithoutRemoteSetUpAnswersConflict(t *testing.T) {
	d := newDevicesFixture(t, false)

	rec := d.serve(http.MethodPost, "/devices/block", url.Values{"blocked": {"1"}}, localAccess())

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestDevicePageActionsFailClosedWithoutManager(t *testing.T) {
	d := newDevicesFixture(t, false)
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/devices"},
		{http.MethodPost, "/devices/x/access"},
		{http.MethodPost, "/devices/x/remove"},
		{http.MethodPost, "/devices/download"},
	} {
		if rec := d.serve(route.method, route.path, url.Values{}, localAccess()); rec.Code != http.StatusConflict {
			t.Fatalf("%s %s without remote: status %d", route.method, route.path, rec.Code)
		}
	}
}

func TestChangeAccessRejectsBadAccessAndUnknownDevice(t *testing.T) {
	d := newDevicesFixture(t, true)

	bad := d.serve(http.MethodPost, "/devices/x/access", url.Values{"access": {"admin"}}, localAccess())
	missing := d.serve(http.MethodPost, "/devices/nope/access", url.Values{"access": {"view"}}, localAccess())

	if bad.Code != http.StatusBadRequest || missing.Code != http.StatusNotFound {
		t.Fatalf("bad=%d missing=%d", bad.Code, missing.Code)
	}
}

func TestDownloadOfUnknownTokenIsGone(t *testing.T) {
	d := newDevicesFixture(t, true)

	rec := d.serve(http.MethodPost, "/devices/download", url.Values{"token": {"nope"}, "file": {"x"}}, localAccess())

	if rec.Code != http.StatusGone {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestMalformedFormIsRejected(t *testing.T) {
	d := newDevicesFixture(t, true)
	req := httptest.NewRequest(http.MethodPost, "/devices", strings.NewReader("%zz"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	d.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestPageShowsRuntimeErrorAndBlockedState(t *testing.T) {
	d := newDevicesFixture(t, true)
	if err := d.service.SetBlocked(true); err != nil {
		t.Fatalf("SetBlocked() error = %v", err)
	}
	renderer, _ := web.NewRenderer(web.TemplateFS(), nil)
	bundle, _ := i18n.Load()
	mux := http.NewServeMux()
	RegisterDevices(mux, DevicesDeps{Manager: d.service, Settings: d.settings(), Renderer: renderer, Bundle: bundle, Runtime: func() RuntimeStatus { return RuntimeStatus{Error: "address in use"} }})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/devices?notice=devices.notice.allowed", nil))

	body := rec.Body.String()
	if !strings.Contains(body, "address in use") || !strings.Contains(body, "All remote access is blocked") {
		t.Fatalf("page missing runtime error or blocked state")
	}
}
