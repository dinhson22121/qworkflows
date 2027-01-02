package web

import (
	"net/http"
	"strings"
)

var forwardedExactHeaders = []string{"forwarded", "via", "x-real-ip"}

var forwardedPrefixes = []string{"x-forwarded-", "cf-", "cdn-", "tailscale-"}

func RefuseForwarded(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name := range r.Header {
			if IsForwardingHeader(name) {
				http.Error(w, "forwarded requests are refused", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func IsForwardingHeader(name string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(name, "_", "-"))
	for _, exact := range forwardedExactHeaders {
		if normalized == exact {
			return true
		}
	}
	for _, prefix := range forwardedPrefixes {
		if strings.HasPrefix(normalized, prefix) {
			return true
		}
	}
	return false
}
