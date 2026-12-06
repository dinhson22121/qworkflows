package infrastructure

import "strings"

var (
	scrubbedPrefixes = []string{"QW_", "GOOGLE_"}
	keptPrefixes     = []string{"ANTHROPIC_", "CLAUDE_"}
	sensitiveMarkers = []string{"SECRET", "TOKEN"}
)

func scrubEnv(env []string) []string {
	kept := make([]string, 0, len(env))
	for _, entry := range env {
		if !isScrubbed(entry) {
			kept = append(kept, entry)
		}
	}
	return kept
}

func isScrubbed(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	upper := strings.ToUpper(name)
	if hasAnyPrefix(upper, scrubbedPrefixes) {
		return true
	}
	if hasAnyPrefix(upper, keptPrefixes) {
		return false
	}
	return containsAny(upper, sensitiveMarkers)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

func containsAny(s string, markers []string) bool {
	for _, marker := range markers {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}
