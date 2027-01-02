package infrastructure

import (
	"bytes"
	"crypto/x509"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

const testDeviceID = "0123456789abcdef"

func issue(t *testing.T, kind domain.Kind, name string) (domain.Download, *Authority) {
	t.Helper()
	a := newTestAuthority(t, "home.example.net", fixedClock())
	pkg, err := a.IssueDevice(testDeviceID, name, kind)
	if err != nil {
		t.Fatalf("IssueDevice() error = %v", err)
	}
	return pkg, a
}

func fileNames(pkg domain.Download) []string {
	var names []string
	for _, f := range pkg.Files {
		names = append(names, f.Name)
	}
	return names
}

func TestWindowsPackageHasPfxWithChainOnlyDeviceCA(t *testing.T) {
	pkg, a := issue(t, domain.KindWindows, "Owner PC")

	if got := fileNames(pkg); strings.Join(got, ",") != "qworkflows-"+testDeviceID+".pfx,qworkflows-server-ca.crt" {
		t.Fatalf("files = %v", got)
	}
	_, leaf, chain, err := pkcs12.DecodeChain(pkg.Files[0].Content, pkg.Password)
	if err != nil {
		t.Fatalf("DecodeChain() error = %v", err)
	}
	if leaf.Subject.CommonName != "Owner PC" || len(chain) != 1 {
		t.Fatalf("leaf CN=%q chain=%d", leaf.Subject.CommonName, len(chain))
	}
	if chain[0].Subject.CommonName != "qworkflows remote device CA" {
		t.Fatalf("chain[0] = %q", chain[0].Subject.CommonName)
	}
	serverCA, _ := x509.ParseCertificate(serverCAFromFiles(t, pkg))
	if serverCA.Subject.CommonName == chain[0].Subject.CommonName {
		t.Fatal("server CA is inside the pfx")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: a.DeviceRoots(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, CurrentTime: testNow}); err != nil {
		t.Fatalf("pfx leaf does not verify: %v", err)
	}
}

func TestOtherPackageHasP12AndServerCAOnly(t *testing.T) {
	pkg, _ := issue(t, domain.KindOther, "Tablet")

	if got := fileNames(pkg); strings.Join(got, ",") != "qworkflows-"+testDeviceID+".p12,qworkflows-server-ca.crt" {
		t.Fatalf("files = %v", got)
	}
	if _, _, _, err := pkcs12.DecodeChain(pkg.Files[0].Content, pkg.Password); err != nil {
		t.Fatalf("p12 does not decode: %v", err)
	}
}

func TestIPhonePackageIsProfileWithoutPasswordInside(t *testing.T) {
	pkg, _ := issue(t, domain.KindIPhone, "iPad")

	profile := pkg.Files[0].Content
	if !strings.HasSuffix(pkg.Files[0].Name, ".mobileconfig") {
		t.Fatalf("name = %s", pkg.Files[0].Name)
	}
	if bytes.Contains(profile, []byte(pkg.Password)) {
		t.Fatal("password is inside the profile")
	}
	if !bytes.Contains(profile, []byte("com.apple.security.root")) || !bytes.Contains(profile, []byte("com.apple.security.pkcs12")) {
		t.Fatal("profile misses the root or identity payload")
	}
	if !bytes.Contains(profile, []byte("qworkflows remote device iPad")) {
		t.Fatal("device name missing from the profile")
	}
}

func TestProfileLintsWithPlutilWhenAvailable(t *testing.T) {
	plutil, err := exec.LookPath("plutil")
	if err != nil {
		t.Skip("plutil is not available on this machine")
	}
	pkg, _ := issue(t, domain.KindIPhone, "iPad")
	path := filepath.Join(t.TempDir(), "profile.mobileconfig")
	if err := os.WriteFile(path, pkg.Files[0].Content, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	out, err := exec.Command(plutil, "-lint", path).CombinedOutput()

	if err != nil {
		t.Fatalf("plutil -lint failed: %v\n%s", err, out)
	}
}

func TestDeviceNameWithQuotesIsEscapedInProfile(t *testing.T) {
	pkg := packageForTest(t, `Bob's <PC> & "box"`)

	profile := pkg.Files[0].Content
	if bytes.Contains(profile, []byte("<PC>")) || !bytes.Contains(profile, []byte("Bob&#39;s &lt;PC&gt; &amp; &#34;box&#34;")) {
		t.Fatalf("profile is not escaped: %s", profile)
	}
}

func packageForTest(t *testing.T, name string) domain.Download {
	t.Helper()
	a := newTestAuthority(t, "home.example.net", fixedClock())
	pkg, err := a.IssueDevice(testDeviceID, name, domain.KindIPhone)
	if err != nil {
		t.Fatalf("IssueDevice() error = %v", err)
	}
	return pkg
}

func serverCAFromFiles(t *testing.T, pkg domain.Download) []byte {
	t.Helper()
	for _, f := range pkg.Files {
		if f.Name == serverCAFileName {
			return f.Content
		}
	}
	t.Fatal("server CA file missing")
	return nil
}

func TestNewUUIDHasVersionFourLayout(t *testing.T) {
	uuid, err := newUUID()
	if err != nil {
		t.Fatalf("newUUID() error = %v", err)
	}
	if len(uuid) != 36 || uuid[14] != '4' || !strings.Contains("89AB", string(uuid[19])) {
		t.Fatalf("uuid = %s", uuid)
	}
}
