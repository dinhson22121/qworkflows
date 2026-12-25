package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const (
	DefaultCLITimeout     = 30 * time.Second
	DefaultMaxOutputBytes = 64 * 1024
	emptyMCPConfigContent = `{"mcpServers":{}}`
	pipeGrace             = 2 * time.Second
)

type ClaudeCLIModelConfig struct {
	Bin            string
	Model          string
	Timeout        time.Duration
	MaxOutputBytes int
}

func resolveBin(raw string) (string, error) {
	bin := strings.TrimSpace(raw)
	if bin == "" {
		return "claude", nil
	}
	if strings.ContainsRune(bin, os.PathSeparator) {
		return filepath.Abs(bin)
	}
	return bin, nil
}

type ClaudeCLIModel struct {
	bin            string
	model          string
	timeout        time.Duration
	maxOutputBytes int
}

func NewClaudeCLIModel(cfg ClaudeCLIModelConfig) (*ClaudeCLIModel, error) {
	bin, err := resolveBin(cfg.Bin)
	if err != nil {
		return nil, err
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return nil, errors.New("companion model name is required")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultCLITimeout
	}
	maxOut := cfg.MaxOutputBytes
	if maxOut <= 0 {
		maxOut = DefaultMaxOutputBytes
	}
	return &ClaudeCLIModel{
		bin:            bin,
		model:          model,
		timeout:        timeout,
		maxOutputBytes: maxOut,
	}, nil
}

func (m *ClaudeCLIModel) Complete(ctx context.Context, req application.ModelRequest) (application.ModelResponse, error) {
	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	workDir, mcpPath, cleanup, err := prepareIsolatedDir()
	if err != nil {
		return application.ModelResponse{}, err
	}
	defer cleanup()

	stdinPayload, err := marshalPromptPayload(req)
	if err != nil {
		return application.ModelResponse{}, err
	}
	cmd := exec.CommandContext(runCtx, m.bin, m.buildArgs(mcpPath, req.SystemPrompt)...)
	cmd.Dir = workDir
	cmd.Env = childEnv(os.Environ())
	cmd.Stdin = bytes.NewReader(stdinPayload)

	out, runErr := runInGroup(cmd, m.maxOutputBytes)
	if runCtx.Err() != nil {
		return application.ModelResponse{}, runCtx.Err()
	}
	resp, parseErr := parseCLIOutput(out, time.Since(start))
	if runErr != nil {
		return application.ModelResponse{Usage: resp.Usage}, runErr
	}
	return resp, parseErr
}

func (m *ClaudeCLIModel) buildArgs(mcpPath, systemPrompt string) []string {
	return []string{
		"-p",
		"--output-format", "json",
		"--model", m.model,
		"--safe-mode",
		"--tools", "",
		"--strict-mcp-config",
		"--mcp-config", mcpPath,
		"--setting-sources", "",
		"--no-session-persistence",
		"--system-prompt", systemPrompt,
	}
}

var childEnvNames = []string{
	"PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "TMPDIR", "TZ",
	"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "ALL_PROXY",
	"https_proxy", "http_proxy", "no_proxy", "all_proxy",
	"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "SSL_CERT_DIR",
	"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN",
}

func childEnv(env []string) []string {
	kept := []string{}
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if slices.Contains(childEnvNames, name) || strings.HasPrefix(name, "LC_") {
			kept = append(kept, entry)
		}
	}
	return kept
}

func prepareIsolatedDir() (string, string, func(), error) {
	base, err := os.MkdirTemp("", "qw-companion-*")
	if err != nil {
		return "", "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(base) }
	workDir := filepath.Join(base, "work")
	if err := os.Mkdir(workDir, 0o700); err != nil {
		cleanup()
		return "", "", nil, err
	}
	mcpPath := filepath.Join(base, "mcp-empty.json")
	if err := os.WriteFile(mcpPath, []byte(emptyMCPConfigContent), 0o600); err != nil {
		cleanup()
		return "", "", nil, err
	}
	return workDir, mcpPath, cleanup, nil
}

type payloadTurn struct {
	Role    domain.Role `json:"role"`
	Tool    string      `json:"tool,omitempty"`
	Content string      `json:"content"`
}

func marshalPromptPayload(req application.ModelRequest) ([]byte, error) {
	turns := make([]payloadTurn, 0, len(req.Messages))
	for _, turn := range req.Messages {
		turns = append(turns, payloadTurn{Role: turn.Role, Tool: turn.ToolName, Content: turn.Content})
	}
	return json.Marshal(struct {
		Meter    string        `json:"meter"`
		Messages []payloadTurn `json:"messages"`
	}{Meter: req.Meter, Messages: turns})
}

type cappedBuffer struct {
	data  bytes.Buffer
	limit int
	over  bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if c.data.Len()+len(p) > c.limit {
		c.over = true
		return len(p), nil
	}
	return c.data.Write(p)
}

func runInGroup(cmd *exec.Cmd, limit int) ([]byte, error) {
	out := &cappedBuffer{limit: limit}
	cmd.Stdout = out
	cmd.WaitDelay = pipeGrace
	ownGroup(cmd)
	err := cmd.Run()
	endGroup(cmd)
	if out.over {
		return nil, fmt.Errorf("companion model output exceeded %d bytes", limit)
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if err != nil {
		return out.data.Bytes(), fmt.Errorf("companion cli failed: %w", err)
	}
	return out.data.Bytes(), nil
}

type cliEnvelope struct {
	Result       string   `json:"result"`
	IsError      bool     `json:"is_error"`
	TotalCostUSD float64  `json:"total_cost_usd"`
	Usage        cliUsage `json:"usage"`
}

type cliUsage struct {
	InputTokens         int64 `json:"input_tokens"`
	OutputTokens        int64 `json:"output_tokens"`
	CacheReadTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
}

func parseCLIOutput(raw []byte, elapsed time.Duration) (application.ModelResponse, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return application.ModelResponse{}, errors.New("empty response from companion cli")
	}
	var env cliEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return application.ModelResponse{}, fmt.Errorf("invalid json from companion cli: %w", err)
	}
	resp := application.ModelResponse{Usage: domain.Usage{
		ContextTokens:       env.Usage.InputTokens + env.Usage.CacheCreationTokens + env.Usage.CacheReadTokens,
		InputTokens:         env.Usage.InputTokens,
		OutputTokens:        env.Usage.OutputTokens,
		CachedTokens:        env.Usage.CacheReadTokens,
		CacheCreationTokens: env.Usage.CacheCreationTokens,
		CostUSD:             env.TotalCostUSD,
		Elapsed:             elapsed,
	}}
	if env.IsError {
		return resp, errors.New("companion cli reported an error")
	}
	if call, ok := toolCallIn(env.Result); ok {
		resp.ToolCalls = []application.ToolCall{call}
		return resp, nil
	}
	resp.Text = env.Result
	return resp, nil
}

func toolCallIn(result string) (application.ToolCall, bool) {
	text := strings.TrimSpace(result)
	if fenced, ok := strings.CutPrefix(text, "```"); ok {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(fenced, "json"), "```"))
	}
	var call struct {
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if !strings.HasPrefix(text, "{") || json.Unmarshal([]byte(text), &call) != nil || call.Tool == "" {
		return application.ToolCall{}, false
	}
	return application.ToolCall{ID: "call", Name: call.Tool, Arguments: call.Arguments}, true
}
