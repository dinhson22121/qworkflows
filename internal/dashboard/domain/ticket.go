package domain

import (
	"regexp"
	"strings"
)

const ticketKeyPattern = `(?i)[a-z][a-z0-9]+-\d+`

var ticketKeyRegexp = regexp.MustCompile(ticketKeyPattern)

func TicketKey(branch string) string {
	return strings.ToUpper(ticketKeyRegexp.FindString(branch))
}
