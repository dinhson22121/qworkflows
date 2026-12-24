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
	upper := strings.ToUpper(trimmed)
	for _, prefix := range []string{"[" + ticket + "]", ticket} {
		if !strings.HasPrefix(upper, prefix) {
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

func isAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}
