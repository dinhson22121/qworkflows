package infrastructure

import (
	"encoding/base64"
	"testing"
)

func TestCryptoTokenGeneratorReturnsUniqueBase64URLTokens(t *testing.T) {
	generator := CryptoTokenGenerator{}

	first, err := generator.Random()
	if err != nil {
		t.Fatalf("Random() error = %v", err)
	}
	second, err := generator.Random()
	if err != nil {
		t.Fatalf("Random() error = %v", err)
	}

	raw, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil {
		t.Fatalf("token is not raw base64url: %v", err)
	}
	if len(raw) != randomTokenBytes {
		t.Fatalf("token decodes to %d bytes, want %d", len(raw), randomTokenBytes)
	}
	if first == second {
		t.Fatal("consecutive tokens must differ")
	}
}
