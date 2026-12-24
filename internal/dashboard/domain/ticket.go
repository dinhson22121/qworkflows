package domain

import (
	"regexp"
	"strings"
)

const (
	ticketKeyPattern    = `(?i)(?:^|/)([a-z]{2,10}-\d+)(?:[^a-z0-9]|$)`
	ticketPrefixPattern = `^(?:\[([A-Z]{2,10}-\d+)\]|([A-Z]{2,10}-\d+))(?:[^A-Za-z0-9]|$)`
)

var (
	ticketKeyRegexp    = regexp.MustCompile(ticketKeyPattern)
	ticketPrefixRegexp = regexp.MustCompile(ticketPrefixPattern)
)

func TicketKey(branch string) string {
	match := ticketKeyRegexp.FindStringSubmatch(branch)
	if match == nil {
		return ""
	}
	return strings.ToUpper(match[1])
}

func TicketKeyFromPrefix(text string) string {
	trimmed := strings.TrimSpace(text)
	match := ticketPrefixRegexp.FindStringSubmatch(trimmed)
	if match == nil {
		return ""
	}
	if match[1] != "" {
		return match[1]
	}
	return match[2]
}

func StripTicketPrefix(text, ticket string) string {
	trimmed := strings.TrimSpace(text)
	if ticket == "" || trimmed == "" {
		return trimmed
	}
	for _, prefix := range []string{"[" + ticket + "]", ticket} {
		if !hasASCIIPrefixFold(trimmed, prefix) {
			continue
		}
		rest := trimmed[len(prefix):]
		if rest != "" && isAlphaNum(rest[0]) {
			continue
		}
		return strings.TrimLeft(rest, " \t:-–—/")
	}
	return trimmed
}

func hasASCIIPrefixFold(text, prefix string) bool {
	if len(text) < len(prefix) {
		return false
	}
	for i := range len(prefix) {
		if asciiUpper(text[i]) != prefix[i] {
			return false
		}
	}
	return true
}

func asciiUpper(b byte) byte {
	if b >= 'a' && b <= 'z' {
		return b - ('a' - 'A')
	}
	return b
}

func isAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}
