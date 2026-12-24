package web

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

const (
	healthPath       = "/health"
	apiPathPrefix    = "/api/"
	eventStreamType  = "text/event-stream"
	localhostName    = "localhost"
	httpDefaultPort  = "80"
	httpsDefaultPort = "443"
)

type loopbackAddress struct {
	origin   string
	hostname string
	port     string
}

func CanonicalHost(baseURL string, next http.Handler) http.Handler {
	configured, ok := parseLoopbackBase(baseURL)
	if !ok {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if target, ok := configured.redirectTarget(r); ok {
			http.Redirect(w, r, target, http.StatusTemporaryRedirect)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func parseLoopbackBase(raw string) (loopbackAddress, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return loopbackAddress{}, false
	}
	hostname := strings.ToLower(u.Hostname())
	origin, ok := OriginOf(raw)
	if !ok || !isLoopbackHost(hostname) {
		return loopbackAddress{}, false
	}
	return loopbackAddress{origin: origin, hostname: hostname, port: effectivePort(u.Port(), u.Scheme)}, true
}

func (c loopbackAddress) redirectTarget(r *http.Request) (string, bool) {
	if !isRedirectable(r) {
		return "", false
	}
	hostname, port, ok := splitRequestHost(r.Host, requestScheme(r))
	if !ok || !isLoopbackHost(hostname) || hostname == c.hostname || port != c.port {
		return "", false
	}
	target := c.origin + r.URL.EscapedPath()
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	return target, true
}

func isRedirectable(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if r.URL.Path == healthPath || strings.HasPrefix(r.URL.Path, apiPathPrefix) {
		return false
	}
	return !strings.Contains(r.Header.Get("Accept"), eventStreamType)
}

func splitRequestHost(hostport, scheme string) (string, string, bool) {
	hostname, port, err := net.SplitHostPort(hostport)
	if err != nil {
		hostname = strings.TrimSuffix(strings.TrimPrefix(hostport, "["), "]")
		port = ""
	}
	hostname = strings.ToLower(hostname)
	if hostname == "" {
		return "", "", false
	}
	return hostname, effectivePort(port, scheme), true
}

func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

func effectivePort(port, scheme string) string {
	if port != "" {
		return port
	}
	if scheme == "https" {
		return httpsDefaultPort
	}
	return httpDefaultPort
}

func isLoopbackHost(hostname string) bool {
	if hostname == localhostName {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}
