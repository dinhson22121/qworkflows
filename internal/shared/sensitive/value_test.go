package sensitive

import (
	"strings"
	"testing"
)

func TestLooksLikeSecretTable(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "mixed alphanumeric token", value: "Xk9fQ2mZr7Lp4Wd8", want: true},
		{name: "lowercase and digits without camel case", value: "a1b2c3d4e5f6g7h8", want: true},
		{name: "base64 with padding", value: "dGhpcyBpcyBhIHNlY3JldA==", want: true},
		{name: "long hex digest", value: "3f9a0c7e2b1d4f6a8e5c9b0d2a7f4e1c", want: true},
		{name: "one slash inside base64", value: "abc/def+ghi123456789", want: true},
		{name: "too short", value: "abc123", want: false},
		{name: "plain letters", value: "authenticationRequiredNow", want: false},
		{name: "digits only", value: "12345678901234567890", want: false},
		{name: "contains a space", value: "hello world 12345678901234", want: false},
		{name: "dotted code expression", value: "settings.theme.default2", want: false},
		{name: "url without password", value: "https://example.test/docs/v1", want: false},
		{name: "absolute path", value: "/usr/local/share/x9abc123456", want: false},
		{name: "home path", value: "~/dir/abc12345678901234", want: false},
		{name: "relative path with word segments", value: "src/internal/cache12345678901", want: false},
		{name: "snake case identifier", value: "qw_language_theme_v2", want: false},
		{name: "camel case identifier with trailing number", value: "processedRecordsCount2024", want: false},
		{name: "empty", value: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LooksLikeSecret(tt.value); got != tt.want {
				t.Fatalf("LooksLikeSecret(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestLooksLikeSecretIsLinearOnLongInputs(t *testing.T) {
	long := strings.Repeat("a1/", 200_000)
	LooksLikeSecret(long)
}
