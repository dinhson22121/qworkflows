package infrastructure

import (
	"slices"
	"strings"
)

var (
	allowedNames = []string{
		"PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "TERM", "TMPDIR", "TZ",
		"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "ALL_PROXY",
		"https_proxy", "http_proxy", "no_proxy", "all_proxy",
		"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "SSL_CERT_DIR",
	}
	allowedPrefixes = []string{"LC_", "ANTHROPIC_", "CLAUDE_"}
)

func allowlistEnv(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		if isAllowedEntry(entry) {
			kept = append(kept, entry)
		}
	}
	return kept
}

func isAllowedEntry(entry string) bool {
	name, _, found := strings.Cut(entry, "=")
	if !found {
		return false
	}
	return slices.Contains(allowedNames, name) || hasAnyPrefix(name, allowedPrefixes)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}
