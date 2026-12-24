package config

import (
	"strconv"
	"testing"
)

func TestParseDotEnvLineReadsDoubleQuotedEscapes(t *testing.T) {
	tests := map[string]string{
		`KEY="a\"b"`:        `a"b`,
		`KEY="a\\b"`:        `a\b`,
		`KEY="tab\there"`:   "tab\there",
		`KEY="x" # comment`: "x",
		`KEY="C:\dir\file"`: `C:\dir\file`,
		`KEY="unterminated`: `"unterminated`,
	}
	for line, want := range tests {
		_, got, ok := parseDotEnvLine(line)
		if !ok || got != want {
			t.Errorf("parseDotEnvLine(%s) = %q, %v; want %q", line, got, ok, want)
		}
	}
}

func TestParseDotEnvLineKeepsSingleQuotedAndUnquotedValuesLiteral(t *testing.T) {
	tests := map[string]string{
		`KEY='a\"b'`:       `a\"b`,
		`KEY=abc#def`:      "abc#def",
		`KEY=abc #comment`: "abc",
	}
	for line, want := range tests {
		_, got, ok := parseDotEnvLine(line)
		if !ok || got != want {
			t.Errorf("parseDotEnvLine(%s) = %q, %v; want %q", line, got, ok, want)
		}
	}
}

func TestInitWrittenPathReadsBackIdentically(t *testing.T) {
	path := "/home/u/My \"Data\"\\session\tfile.jsonl"
	line := "QW_REVOCATIONS_FILE=" + strconv.Quote(path)

	_, got, ok := parseDotEnvLine(line)

	if !ok || got != path {
		t.Fatalf("read back %q, %v; want %q", got, ok, path)
	}
}
