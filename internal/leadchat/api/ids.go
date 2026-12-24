package api

import (
	"net/http"
	"regexp"
	"strconv"
)

const (
	leadIDPattern    = `^[A-Za-z0-9]{1,64}$`
	requestIDPattern = `^[A-Za-z0-9_-]{1,64}$`

	pathParamID        = "id"
	pathParamRequestID = "requestId"
)

var (
	leadIDRegexp    = regexp.MustCompile(leadIDPattern)
	requestIDRegexp = regexp.MustCompile(requestIDPattern)
)

func validLeadID(id string) bool {
	return leadIDRegexp.MatchString(id)
}

func validRequestID(id string) bool {
	return requestIDRegexp.MatchString(id)
}

func leadIDFrom(r *http.Request) (string, bool) {
	id := r.PathValue(pathParamID)
	return id, validLeadID(id)
}

func requestIDFrom(r *http.Request) (string, bool) {
	id := r.PathValue(pathParamRequestID)
	return id, validRequestID(id)
}

func parseSeq(raw string) int64 {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
