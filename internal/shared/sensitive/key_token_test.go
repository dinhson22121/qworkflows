package sensitive

import "testing"

func TestTokenIsAWholeWordNotASubstring(t *testing.T) {
	tests := []struct {
		key     string
		isKey   bool
		isStrng bool
	}{
		{key: "tokenizer", isKey: false},
		{key: "tokenize", isKey: false},
		{key: "tokenizer_name", isKey: false},
		{key: "token", isKey: true, isStrng: true},
		{key: "apitoken", isKey: true, isStrng: true},
		{key: "githubToken", isKey: true, isStrng: true},
		{key: "GITHUB_TOKEN", isKey: true, isStrng: true},
		{key: "tokens", isKey: true, isStrng: false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := IsKey(tt.key); got != tt.isKey {
				t.Fatalf("IsKey(%q) = %v, want %v", tt.key, got, tt.isKey)
			}
			if tt.isKey {
				if got := IsStrongKey(tt.key); got != tt.isStrng {
					t.Fatalf("IsStrongKey(%q) = %v, want %v", tt.key, got, tt.isStrng)
				}
			}
		})
	}
}
