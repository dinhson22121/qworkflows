package config

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func envFrom(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func requiredEnv() map[string]string {
	return map[string]string{
		"GOOGLE_CLIENT_ID":     "client-id",
		"GOOGLE_CLIENT_SECRET": "client-secret",
		"QW_ALLOWED_EMAILS":    "Dev@Example.com",
		"QW_SESSION_SECRET":    strings.Repeat("s", 32),
	}
}

func withEnv(overrides map[string]string) map[string]string {
	env := requiredEnv()
	for key, value := range overrides {
		env[key] = value
	}
	return env
}

func TestFromEnvAppliesDefaultsWhenOptionalVariablesAreUnset(t *testing.T) {
	env := requiredEnv()

	cfg, err := FromEnv(envFrom(env), "/home/dev")

	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	if cfg.Addr != "127.0.0.1:8090" {
		t.Errorf("Addr = %q, want default", cfg.Addr)
	}
	if cfg.BaseURL != "http://127.0.0.1:8090" {
		t.Errorf("BaseURL = %q, want derived from addr", cfg.BaseURL)
	}
	if cfg.TranscriptsDir != "/home/dev/.claude/projects" {
		t.Errorf("TranscriptsDir = %q, want default under home", cfg.TranscriptsDir)
	}
	if cfg.QgateURL != "http://127.0.0.1:8080" {
		t.Errorf("QgateURL = %q, want default", cfg.QgateURL)
	}
	if cfg.ClaudeBin != "claude" {
		t.Errorf("ClaudeBin = %q, want claude", cfg.ClaudeBin)
	}
	if len(cfg.TeamRules) != 10 {
		t.Errorf("len(TeamRules) = %d, want 10 default rules", len(cfg.TeamRules))
	}
	if cfg.PricePerMillion["opus"] != 38 || cfg.PricePerMillion["haiku"] != 8 {
		t.Errorf("PricePerMillion = %v, want default prices", cfg.PricePerMillion)
	}
	if !slices.Equal(cfg.AllowedEmails, []string{"dev@example.com"}) {
		t.Errorf("AllowedEmails = %v, want lowercased list", cfg.AllowedEmails)
	}
}

func TestFromEnvReturnsErrorNamingMissingRequiredVariables(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		missing []string
	}{
		{
			name:    "missing google client id",
			env:     map[string]string{"GOOGLE_CLIENT_SECRET": "s", "QW_ALLOWED_EMAILS": "a@b.c"},
			missing: []string{"GOOGLE_CLIENT_ID"},
		},
		{
			name:    "missing google client secret",
			env:     map[string]string{"GOOGLE_CLIENT_ID": "i", "QW_ALLOWED_EMAILS": "a@b.c"},
			missing: []string{"GOOGLE_CLIENT_SECRET"},
		},
		{
			name:    "missing allowed emails",
			env:     map[string]string{"GOOGLE_CLIENT_ID": "i", "GOOGLE_CLIENT_SECRET": "s"},
			missing: []string{"QW_ALLOWED_EMAILS"},
		},
		{
			name:    "blank allowed emails list",
			env:     map[string]string{"GOOGLE_CLIENT_ID": "i", "GOOGLE_CLIENT_SECRET": "s", "QW_ALLOWED_EMAILS": " , "},
			missing: []string{"QW_ALLOWED_EMAILS"},
		},
		{
			name:    "all required variables missing",
			env:     map[string]string{},
			missing: []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "QW_ALLOWED_EMAILS"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FromEnv(envFrom(tt.env), t.TempDir())

			if err == nil {
				t.Fatal("FromEnv() error = nil, want missing config error")
			}
			for _, name := range tt.missing {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not name %s", err, name)
				}
			}
		})
	}
}

func TestFromEnvRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		errPart string
	}{
		{name: "team map entry without equals", env: withEnv(map[string]string{"QW_TEAM_MAP": "code-reviewer"}), errPart: "QW_TEAM_MAP"},
		{name: "non numeric price", env: withEnv(map[string]string{"QW_PRICES": "opus=abc"}), errPart: "QW_PRICES"},
		{name: "base url with ftp scheme", env: withEnv(map[string]string{"QW_BASE_URL": "ftp://example.com"}), errPart: "QW_BASE_URL"},
		{name: "base url without scheme", env: withEnv(map[string]string{"QW_BASE_URL": "example.com"}), errPart: "QW_BASE_URL"},
		{name: "base url with path", env: withEnv(map[string]string{"QW_BASE_URL": "https://example.com/app"}), errPart: "QW_BASE_URL"},
		{name: "base url with user info", env: withEnv(map[string]string{"QW_BASE_URL": "https://user:pw@example.com"}), errPart: "QW_BASE_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FromEnv(envFrom(tt.env), t.TempDir())

			if err == nil || !strings.Contains(err.Error(), tt.errPart) {
				t.Fatalf("FromEnv() error = %v, want error mentioning %s", err, tt.errPart)
			}
		})
	}
}

func TestFromEnvHonoursOverridesAndNormalisesValues(t *testing.T) {
	env := withEnv(map[string]string{
		"QW_ADDR":            "0.0.0.0:9000",
		"QW_BASE_URL":        "https://qw.example.com/",
		"QW_QGATE_URL":       "http://qgate:8080//",
		"QW_TRANSCRIPTS_DIR": "/data/transcripts",
		"QW_CLAUDE_BIN":      "/usr/local/bin/claude",
		"QW_LEAD_PROJECTS":   "ALPHA, beta ,,",
		"QW_QGATE_TOKEN":     "token-value",
	})

	cfg, err := FromEnv(envFrom(env), "/home/dev")

	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	if cfg.Addr != "0.0.0.0:9000" {
		t.Errorf("Addr = %q", cfg.Addr)
	}
	if cfg.BaseURL != "https://qw.example.com" {
		t.Errorf("BaseURL = %q, want normalised origin", cfg.BaseURL)
	}
	if cfg.QgateURL != "http://qgate:8080" {
		t.Errorf("QgateURL = %q, want trailing slashes trimmed", cfg.QgateURL)
	}
	if cfg.TranscriptsDir != "/data/transcripts" {
		t.Errorf("TranscriptsDir = %q", cfg.TranscriptsDir)
	}
	if cfg.ClaudeBin != "/usr/local/bin/claude" {
		t.Errorf("ClaudeBin = %q", cfg.ClaudeBin)
	}
	if cfg.QgateToken != "token-value" {
		t.Errorf("QgateToken = %q", cfg.QgateToken)
	}
	if !slices.Equal(cfg.LeadProjects, []string{"ALPHA", "beta"}) {
		t.Errorf("LeadProjects = %v", cfg.LeadProjects)
	}
}

func TestFromEnvDerivesBaseURLFromListenAddress(t *testing.T) {
	tests := []struct {
		name, addr, baseURL, want, wantErr string
	}{
		{name: "empty host is a wildcard bind", addr: ":8090", wantErr: "QW_BASE_URL"},
		{name: "host is lowercased", addr: "127.0.0.1:8090", baseURL: "https://QW.Example.COM", want: "https://qw.example.com"},
		{name: "loopback ipv6", addr: "[::1]:8090", want: "http://[::1]:8090"},
		{name: "localhost", addr: "localhost:9000", want: "http://localhost:9000"},
		{name: "ipv4 wildcard needs explicit base url", addr: "0.0.0.0:9000", wantErr: "QW_BASE_URL"},
		{name: "ipv6 wildcard needs explicit base url", addr: "[::]:8090", wantErr: "QW_BASE_URL"},
		{name: "wildcard with explicit https base url", addr: "0.0.0.0:9000", baseURL: "https://qw.example.com", want: "https://qw.example.com"},
		{name: "non loopback plain http rejected", addr: "192.168.1.5:8090", wantErr: "https"},
		{name: "address without port", addr: "localhost", wantErr: "host:port"},
		{name: "hostless explicit base url", addr: "127.0.0.1:8090", baseURL: "http://:8090", wantErr: "host"},
		{name: "explicit remote http base url", addr: "127.0.0.1:8090", baseURL: "http://qw.example.com", wantErr: "https"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := withEnv(map[string]string{"QW_ADDR": tt.addr, "QW_BASE_URL": tt.baseURL})

			cfg, err := FromEnv(envFrom(env), "/home/dev")

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("FromEnv() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || cfg.BaseURL != tt.want {
				t.Fatalf("BaseURL = %q, err = %v, want %q", cfg.BaseURL, err, tt.want)
			}
		})
	}
}

func TestSecureCookiesDependsOnLocalHTTPBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    bool
	}{
		{name: "http localhost is insecure", baseURL: "http://localhost:8090", want: false},
		{name: "http loopback ip is insecure", baseURL: "http://127.0.0.1:8090", want: false},
		{name: "https is secure", baseURL: "https://qw.example.com", want: true},
		{name: "https localhost is secure", baseURL: "https://localhost:8443", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Config{BaseURL: tt.baseURL}

			got := cfg.SecureCookies()

			if got != tt.want {
				t.Errorf("SecureCookies() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsEmailAllowedMatchesCaseInsensitively(t *testing.T) {
	tests := []struct {
		name  string
		email string
		want  bool
	}{
		{name: "exact match", email: "dev@example.com", want: true},
		{name: "upper case input", email: "DEV@EXAMPLE.COM", want: true},
		{name: "surrounding whitespace", email: "  Dev@Example.com ", want: true},
		{name: "other address", email: "other@example.com", want: false},
		{name: "empty input", email: "", want: false},
	}
	cfg := Config{AllowedEmails: []string{"dev@example.com"}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cfg.IsEmailAllowed(tt.email)

			if got != tt.want {
				t.Errorf("IsEmailAllowed(%q) = %v, want %v", tt.email, got, tt.want)
			}
		})
	}
}

func TestGoogleRedirectURLAppendsCallbackPath(t *testing.T) {
	cfg := Config{BaseURL: "https://qw.example.com"}

	got := cfg.GoogleRedirectURL()

	if got != "https://qw.example.com/auth/google/callback" {
		t.Errorf("GoogleRedirectURL() = %q", got)
	}
}

func TestParseTeamRulesParsesPairs(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    []TeamRule
		wantErr bool
	}{
		{name: "empty input yields no rules", raw: "", want: nil},
		{name: "pairs are trimmed", raw: " code-reviewer = qa , *build-resolver=dev", want: []TeamRule{
			{Pattern: "code-reviewer", Team: "qa"},
			{Pattern: "*build-resolver", Team: "dev"},
		}},
		{name: "entry without equals", raw: "code-reviewer", wantErr: true},
		{name: "entry with empty pattern", raw: "=qa", wantErr: true},
		{name: "entry with empty team", raw: "code-reviewer=", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTeamRules(tt.raw)

			if tt.wantErr {
				if err == nil {
					t.Fatal("ParseTeamRules() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseTeamRules() error = %v", err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ParseTeamRules() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParsePricesNormalisesFamilyNames(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    map[string]float64
		wantErr bool
	}{
		{name: "empty input yields empty map", raw: "", want: map[string]float64{}},
		{name: "families are lowercased and values parsed", raw: "Opus=38, sonnet = 15.5", want: map[string]float64{"opus": 38, "sonnet": 15.5}},
		{name: "zero price is allowed", raw: "haiku=0", want: map[string]float64{"haiku": 0}},
		{name: "entry without equals", raw: "opus", wantErr: true},
		{name: "non numeric value", raw: "opus=cheap", wantErr: true},
		{name: "negative value", raw: "opus=-1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePrices(tt.raw)

			if tt.wantErr {
				if err == nil {
					t.Fatal("ParsePrices() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("ParsePrices() error = %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("ParsePrices() = %v, want %v", got, tt.want)
			}
			for family, price := range tt.want {
				if got[family] != price {
					t.Errorf("price[%q] = %v, want %v", family, got[family], price)
				}
			}
		})
	}
}

func TestDefaultTeamIsOther(t *testing.T) {
	got := DefaultTeam()

	if got != "other" {
		t.Errorf("DefaultTeam() = %q, want other", got)
	}
}

func TestFromEnvRequiresSessionSecretOfAtLeast32Bytes(t *testing.T) {
	tests := []struct {
		name    string
		secret  string
		wantErr string
	}{
		{name: "missing", secret: "", wantErr: "QW_SESSION_SECRET"},
		{name: "too short", secret: strings.Repeat("s", 31), wantErr: "at least 32 bytes"},
		{name: "exactly 32", secret: strings.Repeat("s", 32)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := FromEnv(envFrom(withEnv(map[string]string{"QW_SESSION_SECRET": tt.secret})), "/home/dev")

			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("FromEnv() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("FromEnv() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestParsePricesRejectsNonFiniteValues(t *testing.T) {
	for _, raw := range []string{"opus=NaN", "opus=Inf", "opus=-Inf", "opus=-1"} {
		if _, err := ParsePrices(raw); err == nil {
			t.Errorf("ParsePrices(%q) error = nil, want error", raw)
		}
	}
}

func TestFromEnvValidatesQgateURL(t *testing.T) {
	tests := []struct {
		name, url, want, wantErr string
	}{
		{name: "loopback http", url: "http://127.0.0.1:8080/", want: "http://127.0.0.1:8080"},
		{name: "docker host alias", url: "http://host.docker.internal:8080", want: "http://host.docker.internal:8080"},
		{name: "single label service", url: "http://qgate:8080", want: "http://qgate:8080"},
		{name: "remote https", url: "https://qgate.example.com", want: "https://qgate.example.com"},
		{name: "remote http rejected", url: "http://qgate.example.com", wantErr: "https"},
		{name: "remote ip http rejected", url: "http://10.0.0.5:8080", wantErr: "https"},
		{name: "hostless", url: "http://:8080", wantErr: "host"},
		{name: "bad scheme", url: "ftp://qgate", wantErr: "host"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := FromEnv(envFrom(withEnv(map[string]string{"QW_QGATE_URL": tt.url})), "/home/dev")

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("FromEnv() error = %v, want containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || cfg.QgateURL != tt.want {
				t.Fatalf("QgateURL = %q, err = %v, want %q", cfg.QgateURL, err, tt.want)
			}
		})
	}
}

func TestValidateNamesEveryMissingRequiredSetting(t *testing.T) {
	cfg := Config{}

	err := cfg.Validate()

	for _, name := range []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "QW_ALLOWED_EMAILS", "QW_SESSION_SECRET", "QW_BASE_URL"} {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("Validate() error = %v, want mention of %s", err, name)
		}
	}
}

func TestValidateAcceptsCompleteSettings(t *testing.T) {
	cfg := Config{
		BaseURL:            "http://127.0.0.1:8090",
		GoogleClientID:     "client-id",
		GoogleClientSecret: "client-secret",
		AllowedEmails:      []string{"dev@example.com"},
		SessionSecret:      strings.Repeat("s", minSessionSecretBytes),
	}

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestFromEnvRevocationsFileDefaultsAndOverrides(t *testing.T) {
	defaulted, err := FromEnv(envFrom(requiredEnv()), "/home/dev")
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	overridden, err := FromEnv(envFrom(withEnv(map[string]string{"QW_REVOCATIONS_FILE": "/var/lib/qw/revocations.jsonl"})), "/home/dev")
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}

	wantDefault, _ := filepath.Abs("data/session-revocations.jsonl")
	if defaulted.RevocationsFile != wantDefault {
		t.Errorf("RevocationsFile = %q, want default", defaulted.RevocationsFile)
	}
	if overridden.RevocationsFile != "/var/lib/qw/revocations.jsonl" {
		t.Errorf("RevocationsFile = %q, want override", overridden.RevocationsFile)
	}
}

func TestFromEnvResolvesAuditLogPathToAbsolute(t *testing.T) {
	cfg, err := FromEnv(envFrom(requiredEnv()), "/home/dev")
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}

	if !filepath.IsAbs(cfg.AuditLogPath) || !filepath.IsAbs(cfg.RevocationsFile) {
		t.Errorf("paths not absolute: %q %q", cfg.AuditLogPath, cfg.RevocationsFile)
	}
}
