package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultAddr            = "127.0.0.1:8090"
	defaultQgateURL        = "http://127.0.0.1:8080"
	defaultTeamMap         = "code-reviewer=qa,security-reviewer=qa,tdd-guide=qa,general-purpose=dev,*build-resolver=dev,Plan=ba,planner=ba,ui-designer=design,Explore=research,web-fetch=research"
	defaultPrices          = "opus=38,sonnet=15,haiku=8"
	defaultRevocationsFile = "data/session-revocations.jsonl"
	teamOther              = "other"
	minSessionSecretBytes  = 32
)

type Config struct {
	Addr               string
	BaseURL            string
	TranscriptsDir     string
	QgateURL           string
	QgateToken         string
	QgateCookie        string
	TeamRules          []TeamRule
	PricePerMillion    map[string]float64
	AllowedEmails      []string
	GoogleClientID     string
	GoogleClientSecret string
	SessionSecret      string
	RevocationsFile    string
	LeadProjects       []string
	ClaudeBin          string
	AuditLogPath       string
}

type TeamRule struct {
	Pattern string
	Team    string
}

func FromEnv(getenv func(string) string, homeDir string) (Config, error) {
	cfg := Config{
		Addr:               valueOr(getenv("QW_ADDR"), defaultAddr),
		TranscriptsDir:     valueOr(getenv("QW_TRANSCRIPTS_DIR"), filepath.Join(homeDir, ".claude", "projects")),
		QgateToken:         getenv("QW_QGATE_TOKEN"),
		QgateCookie:        getenv("QW_QGATE_COOKIE"),
		GoogleClientID:     getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: getenv("GOOGLE_CLIENT_SECRET"),
		AllowedEmails:      splitLower(getenv("QW_ALLOWED_EMAILS")),
		SessionSecret:      getenv("QW_SESSION_SECRET"),
		RevocationsFile:    valueOr(getenv("QW_REVOCATIONS_FILE"), defaultRevocationsFile),
		LeadProjects:       splitList(getenv("QW_LEAD_PROJECTS")),
		ClaudeBin:          valueOr(getenv("QW_CLAUDE_BIN"), "claude"),
		AuditLogPath:       valueOr(getenv("QW_AUDIT_LOG"), filepath.Join("data", "leadchat-audit.jsonl")),
	}
	qgateURL, err := normalizeQgateURL(valueOr(getenv("QW_QGATE_URL"), defaultQgateURL))
	if err != nil {
		return Config{}, err
	}
	cfg.QgateURL = qgateURL
	rules, err := ParseTeamRules(valueOr(getenv("QW_TEAM_MAP"), defaultTeamMap))
	if err != nil {
		return Config{}, err
	}
	cfg.TeamRules = rules
	prices, err := ParsePrices(valueOr(getenv("QW_PRICES"), defaultPrices))
	if err != nil {
		return Config{}, err
	}
	cfg.PricePerMillion = prices
	cfg.RevocationsFile, err = filepath.Abs(cfg.RevocationsFile)
	if err != nil {
		return Config{}, fmt.Errorf("resolve QW_REVOCATIONS_FILE: %w", err)
	}
	cfg.AuditLogPath, err = filepath.Abs(cfg.AuditLogPath)
	if err != nil {
		return Config{}, fmt.Errorf("resolve QW_AUDIT_LOG: %w", err)
	}
	rawBaseURL := getenv("QW_BASE_URL")
	if rawBaseURL == "" {
		rawBaseURL, err = deriveBaseURL(cfg.Addr)
		if err != nil {
			return Config{}, err
		}
	}
	baseURL, err := normalizeBaseURL(rawBaseURL)
	if err != nil {
		return Config{}, err
	}
	cfg.BaseURL = baseURL
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	var missing []string
	if c.GoogleClientID == "" {
		missing = append(missing, "GOOGLE_CLIENT_ID")
	}
	if c.GoogleClientSecret == "" {
		missing = append(missing, "GOOGLE_CLIENT_SECRET")
	}
	if len(c.AllowedEmails) == 0 {
		missing = append(missing, "QW_ALLOWED_EMAILS")
	}
	if c.BaseURL == "" {
		missing = append(missing, "QW_BASE_URL")
	}
	if c.SessionSecret == "" {
		missing = append(missing, "QW_SESSION_SECRET")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required config: %s", strings.Join(missing, ", "))
	}
	if len(c.SessionSecret) < minSessionSecretBytes {
		return fmt.Errorf("QW_SESSION_SECRET must be at least %d bytes (generate with: openssl rand -hex 32)", minSessionSecretBytes)
	}
	return nil
}

func (c Config) GoogleRedirectURL() string {
	return c.BaseURL + "/auth/google/callback"
}

func (c Config) SecureCookies() bool {
	return strings.HasPrefix(c.BaseURL, "https://")
}

func (c Config) IsEmailAllowed(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	for _, allowed := range c.AllowedEmails {
		if allowed == email {
			return true
		}
	}
	return false
}

func ParseTeamRules(raw string) ([]TeamRule, error) {
	var rules []TeamRule
	for _, pair := range splitList(raw) {
		pattern, team, ok := strings.Cut(pair, "=")
		pattern, team = strings.TrimSpace(pattern), strings.TrimSpace(team)
		if !ok || pattern == "" || team == "" {
			return nil, fmt.Errorf("invalid QW_TEAM_MAP entry %q", pair)
		}
		rules = append(rules, TeamRule{Pattern: pattern, Team: team})
	}
	return rules, nil
}

func ParsePrices(raw string) (map[string]float64, error) {
	prices := map[string]float64{}
	for _, pair := range splitList(raw) {
		family, value, ok := strings.Cut(pair, "=")
		price, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if !ok || err != nil || price < 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			return nil, fmt.Errorf("invalid QW_PRICES entry %q", pair)
		}
		prices[strings.ToLower(strings.TrimSpace(family))] = price
	}
	return prices, nil
}

func DefaultTeam() string { return teamOther }

var (
	errInvalidBaseURL   = errors.New("QW_BASE_URL must be an absolute http or https URL with a host and without path")
	errInsecureBaseURL  = errors.New("QW_BASE_URL must use https unless the host is loopback (localhost, 127.0.0.1, ::1)")
	errInvalidQgateURL  = errors.New("QW_QGATE_URL must be an absolute http or https URL with a host")
	errInsecureQgateURL = errors.New("QW_QGATE_URL must use https unless the host is loopback, host.docker.internal or a single-label docker service name")
	errWildcardBind     = errors.New("QW_ADDR binds all interfaces: set QW_BASE_URL explicitly")
	errInvalidListenAdr = errors.New("QW_ADDR must be host:port")
)

func deriveBaseURL(addr string) (string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", errInvalidListenAdr
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		return "", errWildcardBind
	}
	return "http://" + net.JoinHostPort(host, port), nil
}

const dockerHostAlias = "host.docker.internal"

func isTrustedPlainHTTPHost(host string) bool {
	return isLoopbackHost(host) || strings.EqualFold(host, dockerHostAlias) || (net.ParseIP(host) == nil && !strings.Contains(host, "."))
}

func normalizeQgateURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", errInvalidQgateURL
	}
	if u.Scheme == "http" && !isTrustedPlainHTTPHost(u.Hostname()) {
		return "", errInsecureQgateURL
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func normalizeBaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || (u.Path != "" && u.Path != "/") || u.User != nil {
		return "", errInvalidBaseURL
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return "", errInsecureBaseURL
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func splitLower(raw string) []string {
	parts := splitList(raw)
	for i, p := range parts {
		parts[i] = strings.ToLower(p)
	}
	return parts
}

func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return strings.TrimSpace(v)
}
