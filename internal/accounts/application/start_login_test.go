package application

import (
	"errors"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/accounts/domain"
)

func TestStartLoginBuildsAttemptWithChallengeDerivedFromVerifier(t *testing.T) {
	identity := &fakeIdentity{authURL: "https://idp.test/auth"}
	tokens := &sequenceTokens{values: []string{"state-1", "nonce-1", "verifier-1"}}
	useCase := NewStartLogin(identity, tokens)

	authURL, attempt, err := useCase.Execute()

	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := domain.LoginAttempt{State: "state-1", Nonce: "nonce-1", CodeVerifier: "verifier-1"}
	if attempt != want {
		t.Fatalf("attempt = %+v, want %+v", attempt, want)
	}
	if identity.gotChallenge != attempt.CodeChallenge() {
		t.Fatalf("challenge passed to identity = %q, want %q", identity.gotChallenge, attempt.CodeChallenge())
	}
	if !strings.HasPrefix(authURL, "https://idp.test/auth?state=state-1&nonce=nonce-1") {
		t.Fatalf("authURL = %q", authURL)
	}
}

func TestStartLoginReturnsErrorWhenRandomGenerationFails(t *testing.T) {
	tests := []struct {
		name   string
		values []string
	}{
		{name: "state", values: nil},
		{name: "nonce", values: []string{"state-1"}},
		{name: "verifier", values: []string{"state-1", "nonce-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCase := NewStartLogin(&fakeIdentity{}, &failingAfter{values: tt.values, err: errFake})

			_, _, err := useCase.Execute()

			if !errors.Is(err, errFake) {
				t.Fatalf("Execute() error = %v, want wrapped errFake", err)
			}
		})
	}
}

type failingAfter struct {
	values []string
	err    error
}

func (f *failingAfter) Random() (string, error) {
	if len(f.values) == 0 {
		return "", f.err
	}
	value := f.values[0]
	f.values = f.values[1:]
	return value, nil
}
