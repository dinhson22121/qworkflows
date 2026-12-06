package api

import (
	"net/http"
	"regexp"
)

const agentIDPattern = `^[A-Za-z0-9._-]{1,128}$`

var agentIDRegexp = regexp.MustCompile(agentIDPattern)

func agentIDFrom(r *http.Request) (string, bool) {
	id := r.PathValue("id")
	return id, isValidAgentID(id)
}

func isValidAgentID(id string) bool {
	return agentIDRegexp.MatchString(id)
}
