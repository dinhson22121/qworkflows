package infrastructure

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/dinhson22121/qworkflows/internal/accounts/application"
)

const randomTokenBytes = 32

var _ application.TokenGenerator = CryptoTokenGenerator{}

type CryptoTokenGenerator struct{}

func (CryptoTokenGenerator) Random() (string, error) {
	buf := make([]byte, randomTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
