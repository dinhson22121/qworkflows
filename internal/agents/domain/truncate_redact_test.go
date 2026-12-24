package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

const cutSecret = "Cut" + "Secret" + "99"

func straddlingURL(limit int) string {
	return strings.Repeat("c", limit-19) + " https://user:" + cutSecret + "@host.internal/path"
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func assertNoCutSecret(t *testing.T, text string) {
	t.Helper()
	if strings.Contains(text, cutSecret[:3]) {
		t.Fatalf("secret prefix visible after truncation: %q", text)
	}
}

func TestToolSummaryRedactsSecretBeforeTruncating(t *testing.T) {
	raw := mustJSON(t, map[string]any{"type": "tool_use", "id": "t1", "name": "Bash", "input": map[string]string{"command": straddlingURL(MaxSummaryRunes)}})
	block, ok := parseBlock(raw)
	if !ok {
		t.Fatal("tool use not parsed")
	}
	assertNoCutSecret(t, block.Text)
}

func TestToolResultRedactsSecretBeforeTruncating(t *testing.T) {
	raw := mustJSON(t, map[string]any{"type": "tool_result", "tool_use_id": "t1", "content": straddlingURL(MaxContentRunes)})
	block, ok := parseBlock(raw)
	if !ok {
		t.Fatal("tool result not parsed")
	}
	assertNoCutSecret(t, block.Text)
}

func TestPlainTextBlockRedactsSecretBeforeTruncating(t *testing.T) {
	raw := mustJSON(t, map[string]any{"type": "text", "text": straddlingURL(MaxContentRunes)})
	block, ok := parseBlock(raw)
	if !ok {
		t.Fatal("text block not parsed")
	}
	assertNoCutSecret(t, block.Text)
}

func TestAgyTextRedactsSecretBeforeTruncating(t *testing.T) {
	blocks := agyText(straddlingURL(MaxContentRunes))
	if len(blocks) != 1 {
		t.Fatalf("blocks = %+v, want one", blocks)
	}
	assertNoCutSecret(t, blocks[0].Text)
}

func BenchmarkParseMegabyteToolResult(b *testing.B) {
	content := strings.Repeat("ordinary tool output line ", 1<<20/len("ordinary tool output line ")) + " " + "https://user:" + cutSecret + "@host.internal/path"
	raw, err := json.Marshal(map[string]any{"type": "tool_result", "tool_use_id": "t1", "content": content})
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(content)))
	b.ResetTimer()
	for range b.N {
		parseBlock(raw)
	}
}
