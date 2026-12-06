package domain

import (
	"os"
	"path/filepath"
	"testing"
)

type policyFixture struct {
	project string
	outside string
}

func newPolicyFixture(t *testing.T) policyFixture {
	t.Helper()
	root := t.TempDir()
	project := filepath.Join(root, "proj")
	sibling := filepath.Join(root, "proj-evil")
	for _, dir := range []string{project, sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return policyFixture{project: project, outside: sibling}
}

func TestClassifyReadOnlyTools(t *testing.T) {
	fx := newPolicyFixture(t)
	outsideFile := filepath.Join(fx.outside, "secret.txt")
	tests := []struct {
		name     string
		tool     string
		input    map[string]any
		decision Decision
	}{
		{"read inside absolute path", "Read", map[string]any{"file_path": filepath.Join(fx.project, "main.go")}, DecisionAllow},
		{"read inside relative path", "Read", map[string]any{"file_path": "main.go"}, DecisionAllow},
		{"read without path", "Glob", map[string]any{"pattern": "**/*.go"}, DecisionAllow},
		{"read empty path", "Grep", map[string]any{"path": ""}, DecisionAllow},
		{"read outside absolute path", "Read", map[string]any{"file_path": outsideFile}, DecisionAsk},
		{"read sibling prefix trick", "Grep", map[string]any{"path": fx.outside}, DecisionAsk},
		{"read parent traversal", "Read", map[string]any{"file_path": "../secret.txt"}, DecisionAsk},
		{"read notebook outside", "NotebookRead", map[string]any{"notebook_path": outsideFile}, DecisionAsk},
		{"read non string path", "LS", map[string]any{"path": 42}, DecisionAsk},
		{"todo write allowed", "TodoWrite", map[string]any{"todos": []any{}}, DecisionAllow},
		{"task allowed", "Task", map[string]any{"prompt": "x"}, DecisionAllow},
		{"agent allowed", "Agent", map[string]any{"prompt": "x"}, DecisionAllow},
		{"tool search allowed", "ToolSearch", map[string]any{"query": "x"}, DecisionAllow},
		{"ask user allowed", "AskUserQuestion", map[string]any{}, DecisionAllow},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: tc.input}, fx.project)
			if verdict.Decision != tc.decision {
				t.Fatalf("Classify(%s) = %s (%s), want %s", tc.tool, verdict.Decision, verdict.Reason, tc.decision)
			}
		})
	}
}

func TestClassifyReadSymlinkEscape(t *testing.T) {
	fx := newPolicyFixture(t)
	link := filepath.Join(fx.project, "link")
	if err := os.Symlink(fx.outside, link); err != nil {
		t.Fatal(err)
	}
	verdict := Classify(ToolRequest{ToolName: "Read", Input: map[string]any{"file_path": "link/x.txt"}}, fx.project)
	if verdict.Decision != DecisionAsk || verdict.Reason != reasonReadOutside {
		t.Fatalf("got %+v, want ask with %q", verdict, reasonReadOutside)
	}
}

func TestClassifyWrite(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []struct {
		name     string
		tool     string
		input    map[string]any
		decision Decision
		reason   string
	}{
		{"write inside absolute", "Write", map[string]any{"file_path": filepath.Join(fx.project, "a.go")}, DecisionAsk, reasonWriteInside},
		{"write inside relative", "Edit", map[string]any{"file_path": "pkg/a.go"}, DecisionAsk, reasonWriteInside},
		{"multi edit inside", "MultiEdit", map[string]any{"file_path": "a.go"}, DecisionAsk, reasonWriteInside},
		{"notebook edit inside", "NotebookEdit", map[string]any{"notebook_path": "nb.ipynb"}, DecisionAsk, reasonWriteInside},
		{"write outside absolute", "Write", map[string]any{"file_path": filepath.Join(fx.outside, "a.go")}, DecisionDeny, reasonWriteOutside},
		{"write sibling prefix trick", "Write", map[string]any{"file_path": filepath.Join(fx.outside, "x")}, DecisionDeny, reasonWriteOutside},
		{"write parent traversal", "Edit", map[string]any{"file_path": "../x"}, DecisionDeny, reasonWriteOutside},
		{"write missing path", "Write", map[string]any{"content": "x"}, DecisionDeny, reasonWriteMissing},
		{"write empty path", "Write", map[string]any{"file_path": ""}, DecisionDeny, reasonWriteMissing},
		{"write home path", "Write", map[string]any{"file_path": "~/x"}, DecisionDeny, reasonWriteOutside},
		{"write relative to project root itself", "Write", map[string]any{"file_path": "."}, DecisionAsk, reasonWriteInside},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: tc.input}, fx.project)
			if verdict.Decision != tc.decision || verdict.Reason != tc.reason {
				t.Fatalf("Classify(%s) = %+v, want %s/%q", tc.tool, verdict, tc.decision, tc.reason)
			}
		})
	}
}

func TestClassifyWriteSymlinkEscapes(t *testing.T) {
	fx := newPolicyFixture(t)
	dirLink := filepath.Join(fx.project, "dirlink")
	if err := os.Symlink(fx.outside, dirLink); err != nil {
		t.Fatal(err)
	}
	fileLink := filepath.Join(fx.project, "filelink")
	if err := os.Symlink(filepath.Join(fx.outside, "target.txt"), fileLink); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path string
		want Decision
	}{
		{"write through dir symlink", "dirlink/new.go", DecisionDeny},
		{"write through dangling file symlink", "filelink", DecisionDeny},
		{"write through dangling file symlink under dir", "filelink/deeper", DecisionDeny},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": tc.path}}, fx.project)
			if verdict.Decision != tc.want {
				t.Fatalf("got %+v, want %s", verdict, tc.want)
			}
		})
	}
}

func TestClassifyWriteWithUnresolvableProjectDenies(t *testing.T) {
	verdict := Classify(ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "a.go"}}, "relative/proj")
	if verdict.Decision != DecisionDeny {
		t.Fatalf("got %+v, want deny", verdict)
	}
}

func TestClassifyExternalAndUnknownTools(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []struct {
		name   string
		tool   string
		reason string
	}{
		{"web fetch", "WebFetch", reasonExternal},
		{"web search", "WebSearch", reasonExternal},
		{"mcp tool", "mcp__github__create_issue", reasonExternal},
		{"unknown tool", "SomethingNew", reasonUnknown},
		{"empty tool name", "", reasonUnknown},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: map[string]any{"url": "https://x"}}, fx.project)
			if verdict.Decision != DecisionAsk || verdict.Reason != tc.reason {
				t.Fatalf("got %+v, want ask/%q", verdict, tc.reason)
			}
		})
	}
}
