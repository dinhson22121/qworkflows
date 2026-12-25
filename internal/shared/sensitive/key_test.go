package sensitive

import "testing"

func TestIsKeyMatchesSegmentsOnly(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{key: "pass", want: true},
		{key: "dbPass", want: true},
		{key: "db-pw", want: true},
		{key: "passage", want: false},
		{key: "compass", want: false},
		{key: "bypass", want: false},
		{key: "author", want: false},
		{key: "authority", want: false},
		{key: "OAUTH_CLIENT", want: true},
		{key: "DBPass", want: true},
		{key: "SSHKey", want: true},
		{key: "TLSKey", want: true},
		{key: "AWSAuth", want: true},
		{key: "JWTKey", want: true},
		{key: "APIKeyID", want: true},
		{key: "HTTPServer", want: false},
		{key: "IDKeys", want: false},
		{key: "KEYBOARD", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := IsKey(tt.key); got != tt.want {
				t.Fatalf("IsKey(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestIsKeyVocabulary(t *testing.T) {
	dot := "."
	tests := []struct {
		name string
		key  string
		want bool
	}{
		{name: "auth segment", key: "auth", want: true},
		{name: "pwd segment", key: "pwd", want: true},
		{name: "pass segment", key: "pass", want: true},
		{name: "key segment", key: "key", want: true},
		{name: "bearer segment", key: "bearer", want: true},
		{name: "dotted api key", key: "api" + dot + "key", want: true},
		{name: "upper snake api key", key: "API" + "_" + "KEY", want: true},
		{name: "keyring is not a key segment", key: "key" + "ring", want: false},
		{name: "monkey is not a key segment", key: "mon" + "key", want: false},
		{name: "plain name", key: "name", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsKey(tt.key); got != tt.want {
				t.Fatalf("IsKey(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestIsAuthorizationKey(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{key: "Authorization", want: true},
		{key: "proxy-authorization", want: true},
		{key: "x_authorization", want: true},
		{key: "auth", want: false},
		{key: "author", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := IsAuthorizationKey(tt.key); got != tt.want {
				t.Fatalf("IsAuthorizationKey(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestIsKeyMatchesPassphrasesAndNumberedKeys(t *testing.T) {
	sensitiveKeys := []string{
		"passphrase", "PASSPHRASE", "ssh_passphrase", "pass-phrase",
		"key1", "pass2", "API_KEY_2", "apiKey3", "pwd01", "auth0", "oauth2", "secret_key2",
	}
	for _, key := range sensitiveKeys {
		if !IsKey(key) {
			t.Errorf("IsKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"passage1", "monkey2", "keyring3", "author4", "compass5", "line1", "sha256"} {
		if IsKey(key) {
			t.Errorf("IsKey(%q) = true, want false", key)
		}
	}
}

func TestIsWeakKeyMatchesOnlyTokensPassOrAuth(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{key: "tokens", want: true},
		{key: "max_tokens", want: true},
		{key: "tokens_input", want: true},
		{key: "auth", want: true},
		{key: "password", want: false},
		{key: "token", want: false},
		{key: "accessToken", want: false},
		{key: "oauth_token", want: false},
		{key: "api_key", want: false},
		{key: "password_tokens", want: false},
		{key: "passkey", want: false},
		{key: "author", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := IsWeakKey(tt.key); got != tt.want {
				t.Fatalf("IsWeakKey(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestIsStrongKeyNeedsASecretWord(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{key: "password", want: true},
		{key: "passwd", want: true},
		{key: "token", want: true},
		{key: "accessToken", want: true},
		{key: "oauth_token", want: true},
		{key: "api_key", want: true},
		{key: "client_secret", want: true},
		{key: "private_key", want: true},
		{key: "connection_string", want: true},
		{key: "credentials", want: true},
		{key: "Authorization", want: true},
		{key: "bearer", want: true},
		{key: "pwd", want: true},
		{key: "DB_PASS", want: true},
		{key: "key", want: false},
		{key: "primary_key", want: false},
		{key: "session", want: false},
		{key: "cookie", want: false},
		{key: "auth", want: false},
		{key: "pass", want: false},
		{key: "MYSQL_PWD", want: true},
		{key: "dbPw", want: true},
		{key: "RedisAuth", want: true},
		{key: "SSHKey", want: true},
		{key: "jwt_key", want: true},
		{key: "sort_key", want: false},
		{key: "primary_key", want: false},
		{key: "cache_key", want: false},
		{key: "tokens", want: false},
		{key: "token_count", want: false},
		{key: "cookie_name", want: false},
		{key: "session_id", want: false},
		{key: "password_hint_count", want: false},
		{key: "author", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := IsStrongKey(tt.key); got != tt.want {
				t.Fatalf("IsStrongKey(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}
