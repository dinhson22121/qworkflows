package domain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyDotDotAfterSymlinkResolvesRealParent(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.Symlink(fx.outside, filepath.Join(fx.project, "link")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		tool     string
		path     string
		decision Decision
		reason   string
	}{
		{"write through symlink dotdot is denied", "Write", "link/../notes.txt", DecisionDeny, reasonWriteOutside},
		{"read through symlink dotdot asks", "Read", "link/../notes.txt", DecisionAsk, reasonReadOutside},
		{"edit through symlink dotdot is denied", "Edit", "link/../notes.txt", DecisionDeny, reasonWriteOutside},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: map[string]any{"file_path": tc.path}}, fx.project)
			if verdict.Decision != tc.decision || verdict.Reason != tc.reason {
				t.Fatalf("Classify(%s %q) = %+v, want %s/%q", tc.tool, tc.path, verdict, tc.decision, tc.reason)
			}
		})
	}
}

func TestClassifyDotDotAfterSymlinkIsNotLexicallyCleaned(t *testing.T) {
	fx := newPolicyFixture(t)
	inner := filepath.Join(fx.outside, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inner, filepath.Join(fx.project, "link")); err != nil {
		t.Fatal(err)
	}
	verdict := Classify(ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "link/../notes.txt"}}, fx.project)
	if verdict.Decision != DecisionDeny {
		t.Fatalf("got %+v, want deny: link/.. resolves to the outside parent, not the project", verdict)
	}
}

func TestClassifyBenignDotDotInsideProjectUsesNormalRules(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.MkdirAll(filepath.Join(fx.project, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		tool     string
		input    map[string]any
		decision Decision
		reason   string
	}{
		{"read inside dotdot", "Read", map[string]any{"file_path": "sub/../main.go"}, DecisionAllow, reasonReadOnlyTool},
		{"write inside dotdot", "Write", map[string]any{"file_path": "sub/../a.go"}, DecisionAsk, reasonWriteInside},
		{"write inside dotdot through missing dir", "Write", map[string]any{"file_path": "missing/../a.go"}, DecisionAsk, reasonWriteInside},
		{"write absolute inside dotdot", "Write", map[string]any{"file_path": fx.project + "/sub/../a.go"}, DecisionAsk, reasonWriteInside},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: tc.input}, fx.project)
			if verdict.Decision != tc.decision || verdict.Reason != tc.reason {
				t.Fatalf("got %+v, want %s/%q", verdict, tc.decision, tc.reason)
			}
		})
	}
}

func TestClassifyBashDotDotAfterSymlinkAsks(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.Symlink(fx.outside, filepath.Join(fx.project, "link")); err != nil {
		t.Fatal(err)
	}
	verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "cat link/../notes.txt"}}, fx.project)
	if verdict.Decision != DecisionAsk {
		t.Fatalf("got %+v, want ask", verdict)
	}
}

func TestClassifyBashBenignDotDotInsideUsesNormalRules(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.MkdirAll(filepath.Join(fx.project, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "cat sub/../main.go"}}, fx.project)
	if verdict.Decision != DecisionAllow || verdict.Reason != reasonReadCmd {
		t.Fatalf("got %+v, want allow/%q", verdict, reasonReadCmd)
	}
}

func TestResolveDeepFollowsSymlinkBeforeDotDot(t *testing.T) {
	fx := newPolicyFixture(t)
	inner := filepath.Join(fx.outside, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(inner, filepath.Join(fx.project, "link")); err != nil {
		t.Fatal(err)
	}
	resolved, err := resolveDeep(fx.project + "/link/../x")
	if err != nil {
		t.Fatal(err)
	}
	wantParent, err := filepath.EvalSymlinks(fx.outside)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(wantParent, "x"); resolved != want {
		t.Fatalf("resolveDeep = %q, want %q", resolved, want)
	}
}

func TestResolveDeepFailsOnDanglingSymlinkPrefix(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.Symlink(filepath.Join(fx.outside, "missing"), filepath.Join(fx.project, "dangling")); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDeep(fx.project + "/dangling/../x"); err == nil {
		t.Fatal("expected error for dangling symlink prefix")
	}
}

func TestResolveDeepRejectsRelativePath(t *testing.T) {
	if _, err := resolveDeep("relative/path"); err == nil {
		t.Fatal("expected error for relative path")
	}
}
