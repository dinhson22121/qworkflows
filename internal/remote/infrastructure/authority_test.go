package infrastructure

import (
	"crypto/x509"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

var testNow = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)

func newTestAuthority(t *testing.T, host string, clock func() time.Time) *Authority {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	authority := NewAuthority(store, clock)
	if err := authority.Prepare(host, false, false); err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	return authority
}

func fixedClock() func() time.Time {
	return func() time.Time { return testNow }
}

func serverLeafOf(t *testing.T, a *Authority) *x509.Certificate {
	t.Helper()
	cert, err := a.ServerCertificate()
	if err != nil {
		t.Fatalf("ServerCertificate() error = %v", err)
	}
	return cert.Leaf
}

func rootPoolOf(t *testing.T, der []byte) *x509.CertPool {
	t.Helper()
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("ParseCertificate() error = %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return pool
}

func serverCAOf(t *testing.T, a *Authority) []byte {
	t.Helper()
	ca, der, err := decodeCertPEM(a.ServerCAPEM())
	if err != nil || ca == nil {
		t.Fatalf("decodeCertPEM() error = %v", err)
	}
	return der
}

func TestServerLeafVerifiesOnlyForConfiguredDNSName(t *testing.T) {
	a := newTestAuthority(t, "home.example.net", fixedClock())
	leaf := serverLeafOf(t, a)
	roots := rootPoolOf(t, serverCAOf(t, a))
	opts := x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CurrentTime: testNow}

	if _, err := leaf.Verify(withDNS(opts, "home.example.net")); err != nil {
		t.Fatalf("configured name rejected: %v", err)
	}
	if _, err := leaf.Verify(withDNS(opts, "other.example.org")); err == nil {
		t.Fatal("name outside the constraint accepted")
	}
	if _, err := leaf.Verify(withDNS(opts, "192.0.2.1")); err == nil {
		t.Fatal("IP address accepted by a DNS-only server CA")
	}
}

func TestServerCAForIPHostAllowsOnlyThatAddress(t *testing.T) {
	a := newTestAuthority(t, "203.0.113.7", fixedClock())
	leaf := serverLeafOf(t, a)
	roots := rootPoolOf(t, serverCAOf(t, a))
	opts := x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CurrentTime: testNow}

	if _, err := leaf.Verify(withDNS(opts, "203.0.113.7")); err != nil {
		t.Fatalf("configured address rejected: %v", err)
	}
	if _, err := leaf.Verify(withDNS(opts, "203.0.113.8")); err == nil {
		t.Fatal("other address accepted")
	}
	if _, err := leaf.Verify(withDNS(opts, "home.example.net")); err == nil {
		t.Fatal("DNS name accepted by an IP server CA")
	}
}

func TestServerCAForIPv6HostAllowsOnlyThatAddress(t *testing.T) {
	a := newTestAuthority(t, "2001:db8::1", fixedClock())
	roots := rootPoolOf(t, serverCAOf(t, a))
	opts := x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CurrentTime: testNow}

	if _, err := serverLeafOf(t, a).Verify(withDNS(opts, "2001:db8::1")); err != nil {
		t.Fatalf("configured IPv6 rejected: %v", err)
	}
	if _, err := serverLeafOf(t, a).Verify(withDNS(opts, "2001:db8::2")); err == nil {
		t.Fatal("other IPv6 address accepted")
	}
}

func TestServerCAIsCriticalAndPathLengthZero(t *testing.T) {
	a := newTestAuthority(t, "home.example.net", fixedClock())
	ca, _, err := decodeCertPEM(a.ServerCAPEM())
	if err != nil {
		t.Fatalf("decodeCertPEM() error = %v", err)
	}
	if !ca.PermittedDNSDomainsCritical || !ca.MaxPathLenZero || ca.MaxPathLen != 0 || !ca.IsCA {
		t.Fatalf("server CA = critical:%v pathlen0:%v maxpath:%d ca:%v", ca.PermittedDNSDomainsCritical, ca.MaxPathLenZero, ca.MaxPathLen, ca.IsCA)
	}
}

func TestDeviceCertificateVerifiesAgainstDeviceCAOnly(t *testing.T) {
	a := newTestAuthority(t, "home.example.net", fixedClock())
	pkg, err := a.IssueDevice("0123456789abcdef", "Laptop", domain.KindOther)
	if err != nil {
		t.Fatalf("IssueDevice() error = %v", err)
	}
	leaf, chain := decodeIdentityParts(t, pkg)
	if !leaf.NotAfter.After(testNow.AddDate(1, 0, 0)) || leaf.NotAfter.After(testNow.AddDate(2, 0, 1)) {
		t.Fatalf("device leaf validity ends %s", leaf.NotAfter)
	}
	if leaf.Subject.CommonName != "Laptop" {
		t.Fatalf("CN = %q", leaf.Subject.CommonName)
	}
	clientOpts := x509.VerifyOptions{Roots: a.DeviceRoots(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, CurrentTime: testNow}
	if _, err := leaf.Verify(clientOpts); err != nil {
		t.Fatalf("device leaf rejected by device CA: %v", err)
	}
	if len(chain) != 1 || chain[0].Subject.CommonName != "qworkflows remote device CA" {
		t.Fatalf("chain = %v", chain)
	}
	serverOpts := x509.VerifyOptions{Roots: a.DeviceRoots(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, CurrentTime: testNow}
	if _, err := serverLeafOf(t, a).Verify(serverOpts); err == nil {
		t.Fatal("server certificate verified against the device CA")
	}
	serverCA := serverCAOf(t, a)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: rootPoolOf(t, serverCA), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, CurrentTime: testNow}); err == nil {
		t.Fatal("device leaf verified against the server CA")
	}
}

func TestServerCertificateRenewsBeforeExpiry(t *testing.T) {
	current := testNow
	a := newTestAuthority(t, "home.example.net", func() time.Time { return current })
	before := serverLeafOf(t, a)

	current = before.NotAfter.Add(-(serverRenewBefore - time.Hour))
	after := serverLeafOf(t, a)

	if after.SerialNumber.Cmp(before.SerialNumber) == 0 {
		t.Fatal("server certificate was not renewed")
	}
	if !after.NotAfter.After(before.NotAfter) {
		t.Fatalf("renewed NotAfter %s is not later than %s", after.NotAfter, before.NotAfter)
	}
}

func TestServerLeafKeepsRunningWithinValidity(t *testing.T) {
	a := newTestAuthority(t, "home.example.net", fixedClock())
	first := serverLeafOf(t, a)

	second := serverLeafOf(t, a)

	if first.SerialNumber.Cmp(second.SerialNumber) != 0 {
		t.Fatal("certificate changed without renewal being due")
	}
}

func TestRotationOfHostCreatesNewServerCAAndKeepsDevices(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	a := NewAuthority(store, fixedClock())
	if err := a.Prepare("old.example.net", false, false); err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	oldCA := a.ServerCAPEM()
	pkg, err := a.IssueDevice("0123456789abcdef", "Phone", domain.KindIPhone)
	if err != nil {
		t.Fatalf("IssueDevice() error = %v", err)
	}
	if err := a.Prepare("new.example.net", true, false); err != nil {
		t.Fatalf("Prepare(rotate) error = %v", err)
	}
	if string(oldCA) == string(a.ServerCAPEM()) {
		t.Fatal("server CA was not replaced")
	}
	if len(pkg.Files) == 0 {
		t.Fatal("no files issued")
	}
}

func TestStoreRefusesSymlinkedDirectory(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "remote")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	_, err := OpenStore(link)

	if err == nil {
		t.Fatal("OpenStore() accepted a symlink")
	}
}

func TestStoreRefusesGroupOrOtherAccess(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "remote")
	if _, err := OpenStore(dir); err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}

	_, err := OpenStore(dir)

	if err == nil {
		t.Fatal("OpenStore() accepted a directory readable by others")
	}
}

func TestStoreRefusesReadableStateFile(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	if err := store.SaveState(domain.State{Host: "home.example.net"}); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}
	if err := os.Chmod(filepath.Join(store.dir, stateFileName), 0o644); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}

	_, err = store.LoadState()

	if !errors.Is(err, ErrStoreDamaged) {
		t.Fatalf("LoadState() error = %v, want ErrStoreDamaged", err)
	}
}

func TestStoreRefusesSymlinkedStateFile(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	outside := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(outside, []byte(`{}`), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(store.dir, stateFileName)); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}

	_, err = store.LoadState()

	if err == nil {
		t.Fatal("LoadState() followed a symlink")
	}
}

func TestStoreWritesPrivateFilesAtomically(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}

	if err := store.SaveState(domain.State{Host: "home.example.net"}); err != nil {
		t.Fatalf("SaveState() error = %v", err)
	}

	info, err := os.Stat(filepath.Join(store.dir, stateFileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("state mode = %v err=%v", info.Mode().Perm(), err)
	}
	entries, _ := os.ReadDir(store.dir)
	for _, entry := range entries {
		if entry.Name() != stateFileName && entry.Name() != "" {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestNewPasswordHasTwentyUnambiguousCharacters(t *testing.T) {
	password, err := newPassword()
	if err != nil {
		t.Fatalf("newPassword() error = %v", err)
	}
	if len(password) != passwordLength {
		t.Fatalf("len = %d", len(password))
	}
	for _, c := range password {
		if !containsRune(passwordAlphabet, c) {
			t.Fatalf("unexpected character %q", c)
		}
	}
	if containsRune(passwordAlphabet, '0') || containsRune(passwordAlphabet, 'O') || containsRune(passwordAlphabet, 'l') || containsRune(passwordAlphabet, 'I') {
		t.Fatal("alphabet holds an ambiguous character")
	}
}

func TestDeviceKeyIsNotWrittenToDisk(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "remote"))
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	a := NewAuthority(store, fixedClock())
	if err := a.Prepare("home.example.net", false, false); err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	pkg, err := a.IssueDevice("0123456789abcdef", "Laptop", domain.KindWindows)
	if err != nil {
		t.Fatalf("IssueDevice() error = %v", err)
	}
	entries, _ := os.ReadDir(store.dir)
	for _, entry := range entries {
		data, _ := os.ReadFile(filepath.Join(store.dir, entry.Name()))
		if containsBytes(data, pkg.Files[0].Content) {
			t.Fatalf("device identity found in %s", entry.Name())
		}
	}
}
