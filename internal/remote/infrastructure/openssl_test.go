package infrastructure

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
)

const passwordEnv = "QW_TEST_P12_PASSWORD"

func TestOpenSSLReadsBothIdentityKinds(t *testing.T) {
	bin, err := exec.LookPath("openssl")
	if err != nil {
		t.Skip("openssl not installed")
	}
	cases := []struct {
		kind domain.Kind
		name string
	}{
		{domain.KindWindows, "Owner PC"},
		{domain.KindOther, "Other Laptop"},
	}
	for _, tc := range cases {
		pkg, _ := issue(t, tc.kind, tc.name)
		file := filepath.Join(t.TempDir(), fileNames(pkg)[0])
		if err := os.WriteFile(file, pkg.Files[0].Content, 0o600); err != nil {
			t.Fatalf("WriteFile() error = %v", err)
		}
		cmd := exec.Command(bin, "pkcs12", "-in", file, "-info", "-noout", "-passin", "env:"+passwordEnv)
		cmd.Env = append(os.Environ(), passwordEnv+"="+pkg.Password)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: openssl pkcs12 failed: %v\n%s", tc.kind, err, out)
		}
	}
}
