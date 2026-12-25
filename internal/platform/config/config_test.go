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
	if cfg.LimitsFile != "/home/dev/.qworkflows/limits.json" {
		t.Errorf("LimitsFile = %q, want default under home", cfg.LimitsFile)
	}
	if cfg.SandboxesDir != "/home/dev/.qworkflows/sandboxes" {
		t.Errorf("SandboxesDir = %q, want default under home", cfg.SandboxesDir)
	}
	if cfg.ClaudeBin != "claude" {
		t.Errorf("ClaudeBin = %q, want claude", cfg.ClaudeBin)
	}
	if cfg.HistoryDays != DefaultHistoryDays {
		t.Errorf("HistoryDays = %d, want %d", cfg.HistoryDays, DefaultHistoryDays)
	}
	if len(cfg.PriceOverrides) != 0 {
		t.Errorf("PriceOverrides = %v, want none by default", cfg.PriceOverrides)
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
		"QW_TRANSCRIPTS_DIR": "/data/transcripts",
		"QW_CLAUDE_BIN":      "/usr/local/bin/claude",
		"QW_LEAD_PROJECTS":   "ALPHA, beta ,,",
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
	if cfg.TranscriptsDir != "/data/transcripts" {
		t.Errorf("TranscriptsDir = %q", cfg.TranscriptsDir)
	}
	if cfg.ClaudeBin != "/usr/local/bin/claude" {
		t.Errorf("ClaudeBin = %q", cfg.ClaudeBin)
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

func TestParsePricesReadsRatesPerModel(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    map[string]TokenPrice
		wantErr bool
	}{
		{name: "empty input yields empty map", raw: "", want: map[string]TokenPrice{}},
		{name: "models are lowercased and rates parsed", raw: "Claude-Opus-5-5=4/20/0.2, my-model = 1 / 2 / 0.5", want: map[string]TokenPrice{"claude-opus-5-5": {Input: 4, Output: 20, CacheRead: 0.2}, "my-model": {Input: 1, Output: 2, CacheRead: 0.5}}},
		{name: "zero price is allowed", raw: "haiku=0/0/0", want: map[string]TokenPrice{"haiku": {}}},
		{name: "entry without equals", raw: "opus", wantErr: true},
		{name: "non numeric value", raw: "opus=cheap/1/1", wantErr: true},
		{name: "negative value", raw: "opus=-1/1/1", wantErr: true},
		{name: "flat price is rejected", raw: "opus=38", wantErr: true},
		{name: "missing model", raw: "=1/1/1", wantErr: true},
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
			for model, price := range tt.want {
				if got[model] != price {
					t.Errorf("price[%q] = %v, want %v", model, got[model], price)
				}
			}
		})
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
	for _, raw := range []string{"opus=NaN/1/1", "opus=1/Inf/1", "opus=1/1/-Inf"} {
		if _, err := ParsePrices(raw); err == nil {
			t.Errorf("ParsePrices(%q) error = nil, want error", raw)
		}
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

func TestParseHistoryDaysValidatesRange(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    int
		wantErr bool
	}{
		{name: "empty defaults to 30", raw: "", want: 30},
		{name: "blank defaults to 30", raw: "  ", want: 30},
		{name: "lower bound 1", raw: "1", want: 1},
		{name: "mid range 90", raw: "90", want: 90},
		{name: "upper bound 365", raw: "365", want: 365},
		{name: "zero rejected", raw: "0", wantErr: true},
		{name: "negative rejected", raw: "-5", wantErr: true},
		{name: "above 365 rejected", raw: "366", wantErr: true},
		{name: "non numeric rejected", raw: "abc", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseHistoryDays(tt.raw)
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), "QW_HISTORY_DAYS") {
					t.Errorf("ParseHistoryDays(%q) err = %v, want QW_HISTORY_DAYS error", tt.raw, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Errorf("ParseHistoryDays(%q) = %d, %v; want %d", tt.raw, got, err, tt.want)
			}
		})
	}
}

func TestFromEnvIgnoresARemovedTeamMap(t *testing.T) {
	env := withEnv(map[string]string{"QW_TEAM_MAP": "code-reviewer"})

	if _, err := FromEnv(envFrom(env), t.TempDir()); err != nil {
		t.Fatalf("FromEnv() error = %v, want an old QW_TEAM_MAP to be ignored", err)
	}
}

func TestFromEnvCompanionAgentSettings(t *testing.T) {
	defCfg, err := FromEnv(envFrom(requiredEnv()), "/home/dev")
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	if defCfg.CompanionAgent || defCfg.CompanionModel != "" || defCfg.CompanionDailyTokens != DefaultCompanionDailyTokens {
		t.Fatalf("unexpected companion defaults: agent=%v model=%q tokens=%d", defCfg.CompanionAgent, defCfg.CompanionModel, defCfg.CompanionDailyTokens)
	}

	onMissingModel := withEnv(map[string]string{"QW_COMPANION_AGENT": "true"})
	if _, err := FromEnv(envFrom(onMissingModel), "/home/dev"); err == nil || !strings.Contains(err.Error(), "QW_COMPANION_MODEL") {
		t.Fatalf("expected QW_COMPANION_MODEL error, got %v", err)
	}

	onValid := withEnv(map[string]string{
		"QW_COMPANION_AGENT":        "true",
		"QW_COMPANION_MODEL":        "claude-haiku-4-5",
		"QW_COMPANION_DAILY_TOKENS": "50000",
	})
	cfg, err := FromEnv(envFrom(onValid), "/home/dev")
	if err != nil {
		t.Fatalf("FromEnv() error = %v", err)
	}
	if !cfg.CompanionAgent || cfg.CompanionModel != "claude-haiku-4-5" || cfg.CompanionDailyTokens != 50000 {
		t.Fatalf("unexpected companion overrides: %+v", cfg)
	}

	for _, tc := range []struct {
		key string
		val string
	}{
		{key: "QW_COMPANION_AGENT", val: "maybe"},
		{key: "QW_COMPANION_DAILY_TOKENS", val: "0"},
		{key: "QW_COMPANION_DAILY_TOKENS", val: "-100"},
		{key: "QW_COMPANION_DAILY_TOKENS", val: "lots"},
	} {
		if _, err := FromEnv(envFrom(withEnv(map[string]string{tc.key: tc.val})), "/home/dev"); err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Fatalf("expected %s error for %q, got %v", tc.key, tc.val, err)
		}
	}
}

func TestCompanionVRMSettingIsTrimmedAndEmptyByDefault(t *testing.T) {
	def, err := FromEnv(envFrom(withEnv(map[string]string{})), "/home/dev")
	if err != nil || def.CompanionVRM != "" {
		t.Fatalf("default = %q, %v", def.CompanionVRM, err)
	}

	set, err := FromEnv(envFrom(withEnv(map[string]string{"QW_COMPANION_VRM": " /models/own.vrm "})), "/home/dev")

	if err != nil || set.CompanionVRM != "/models/own.vrm" {
		t.Fatalf("set = %q, %v", set.CompanionVRM, err)
	}
}
