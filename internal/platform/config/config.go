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

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	defaultAddr            = "127.0.0.1:8090"
	defaultRevocationsFile = "data/session-revocations.jsonl"
	DefaultHistoryDays     = 30
	minHistoryDays         = 1
	maxHistoryDays         = 365
	priceRateCount         = 3
	minSessionSecretBytes  = 32
)

type Config struct {
	Addr               string
	BaseURL            string
	HomeDir            string
	TranscriptsDir     string
	SandboxesDir       string
	AgyDir             string
	PriceOverrides     map[string]TokenPrice
	AllowedEmails      []string
	GoogleClientID     string
	GoogleClientSecret string
	SessionSecret      string
	RevocationsFile    string
	LeadProjects       []string
	ClaudeBin          string
	AuditLogPath       string
	LimitsFile         string
	SnapshotFile       string
	BudgetFile         string
	HistoryDays        int
	TmuxMode           TmuxMode
	Remote             RemoteSettings
}

type TmuxMode string

const (
	TmuxOff   TmuxMode = "off"
	TmuxView  TmuxMode = "view"
	TmuxWrite TmuxMode = "write"
)

type TokenPrice struct {
	Input     float64
	Output    float64
	CacheRead float64
}

func FromEnv(getenv func(string) string, homeDir string) (Config, error) {
	cfg := Config{
		Addr:               valueOr(getenv("QW_ADDR"), defaultAddr),
		HomeDir:            homeDir,
		TranscriptsDir:     valueOr(getenv("QW_TRANSCRIPTS_DIR"), filepath.Join(homeDir, ".claude", "projects")),
		SandboxesDir:       valueOr(getenv("QW_SANDBOXES_DIR"), filepath.Join(homeDir, ".qworkflows", "sandboxes")),
		AgyDir:             valueOr(getenv("QW_AGY_DIR"), filepath.Join(homeDir, ".gemini", "antigravity-cli")),
		GoogleClientID:     getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: getenv("GOOGLE_CLIENT_SECRET"),
		AllowedEmails:      splitLower(getenv("QW_ALLOWED_EMAILS")),
		SessionSecret:      getenv("QW_SESSION_SECRET"),
		RevocationsFile:    valueOr(getenv("QW_REVOCATIONS_FILE"), defaultRevocationsFile),
		LeadProjects:       splitList(getenv("QW_LEAD_PROJECTS")),
		ClaudeBin:          valueOr(getenv("QW_CLAUDE_BIN"), "claude"),
		AuditLogPath:       valueOr(getenv("QW_AUDIT_LOG"), filepath.Join("data", "leadchat-audit.jsonl")),
		LimitsFile:         LimitsFile(getenv, homeDir),
		SnapshotFile:       SnapshotFile(getenv, homeDir),
		BudgetFile:         valueOr(getenv("QW_BUDGET_FILE"), filepath.Join(homeDir, ".qworkflows", "budget.json")),
	}
	prices, err := ParsePrices(getenv("QW_PRICES"))
	if err != nil {
		return Config{}, err
	}
	cfg.PriceOverrides = prices
	historyDays, err := ParseHistoryDays(getenv("QW_HISTORY_DAYS"))
	if err != nil {
		return Config{}, err
	}
	cfg.HistoryDays = historyDays
	cfg.TmuxMode, err = ParseTmuxMode(getenv("QW_TMUX"))
	if err != nil {
		return Config{}, err
	}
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
	cfg.Remote, err = parseRemote(getenv, homeDir, cfg)
	if err != nil {
		return Config{}, err
	}
	if cfg.TmuxMode == TmuxWrite && !cfg.servesThisMachineOnly() {
		return Config{}, errExposedTmux
	}
	return cfg, cfg.Validate()
}

func LimitsFile(getenv func(string) string, homeDir string) string {
	return valueOr(getenv("QW_LIMITS_FILE"), filepath.Join(homeDir, ".qworkflows", "limits.json"))
}

func SnapshotFile(getenv func(string) string, homeDir string) string {
	return valueOr(getenv("QW_SNAPSHOT_FILE"), filepath.Join(homeDir, ".qworkflows", "agents-snapshot.json"))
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

func ParsePrices(raw string) (map[string]TokenPrice, error) {
	prices := map[string]TokenPrice{}
	for _, pair := range splitList(raw) {
		model, value, ok := strings.Cut(pair, "=")
		model = strings.ToLower(strings.TrimSpace(model))
		price, err := parseTokenPrice(value)
		if !ok || model == "" || err != nil {
			return nil, fmt.Errorf("invalid QW_PRICES entry %q: want model=input/output/cacheRead", pair)
		}
		prices[model] = price
	}
	return prices, nil
}

func parseTokenPrice(raw string) (TokenPrice, error) {
	parts := strings.Split(raw, "/")
	if len(parts) != priceRateCount {
		return TokenPrice{}, errInvalidPrice
	}
	var rates [priceRateCount]float64
	for i, part := range parts {
		rate, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || rate < 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
			return TokenPrice{}, errInvalidPrice
		}
		rates[i] = rate
	}
	return TokenPrice{Input: rates[0], Output: rates[1], CacheRead: rates[2]}, nil
}

func ParseTmuxMode(raw string) (TmuxMode, error) {
	switch mode := TmuxMode(strings.TrimSpace(raw)); mode {
	case "":
		return TmuxView, nil
	case TmuxOff, TmuxView, TmuxWrite:
		return mode, nil
	default:
		return "", errInvalidTmuxMode
	}
}

func ParseHistoryDays(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultHistoryDays, nil
	}
	days, err := strconv.Atoi(trimmed)
	if err != nil || days < minHistoryDays || days > maxHistoryDays {
		return 0, fmt.Errorf("QW_HISTORY_DAYS must be an integer between %d and %d", minHistoryDays, maxHistoryDays)
	}
	return days, nil
}

var (
	errInvalidPrice     = errors.New("invalid token price")
	errInvalidBaseURL   = errors.New("QW_BASE_URL must be an absolute http or https URL with a host and without path")
	errInsecureBaseURL  = errors.New("QW_BASE_URL must use https unless the host is loopback (localhost, 127.0.0.1, ::1)")
	errWildcardBind     = errors.New("QW_ADDR binds all interfaces: set QW_BASE_URL explicitly")
	errInvalidListenAdr = errors.New("QW_ADDR must be host:port")
	errExposedTmux      = errors.New("QW_TMUX=write needs loopback addresses in QW_ADDR and QW_BASE_URL (localhost, 127.0.0.1, ::1)")
	errInvalidTmuxMode  = errors.New("QW_TMUX must be off, view or write")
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

func (c Config) servesThisMachineOnly() bool {
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil || !isLoopbackHost(host) {
		return false
	}
	base, err := url.Parse(c.BaseURL)
	return err == nil && isLoopbackHost(base.Hostname())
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
	return u.Scheme + "://" + web.WithoutDefaultPort(u.Scheme, strings.ToLower(u.Host)), nil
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

func (c Config) BaseIsLoopback() bool {
	return isLoopbackBase(c.BaseURL)
}
