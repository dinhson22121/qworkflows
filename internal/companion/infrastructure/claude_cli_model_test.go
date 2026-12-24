package infrastructure

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

func writeFakeClaude(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-claude.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestClaudeCLIModelRequiresModelName(t *testing.T) {
	if _, err := NewClaudeCLIModel(ClaudeCLIModelConfig{}); err == nil {
		t.Fatalf("expected error when model is empty")
	}
}

func TestClaudeCLIModelIsolationFlagsAndEnvelopeParsing(t *testing.T) {
	recordFile := filepath.Join(t.TempDir(), "recorded.txt")
	script := `
printf "PWD=%s\n" "$(pwd)" > "` + recordFile + `"
printf "FILES=%s\n" "$(ls -A | wc -l | tr -d ' ')" >> "` + recordFile + `"
printf "ARGS=%s\n" "$*" >> "` + recordFile + `"
cat > /dev/null
cat <<'EOF'
{"result":"{\"text\":\"hello owner\",\"tool_calls\":[{\"id\":\"c1\",\"name\":\"act\",\"arguments\":{\"mood\":\"happy\"}}]}","total_cost_usd":0.0012,"usage":{"input_tokens":120,"output_tokens":30,"cache_read_input_tokens":40}}
EOF
`
	bin := writeFakeClaude(t, script)
	model, err := NewClaudeCLIModel(ClaudeCLIModelConfig{
		Bin:     bin,
		Model:   "fake-sonnet",
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := model.Complete(context.Background(), application.ModelRequest{
		SystemPrompt: "brief prompt",
		Messages:     []domain.Turn{{Role: domain.RoleUser, Content: "hi"}},
		Tools:        application.ToolDefs(),
		Meter:        "steps=0",
	})
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if resp.Text != "hello owner" || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "act" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Usage.InputTokens != 120 || resp.Usage.OutputTokens != 30 || resp.Usage.CachedTokens != 40 || resp.Usage.CostUSD != 0.0012 {
		t.Fatalf("unexpected usage: %+v", resp.Usage)
	}

	rawRec, err := os.ReadFile(recordFile)
	if err != nil {
		t.Fatal(err)
	}
	rec := string(rawRec)
	for _, want := range []string{
		"FILES=0",
		"--tools ",
		"--strict-mcp-config",
		"--mcp-config ",
		"--setting-sources ",
		"--no-session-persistence",
		"--model fake-sonnet",
	} {
		if !strings.Contains(rec, want) {
			t.Fatalf("missing isolation constraint %q in:\n%s", want, rec)
		}
	}
}

func TestClaudeCLIModelTimeoutOutputCapAndErrors(t *testing.T) {
	slowBin := writeFakeClaude(t, "sleep 2")
	slowModel, err := NewClaudeCLIModel(ClaudeCLIModelConfig{
		Bin:     slowBin,
		Model:   "fake-model",
		Timeout: 100 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := slowModel.Complete(context.Background(), application.ModelRequest{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}

	bigBin := writeFakeClaude(t, `head -c 512 /dev/zero | tr '\0' 'a'`)
	bigModel, err := NewClaudeCLIModel(ClaudeCLIModelConfig{
		Bin:            bigBin,
		Model:          "fake-model",
		Timeout:        5 * time.Second,
		MaxOutputBytes: 128,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bigModel.Complete(context.Background(), application.ModelRequest{}); err == nil || !strings.Contains(err.Error(), "exceeded") {
		t.Fatalf("expected output limit error, got %v", err)
	}

	brokenBin := writeFakeClaude(t, `printf '{broken-json'`)
	brokenModel, err := NewClaudeCLIModel(ClaudeCLIModelConfig{Bin: brokenBin, Model: "fake-model"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := brokenModel.Complete(context.Background(), application.ModelRequest{}); err == nil {
		t.Fatalf("expected invalid json error")
	}

	failBin := writeFakeClaude(t, `exit 1`)
	failModel, err := NewClaudeCLIModel(ClaudeCLIModelConfig{Bin: failBin, Model: "fake-model"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := failModel.Complete(context.Background(), application.ModelRequest{}); err == nil {
		t.Fatalf("expected non-zero exit error")
	}
}
