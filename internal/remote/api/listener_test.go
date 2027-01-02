package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	return key
}

func clientCertificate(t *testing.T, issuer *x509.Certificate, issuerKey *ecdsa.PrivateKey, self bool) *tls.Certificate {
	t.Helper()
	key := newKey(t)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(42),
		Subject:      pkix.Name{CommonName: "client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	parent := issuer
	signer := issuerKey
	if self {
		parent, signer = template, key
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer)
	if err != nil {
		t.Fatalf("CreateCertificate() error = %v", err)
	}
	return &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

func serverCAIssuer(t *testing.T, f *fixture) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, "server-ca.key"))
	if err != nil {
		t.Fatalf("read server CA key: %v", err)
	}
	block, _ := pem.Decode(data)
	key, err := x509.ParseECPrivateKey(block.Bytes)
	if err != nil {
		t.Fatalf("ParseECPrivateKey() error = %v", err)
	}
	certBlock, _ := pem.Decode(f.authority.ServerCAPEM())
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		t.Fatalf("ParseCertificate() error = %v", err)
	}
	return cert, key
}

func TestHandshakeRefusesClientsWithoutValidDeviceCertificate(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	caCert, caKey := serverCAIssuer(t, f)
	cases := map[string]*tls.Certificate{
		"no certificate":      nil,
		"self-signed":         clientCertificate(t, nil, nil, true),
		"signed by server CA": clientCertificate(t, caCert, caKey, false),
	}

	for name, cert := range cases {
		if err := f.handshake(f.tlsConfig(cert)); err == nil {
			t.Fatalf("%s: handshake succeeded", name)
		}
	}
}

func TestHandshakeRefusesServerCertificateUsedAsClient(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	serverCert, err := f.service.ServerCertificate()
	if err != nil {
		t.Fatalf("ServerCertificate() error = %v", err)
	}

	err = f.handshake(f.tlsConfig(serverCert))

	if err == nil {
		t.Fatal("server certificate accepted as a client")
	}
}

func TestHandshakeAcceptsEnrolledDeviceAndServesRequests(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)

	status, body := f.do(f.client(&cert), http.MethodGet, "/health", nil)

	if status != http.StatusOK || body != "ok" {
		t.Fatalf("GET /health = %d %q", status, body)
	}
}

func TestListenerSpeaksHTTP2ToDevices(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	req, err := http.NewRequest(http.MethodGet, "https://"+testHost+"/health", nil)
	if err != nil {
		t.Fatalf("NewRequest() error = %v", err)
	}

	resp, err := f.client(&cert).Do(req)

	if err != nil {
		t.Fatalf("Do() error = %v", err)
	}
	defer resp.Body.Close()
	if resp.ProtoMajor != 2 {
		t.Fatalf("ProtoMajor = %d", resp.ProtoMajor)
	}
}

func TestHandshakeRefusesTLS12AndSessionResumption(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	old := f.tlsConfig(&cert)
	old.MaxVersion = tls.VersionTLS12

	if err := f.handshake(old); err == nil {
		t.Fatal("TLS 1.2 handshake succeeded")
	}
	if resumed := resumptionCount(t, f, cert); resumed != 0 {
		t.Fatalf("session resumed %d times", resumed)
	}
}

func resumptionCount(t *testing.T, f *fixture, cert tls.Certificate) int {
	t.Helper()
	config := f.tlsConfig(&cert)
	config.ClientSessionCache = tls.NewLRUClientSessionCache(4)
	resumed := 0
	for range 2 {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: requestTimeout}, "tcp", f.addr, config)
		if err != nil {
			t.Fatalf("dial error = %v", err)
		}
		if conn.ConnectionState().DidResume {
			resumed++
		}
		_ = conn.Close()
	}
	return resumed
}

func TestRemovedDeviceLosesNewAndOpenConnections(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, device := f.enroll("Laptop", domain.AccessWrite)
	client := f.client(&cert)
	if status, _ := f.do(client, http.MethodGet, "/health", nil); status != http.StatusOK {
		t.Fatalf("before removal status = %d", status)
	}

	if err := f.service.Remove(device.ID); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	if status, _ := f.do(client, http.MethodGet, "/health", nil); status == http.StatusOK {
		t.Fatal("removed device still served")
	}
	if err := f.handshake(f.tlsConfig(&cert)); err == nil {
		t.Fatal("removed device can still handshake")
	}
}

func TestRemovalEndsOpenEventStream(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, device := f.enroll("Laptop", domain.AccessView)
	resp, err := f.client(&cert).Get("https://" + testHost + "/stream")
	if err != nil {
		t.Fatalf("stream Get() error = %v", err)
	}
	defer resp.Body.Close()
	if _, err := io.ReadFull(resp.Body, make([]byte, 5)); err != nil {
		t.Fatalf("first chunk error = %v", err)
	}

	if err := f.service.Remove(device.ID); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("event stream kept running after removal")
	}
}

func TestLoweringToViewBlocksWritesOnOpenConnection(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, device := f.enroll("Laptop", domain.AccessWrite)
	client := f.client(&cert)
	if status, _ := f.do(client, http.MethodPost, "/write", withOrigin(testOrigin)); status != http.StatusOK {
		t.Fatalf("write before change = %d", status)
	}

	if err := f.service.SetAccess(device.ID, domain.AccessView); err != nil {
		t.Fatalf("SetAccess() error = %v", err)
	}

	status, body := f.do(client, http.MethodPost, "/write", withOrigin(testOrigin))
	if status == http.StatusOK || body == "written" {
		t.Fatalf("view device still writes: %d %q", status, body)
	}
}

func TestViewDeviceWriteIsRefusedWithViewOnlyReason(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Viewer", domain.AccessView)

	status, body := f.do(f.client(&cert), http.MethodPost, "/write", withOrigin(testOrigin))

	if status != http.StatusForbidden || body != viewOnlyBody+"\n" {
		t.Fatalf("view write = %d %q", status, body)
	}
}

func TestBlockAndAllowGateNewConnections(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	if err := f.service.SetBlocked(true); err != nil {
		t.Fatalf("SetBlocked() error = %v", err)
	}
	if err := f.handshake(f.tlsConfig(&cert)); err == nil {
		t.Fatal("blocked device handshake succeeded")
	}

	if err := f.service.SetBlocked(false); err != nil {
		t.Fatalf("SetBlocked(false) error = %v", err)
	}

	if err := f.handshake(f.tlsConfig(&cert)); err != nil {
		t.Fatalf("allowed device handshake error = %v", err)
	}
}

func TestSlowHandshakeIsClosedAndTotalLimitRefusesExcess(t *testing.T) {
	f := startFixture(t, Limits{PendingTotal: 1, PendingPerSource: 1, AdmittedTotal: 8, AdmittedPerDevice: 8, HandshakeTimeout: 300 * time.Millisecond})
	holder := dialRaw(t, f.addr)
	defer holder.Close()
	excess := dialRaw(t, f.addr)
	defer excess.Close()

	if !closedByServer(excess, 2*time.Second) {
		t.Fatal("excess connection was not closed")
	}
	if !closedByServer(holder, 2*time.Second) {
		t.Fatal("slow handshake was not closed after the timeout")
	}
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	if err := f.handshake(f.tlsConfig(&cert)); err != nil {
		t.Fatalf("slot not released after the timeout: %v", err)
	}
}

func dialRaw(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	return conn
}

func closedByServer(conn net.Conn, within time.Duration) bool {
	_ = conn.SetReadDeadline(time.Now().Add(within))
	_, err := conn.Read(make([]byte, 1))
	netErr, isNet := err.(net.Error)
	return err != nil && !(isNet && netErr.Timeout())
}

func TestPerSourceLimitCountsIPv6ByPrefix(t *testing.T) {
	guarded := newGuardedListener(nil, nil, Limits{PendingTotal: 10, PendingPerSource: 1, AdmittedTotal: 10, AdmittedPerDevice: 1, HandshakeTimeout: time.Minute}, func(string, string) {})

	first := guarded.reservePending(&fakeConn{}, sourceKey(&net.TCPAddr{IP: net.ParseIP("2001:db8:1::5")}))
	sameNet := guarded.reservePending(&fakeConn{}, sourceKey(&net.TCPAddr{IP: net.ParseIP("2001:db8:1::6")}))
	otherNet := guarded.reservePending(&fakeConn{}, sourceKey(&net.TCPAddr{IP: net.ParseIP("2001:db9::1")}))

	if !first || sameNet || !otherNet {
		t.Fatalf("reserve results = %v %v %v", first, sameNet, otherNet)
	}
}

type fakeConn struct{ net.Conn }

func TestRequestRulesRefuseWrongHostOriginAndFetchMetadata(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	client := f.client(&cert)
	cases := []struct {
		name   string
		method string
		mutate func(*http.Request)
		want   int
	}{
		{"wrong host", http.MethodGet, func(r *http.Request) { r.Host = "evil.example" }, http.StatusForbidden},
		{"foreign origin on write", http.MethodPost, withOrigin("https://evil.example"), http.StatusForbidden},
		{"write without origin or fetch site", http.MethodPost, nil, http.StatusForbidden},
		{"write same-origin without origin", http.MethodPost, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") }, http.StatusOK},
		{"write with own origin", http.MethodPost, withOrigin(testOrigin), http.StatusOK},
		{"cross-site subresource get", http.MethodGet, func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.Header.Set("Sec-Fetch-Mode", "no-cors")
		}, http.StatusForbidden},
		{"cross-site navigation get", http.MethodGet, func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Site", "cross-site")
			r.Header.Set("Sec-Fetch-Mode", "navigate")
		}, http.StatusOK},
	}
	for _, tc := range cases {
		path := "/health"
		if tc.method == http.MethodPost {
			path = "/write"
		}
		if status, body := f.do(client, tc.method, path, tc.mutate); status != tc.want {
			t.Fatalf("%s: status = %d body %q, want %d", tc.name, status, body, tc.want)
		}
	}
}

func TestRemoteRoutesRedirectLoginAndRefuseDevicesPage(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Laptop", domain.AccessWrite)
	client := f.client(&cert)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	loginStatus, _ := f.do(client, http.MethodGet, "/login", nil)
	devicesStatus, _ := f.do(client, http.MethodGet, "/devices", nil)
	apiStatus, _ := f.do(client, http.MethodGet, "/api/devices", nil)

	if loginStatus != http.StatusSeeOther || devicesStatus != http.StatusForbidden || apiStatus != http.StatusForbidden {
		t.Fatalf("login=%d devices=%d api=%d", loginStatus, devicesStatus, apiStatus)
	}
}

func TestRoutesAreRefusedWithoutCertificate(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	for _, path := range []string{"/health", "/devices", "/write", "/login", "/auth/logout", "/api/devices"} {
		req, _ := http.NewRequest(http.MethodGet, "https://"+testHost+path, nil)
		if _, err := f.client(nil).Do(req); err == nil {
			t.Fatalf("%s served without a certificate", path)
		}
	}
}

func TestSpoofedForwardingHeadersDoNotGrantAccess(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	cert, _ := f.enroll("Viewer", domain.AccessView)
	spoof := func(r *http.Request) {
		r.Header.Set("X-Qw-Remote", "0")
		r.Header.Set("X-Forwarded-For", "127.0.0.1")
		r.Header.Set("Origin", testOrigin)
	}

	status, body := f.do(f.client(&cert), http.MethodPost, "/write", spoof)

	if status != http.StatusForbidden || body != viewOnlyBody+"\n" {
		t.Fatalf("spoofed view write = %d %q", status, body)
	}
}

func TestClientFromUnknownIssuerIsRefused(t *testing.T) {
	f := startFixture(t, DefaultLimits)
	other := newKey(t)
	cert := clientCertificate(t, nil, other, true)
	if err := f.handshake(f.tlsConfig(cert)); err == nil {
		t.Fatal("client from an unknown CA accepted")
	}
}
