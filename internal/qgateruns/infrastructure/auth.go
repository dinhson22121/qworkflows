package infrastructure

import (
	"fmt"
	"io"
	"net/http"
)

const (
	redactedValue       = "[redacted]"
	headerAuthorization = "Authorization"
	headerCookie        = "Cookie"
	bearerPrefix        = "Bearer "
)

type Auth struct {
	Token  string
	Cookie string
}

func (a Auth) apply(header http.Header) {
	if a.Token != "" {
		header.Set(headerAuthorization, bearerPrefix+a.Token)
	}
	if a.Cookie != "" {
		header.Set(headerCookie, a.Cookie)
	}
}

func (Auth) String() string {
	return redactedValue
}

func (Auth) GoString() string {
	return redactedValue
}

func (Auth) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, redactedValue)
}
