package domain

import (
	"regexp"
	"strings"
)

const ticketKeyPattern = `(?i)(?:^|/)([a-z]{2,10}-\d+)(?:[^a-z0-9]|$)`

var ticketKeyRegexp = regexp.MustCompile(ticketKeyPattern)

func TicketKey(branch string) string {
	match := ticketKeyRegexp.FindStringSubmatch(branch)
	if match == nil {
		return ""
	}
	return strings.ToUpper(match[1])
}
