package config

import (
	"errors"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultRemoteDirName = "remote"
	defaultHTTPSPort     = "443"
)

var (
	errRemotePair       = errors.New("QW_REMOTE_ADDR and QW_REMOTE_URL must be set together")
	errRemoteNeedsLocal = errors.New("remote access needs a loopback QW_ADDR and a loopback QW_BASE_URL")
	errRemoteAddr       = errors.New("QW_REMOTE_ADDR must be host:port with a numeric port")
	errRemoteURL        = errors.New("QW_REMOTE_URL must be https://<name or IP>[:port] with no path, query, fragment or user, and not loopback")
)

type RemoteSettings struct {
	Addr string
	Host string
	Port string
	URL  string
	Dir  string
}

func (r RemoteSettings) Enabled() bool {
	return r.Addr != ""
}

func (r RemoteSettings) Origin() string {
	return "https://" + r.Authority()
}

func (r RemoteSettings) Authority() string {
	if r.Port == "" {
		return hostLiteral(r.Host)
	}
	return net.JoinHostPort(r.Host, r.Port)
}

func hostLiteral(host string) string {
	if strings.Contains(host, ":") {
		return "[" + host + "]"
	}
	return host
}

func parseRemote(getenv func(string) string, homeDir string, cfg Config) (RemoteSettings, error) {
	addr := strings.TrimSpace(getenv("QW_REMOTE_ADDR"))
	rawURL := strings.TrimSpace(getenv("QW_REMOTE_URL"))
	if addr == "" && rawURL == "" {
		return RemoteSettings{}, nil
	}
	if addr == "" || rawURL == "" {
		return RemoteSettings{}, errRemotePair
	}
	if !isLoopbackListen(cfg.Addr) || !isLoopbackBase(cfg.BaseURL) {
		return RemoteSettings{}, errRemoteNeedsLocal
	}
	if err := validateRemoteAddr(addr); err != nil {
		return RemoteSettings{}, err
	}
	host, port, err := parseRemoteURL(rawURL)
	if err != nil {
		return RemoteSettings{}, err
	}
	dir := valueOr(getenv("QW_REMOTE_DIR"), filepath.Join(homeDir, ".qworkflows", defaultRemoteDirName))
	return RemoteSettings{Addr: addr, Host: host, Port: port, URL: rawURL, Dir: dir}, nil
}

func validateRemoteAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return errRemoteAddr
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return errRemoteAddr
	}
	return nil
}

func parseRemoteURL(raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", "", errRemoteURL
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || isLoopbackHost(host) || !validHostName(host) {
		return "", "", errRemoteURL
	}
	port := u.Port()
	if n, err := strconv.Atoi(port); port != "" && (err != nil || n < 1 || n > 65535) {
		return "", "", errRemoteURL
	}
	if port == defaultHTTPSPort {
		port = ""
	}
	return host, port, nil
}

func validHostName(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return !ip.IsUnspecified() && !ip.IsMulticast()
	}
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func isLoopbackListen(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && isLoopbackHost(host)
}

func isLoopbackBase(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && isLoopbackHost(u.Hostname())
}
