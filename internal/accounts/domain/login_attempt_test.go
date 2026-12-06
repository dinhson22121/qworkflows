package domain

import "testing"

func TestCodeChallengeMatchesRFC7636S256Vector(t *testing.T) {
	attempt := LoginAttempt{CodeVerifier: "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"}

	got := attempt.CodeChallenge()

	const want = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
	if got != want {
		t.Fatalf("CodeChallenge() = %q, want %q", got, want)
	}
}

func TestNotAllowedErrorMatchesSentinel(t *testing.T) {
	err := NotAllowedError{Email: "x@example.com"}

	if !err.Is(ErrNotAllowed) {
		t.Fatal("NotAllowedError must match ErrNotAllowed")
	}
	if err.Is(ErrEmailUnverified) {
		t.Fatal("NotAllowedError must not match other sentinels")
	}
	if err.Error() == "" {
		t.Fatal("NotAllowedError must have a message")
	}
}
