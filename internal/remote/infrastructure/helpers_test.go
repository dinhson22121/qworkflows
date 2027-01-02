package infrastructure

import (
	"bytes"
	"crypto/x509"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/remote/domain"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

func withDNS(opts x509.VerifyOptions, name string) x509.VerifyOptions {
	opts.DNSName = name
	return opts
}

func decodeIdentityParts(t *testing.T, pkg domain.Download) (*x509.Certificate, []*x509.Certificate) {
	t.Helper()
	identity := pkg.Files[0].Content
	_, leaf, chain, err := pkcs12.DecodeChain(identity, pkg.Password)
	if err != nil {
		t.Fatalf("DecodeChain() error = %v", err)
	}
	return leaf, chain
}

func containsRune(s string, r rune) bool {
	return strings.ContainsRune(s, r)
}

func containsBytes(data, needle []byte) bool {
	return len(needle) > 0 && bytes.Contains(data, needle)
}
