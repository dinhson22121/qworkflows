package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const (
	DefaultCLITimeout      = 30 * time.Second
	DefaultMaxOutputBytes  = 64 * 1024
	emptyMCPConfigContent  = `{"mcpServers":{}}`
)

type ClaudeCLIModelConfig struct {
	Bin            string
	Model          string
	Timeout        time.Duration
	MaxOutputBytes int
}

type ClaudeCLIModel struct {
	bin            string
	model          string
	timeout        time.Duration
	maxOutputBytes int
}

func NewClaudeCLIModel(cfg ClaudeCLIModelConfig) (*ClaudeCLIModel, error) {
	bin := strings.TrimSpace(cfg.Bin)
	if bin == "" {
		bin = "claude"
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
	args := m.buildArgs(mcpPath, req.SystemPrompt)
	cmd := exec.CommandContext(runCtx, m.bin, args...)
	cmd.Dir = workDir
	cmd.Stdin = bytes.NewReader(stdinPayload)

	outBytes, err := runWithOutputCap(cmd, m.maxOutputBytes)
	if err != nil {
		if runCtx.Err() != nil {
			return application.ModelResponse{}, runCtx.Err()
		}
		return application.ModelResponse{}, err
	}
	return parseCLIOutput(outBytes, time.Since(start))
}

func (m *ClaudeCLIModel) buildArgs(mcpPath, systemPrompt string) []string {
	return []string{
		"-p",
		"--output-format", "json",
		"--model", m.model,
		"--tools", "",
		"--strict-mcp-config",
		"--mcp-config", mcpPath,
		"--setting-sources", "",
		"--no-session-persistence",
		"--system-prompt", systemPrompt,
	}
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

func marshalPromptPayload(req application.ModelRequest) ([]byte, error) {
	payload := struct {
		Meter    string                `json:"meter"`
		Tools    []application.ToolDef `json:"tools"`
		Messages []domain.Turn         `json:"messages"`
	}{
		Meter:    req.Meter,
		Tools:    req.Tools,
		Messages: req.Messages,
	}
	return json.Marshal(payload)
}

func runWithOutputCap(cmd *exec.Cmd, limit int) ([]byte, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, int64(limit)+1))
	waitErr := cmd.Wait()
	if readErr != nil {
		return nil, readErr
	}
	if len(data) > limit {
		return nil, fmt.Errorf("companion model output exceeded %d bytes", limit)
	}
	if waitErr != nil {
		return nil, fmt.Errorf("companion cli failed: %w", waitErr)
	}
	return data, nil
}

type cliEnvelope struct {
	Text         string                 `json:"text"`
	Result       string                 `json:"result"`
	ToolCalls    []application.ToolCall `json:"tool_calls"`
	TotalCostUSD float64                `json:"total_cost_usd"`
	Usage        cliUsage               `json:"usage"`
}

type cliUsage struct {
	ContextTokens int64   `json:"context_tokens"`
	InputTokens   int64   `json:"input_tokens"`
	OutputTokens  int64   `json:"output_tokens"`
	CachedTokens  int64   `json:"cache_read_input_tokens"`
	CostUSD       float64 `json:"cost_usd"`
}

type innerPayload struct {
	Text      string                 `json:"text"`
	ToolCalls []application.ToolCall `json:"tool_calls"`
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
	cost := env.TotalCostUSD
	if cost == 0 {
		cost = env.Usage.CostUSD
	}
	resp := application.ModelResponse{
		Text:      env.Text,
		ToolCalls: env.ToolCalls,
		Usage: domain.Usage{
			ContextTokens: env.Usage.ContextTokens,
			InputTokens:   env.Usage.InputTokens,
			OutputTokens:  env.Usage.OutputTokens,
			CachedTokens:  env.Usage.CachedTokens,
			CostUSD:       cost,
			Elapsed:       elapsed,
		},
	}
	if resp.Text == "" && len(resp.ToolCalls) == 0 && strings.TrimSpace(env.Result) != "" {
		applyResultField(&resp, env.Result)
	}
	return resp, nil
}

func applyResultField(resp *application.ModelResponse, result string) {
	var inner innerPayload
	if err := json.Unmarshal([]byte(strings.TrimSpace(result)), &inner); err == nil && (inner.Text != "" || len(inner.ToolCalls) > 0) {
		resp.Text = inner.Text
		resp.ToolCalls = inner.ToolCalls
		return
	}
	resp.Text = result
}
