package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvReturnsEmptyMapWhenFileIsMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")

	values, err := loadTestEnv(path)

	if err != nil {
		t.Fatalf("loadTestEnv() error = %v", err)
	}
	if values == nil || len(values) != 0 {
		t.Errorf("loadTestEnv() = %v, want empty non-nil map", values)
	}
}

func TestLoadDotEnvReturnsErrorWhenPathCannotBeOpened(t *testing.T) {
	path := "invalid\x00name.env"

	values, err := loadTestEnv(path)

	if err == nil {
		t.Fatalf("loadTestEnv() = %v, want error", values)
	}
	if values != nil {
		t.Errorf("loadTestEnv() values = %v, want nil on error", values)
	}
}

func TestLoadDotEnvParsesSupportedLineFormats(t *testing.T) {
	content := `# leading comment
export EXPORTED=from-export

PLAIN=plain-value
DOUBLE="double quoted value"
SINGLE='single quoted'
  SPACED  =  padded
EQUALS_IN_VALUE=a=b
MISMATCHED="open only
LONE_QUOTE="
NO_SEPARATOR_LINE
=missing-key
EMPTY=
`
	path := writeEnvFile(t, content)

	values, err := loadTestEnv(path)

	if err != nil {
		t.Fatalf("loadTestEnv() error = %v", err)
	}
	expected := map[string]string{
		"EXPORTED":        "from-export",
		"PLAIN":           "plain-value",
		"DOUBLE":          "double quoted value",
		"SINGLE":          "single quoted",
		"SPACED":          "padded",
		"EQUALS_IN_VALUE": "a=b",
		"MISMATCHED":      `"open only`,
		"LONE_QUOTE":      `"`,
		"EMPTY":           "",
	}
	if len(values) != len(expected) {
		t.Fatalf("loadTestEnv() = %v, want %d keys", values, len(expected))
	}
	for key, want := range expected {
		if got, ok := values[key]; !ok || got != want {
			t.Errorf("values[%q] = %q (present=%v), want %q", key, got, ok, want)
		}
	}
}

func TestLoadDotEnvLaterDuplicateKeyWins(t *testing.T) {
	path := writeEnvFile(t, "KEY=first\nKEY=second\n")

	values, err := loadTestEnv(path)

	if err != nil {
		t.Fatalf("loadTestEnv() error = %v", err)
	}
	if values["KEY"] != "second" {
		t.Errorf("values[KEY] = %q, want second", values["KEY"])
	}
}

func TestLookupPrefersEnvironmentOverFile(t *testing.T) {
	fileValues := map[string]string{"QW_ADDR": "file-addr"}
	getenv := envFrom(map[string]string{"QW_ADDR": "env-addr"})

	got := Lookup(fileValues, getenv)("QW_ADDR")

	if got != "env-addr" {
		t.Errorf("Lookup() = %q, want env-addr", got)
	}
}

func TestLookupFallsBackToFileWhenEnvironmentIsBlank(t *testing.T) {
	tests := []struct {
		name   string
		envVal string
		want   string
	}{
		{name: "env unset", envVal: "", want: "file-value"},
		{name: "env whitespace only", envVal: "   ", want: "file-value"},
		{name: "env has value with whitespace", envVal: "  env-value  ", want: "env-value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fileValues := map[string]string{"KEY": "  file-value  "}
			getenv := envFrom(map[string]string{"KEY": tt.envVal})

			got := Lookup(fileValues, getenv)("KEY")

			if got != tt.want {
				t.Errorf("Lookup() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLookupReturnsEmptyWhenKeyIsAbsentEverywhere(t *testing.T) {
	got := Lookup(map[string]string{}, envFrom(map[string]string{}))("MISSING")

	if got != "" {
		t.Errorf("Lookup() = %q, want empty", got)
	}
}

func writeEnvFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	return path
}

func TestParseDotEnvLineStripsInlineCommentsButKeepsQuotedHash(t *testing.T) {
	tests := []struct {
		line, wantValue string
	}{
		{"KEY=value # comment", "value"},
		{"KEY=va#lue", "va#lue"},
		{`KEY="va # lue" # comment`, "va # lue"},
		{`KEY='single # quoted'`, "single # quoted"},
		{`KEY="unterminated`, `"unterminated`},
	}
	for _, tt := range tests {
		_, got, ok := parseDotEnvLine(tt.line)

		if !ok || got != tt.wantValue {
			t.Errorf("parseDotEnvLine(%q) = %q, %v; want %q", tt.line, got, ok, tt.wantValue)
		}
	}
}
