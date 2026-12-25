package infrastructure

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

func fakeModel(t *testing.T, script string, timeout time.Duration) *ClaudeCLIModel {
	t.Helper()
	model, err := NewClaudeCLIModel(ClaudeCLIModelConfig{Bin: writeFakeClaude(t, script), Model: "fake", Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	return model
}

func complete(t *testing.T, script string) (application.ModelResponse, error) {
	t.Helper()
	return fakeModel(t, "cat > /dev/null\n"+script, time.Minute).Complete(context.Background(), application.ModelRequest{})
}

func TestTheChildGetsOnlyWhatItNeedsFromTheEnvironment(t *testing.T) {
	record := filepath.Join(t.TempDir(), "env")
	for _, name := range []string{"GOOGLE_CLIENT_SECRET", "QW_SESSION_SECRET", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDECODE"} {
		t.Setenv(name, "server-only")
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/tmp/config")

	_, _ = complete(t, `env > "`+record+`"; echo '{"result":"ok"}'`)

	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "server-only") || !strings.Contains(string(raw), "CLAUDE_CONFIG_DIR=/tmp/config") || !strings.Contains(string(raw), "HOME=") {
		t.Fatalf("child environment:\n%s", raw)
	}
}

func TestAnswerIsAToolCallOnlyWhenItIsOneJSONObject(t *testing.T) {
	for result, want := range map[string]string{
		`{\"tool\":\"look\",\"arguments\":{\"topic\":\"agents\"}}`:        "look",
		"```json\\n{\\\"tool\\\":\\\"act\\\",\\\"arguments\\\":{}}\\n```": "act",
		`Ba agent đang chạy.`:            "",
		`{\"text\":\"not a tool\"}`:      "",
		`I will {\"tool\":\"look\"} now`: "",
	} {
		resp, err := complete(t, "cat <<'EOF'\n{\"result\":\""+result+"\"}\nEOF")
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(resp.ToolCalls) == 1 {
			got = resp.ToolCalls[0].Name
		}
		if got != want || (want == "" && resp.Text == "") {
			t.Fatalf("%s: tool = %q text = %q", result, got, resp.Text)
		}
	}
}

func TestUsageCountsCacheCreationAlsoWhenTheCLIReportsAnError(t *testing.T) {
	resp, err := complete(t, `echo '{"is_error":true,"result":"overloaded","usage":{"input_tokens":2,"cache_creation_input_tokens":691,"cache_read_input_tokens":5,"output_tokens":196}}'; exit 1`)

	if err == nil || resp.Usage.TotalTokens() != 894 || resp.Usage.ContextTokens != 698 {
		t.Fatalf("usage = %+v err = %v", resp.Usage, err)
	}
}

func assertDies(t *testing.T, pidFile string) {
	t.Helper()
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("grandchild %d is still alive", pid)
}

func cancelOnceStarted(pidFile string, cancel context.CancelFunc) {
	for range 1500 {
		if raw, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(raw), "\n") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
}

func TestTimeoutShutdownAndExitEndTheWholeProcessGroup(t *testing.T) {
	cases := map[string]struct {
		tail     string
		timeout  time.Duration
		shutdown bool
	}{
		"timeout":  {tail: "wait", timeout: 10 * time.Second},
		"shutdown": {tail: "wait", timeout: time.Minute, shutdown: true},
		"leftover": {tail: `echo '{"result":"ok"}'`, timeout: time.Minute},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			model := fakeModel(t, "sleep 120 &\necho $! > "+pidFile+"\n"+tc.tail, tc.timeout)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.shutdown {
				go cancelOnceStarted(pidFile, cancel)
			}
			start := time.Now()

			_, _ = model.Complete(ctx, application.ModelRequest{})

			if time.Since(start) > 40*time.Second {
				t.Fatalf("waited %s", time.Since(start))
			}
			assertDies(t, pidFile)
		})
	}
}

func TestLedgerSurvivesInAPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "companion", "tokens.json")
	ledger := NewFileLedger(path)
	empty, err := ledger.Load(context.Background())
	if err != nil || empty != (domain.LedgerState{}) {
		t.Fatalf("empty = %+v %v", empty, err)
	}
	want := domain.LedgerState{Day: "2026-12-25", Used: 989}
	if err := ledger.Save(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	got, err := NewFileLedger(path).Load(context.Background())
	info, statErr := os.Stat(path)
	if err != nil || statErr != nil || got != want || info.Mode().Perm() != 0o600 {
		t.Fatalf("got = %+v err = %v mode = %v", got, err, info.Mode())
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Load(context.Background()); err == nil {
		t.Fatal("a broken ledger was read")
	}
}
