package infrastructure

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func prepared(t *testing.T, host string, clock func() time.Time) (*Authority, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "remote")
	store, err := OpenStore(dir)
	if err != nil {
		t.Fatalf("OpenStore() error = %v", err)
	}
	a := NewAuthority(store, clock)
	if err := a.Prepare(host, false, false); err != nil {
		t.Fatalf("Prepare() error = %v", err)
	}
	return a, dir
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	return data
}

func TestRefusedServerCAFileIsNeverReplaced(t *testing.T) {
	a, dir := prepared(t, "home.example.net", fixedClock())
	path := filepath.Join(dir, serverCAKeyFile)
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatalf("Chmod() error = %v", err)
	}
	before := fileBytes(t, path)

	err := a.Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("Prepare() accepted a CA key readable by others")
	}
	if !bytes.Equal(before, fileBytes(t, path)) {
		t.Fatal("refused CA key was replaced")
	}
}

func TestSymlinkedServerCAIsRefusedNotReplaced(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	outside := filepath.Join(t.TempDir(), "elsewhere.pem")
	if err := os.Rename(filepath.Join(dir, serverCAPEMFile), outside); err != nil {
		t.Fatalf("Rename() error = %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, serverCAPEMFile)); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}
	store, _ := OpenStore(dir)

	err := NewAuthority(store, fixedClock()).Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("symlinked CA accepted")
	}
	if _, statErr := os.Lstat(filepath.Join(dir, serverCAPEMFile)); statErr != nil {
		t.Fatal("symlinked CA file was replaced")
	}
}

func TestIncompleteCAPairIsAnErrorEvenWithoutDevices(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	if err := os.Remove(filepath.Join(dir, serverCAKeyFile)); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	store, _ := OpenStore(dir)

	err := NewAuthority(store, fixedClock()).Prepare("home.example.net", false, false)

	if err == nil {
		t.Fatal("incomplete CA pair was silently rebuilt")
	}
}

func TestMissingCAWithDevicesIsAnError(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "remote")
	store, _ := OpenStore(dir)

	err := NewAuthority(store, fixedClock()).Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("missing CAs with devices were recreated")
	}
}

func TestDeviceCAMissingWhileServerCAExistsIsAnError(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	for _, name := range []string{deviceCAPEMFile, deviceCAKeyFile} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatalf("Remove() error = %v", err)
		}
	}
	store, _ := OpenStore(dir)

	err := NewAuthority(store, fixedClock()).Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("device CA recreated while devices exist")
	}
}

func TestLoadRejectsKeyThatDoesNotMatchCertificate(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	other, err := newServerCA("home.example.net", testNow)
	if err != nil {
		t.Fatalf("newServerCA() error = %v", err)
	}
	keyPEM, _ := encodeKeyPEM(other.key)
	if err := os.WriteFile(filepath.Join(dir, serverCAKeyFile), keyPEM, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	store, _ := OpenStore(dir)

	err = NewAuthority(store, fixedClock()).Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("mismatched key accepted")
	}
}

func TestLoadRejectsLeafCertificateAsAuthority(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	leafPEM := fileBytes(t, filepath.Join(dir, serverPEMFile))
	if err := os.WriteFile(filepath.Join(dir, serverCAPEMFile), leafPEM, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	store, _ := OpenStore(dir)

	err := NewAuthority(store, fixedClock()).Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("leaf accepted as a CA")
	}
}

func TestLoadRejectsExpiredAuthority(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	store, _ := OpenStore(dir)
	later := func() time.Time { return testNow.AddDate(11, 0, 0) }

	err := NewAuthority(store, later).Prepare("home.example.net", false, true)

	if err == nil {
		t.Fatal("expired CA accepted")
	}
}

func TestLoadRejectsServerCAWhoseConstraintsDoNotMatchHost(t *testing.T) {
	_, dir := prepared(t, "home.example.net", fixedClock())
	store, _ := OpenStore(dir)

	err := NewAuthority(store, fixedClock()).Prepare("other.example.net", false, true)

	if err == nil {
		t.Fatal("CA for another host accepted")
	}
}

func TestServerCertificateKeepsServingWhenRenewalFails(t *testing.T) {
	current := testNow
	a, dir := prepared(t, "home.example.net", func() time.Time { return current })
	before, err := a.ServerCertificate()
	if err != nil {
		t.Fatalf("ServerCertificate() error = %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}
	current = before.Leaf.NotAfter.Add(-(serverRenewBefore - time.Hour))

	after, err := a.ServerCertificate()

	if err != nil || after == nil || after.Leaf.SerialNumber.Cmp(before.Leaf.SerialNumber) != 0 {
		t.Fatalf("renewal failure: cert=%v err=%v", after, err)
	}
}

func TestServerCertificateFailsWhenRenewalFailsAfterExpiry(t *testing.T) {
	current := testNow
	a, dir := prepared(t, "home.example.net", func() time.Time { return current })
	before, err := a.ServerCertificate()
	if err != nil {
		t.Fatalf("ServerCertificate() error = %v", err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll() error = %v", err)
	}
	current = before.Leaf.NotAfter.Add(time.Minute)

	if _, err := a.ServerCertificate(); err == nil {
		t.Fatal("expired certificate served after a failed renewal")
	}
}
