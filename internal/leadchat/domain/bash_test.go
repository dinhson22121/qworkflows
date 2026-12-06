package domain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClassifyBashCommands(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.WriteFile(filepath.Join(fx.project, "README.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		command  string
		decision Decision
		reason   string
	}{
		{"ls", "ls -la", DecisionAllow, reasonReadCmd},
		{"pwd", "pwd", DecisionAllow, reasonReadCmd},
		{"cat relative", "cat README.md", DecisionAllow, reasonReadCmd},
		{"head with flag", "head -n 5 README.md", DecisionAllow, reasonReadCmd},
		{"tail", "tail -f log.txt", DecisionAllow, reasonReadCmd},
		{"wc", "wc -l README.md", DecisionAllow, reasonReadCmd},
		{"grep", "grep -rn TODO src", DecisionAllow, reasonReadCmd},
		{"rg", "rg -i needle", DecisionAllow, reasonReadCmd},
		{"echo plain", "echo hello", DecisionAllow, reasonReadCmd},
		{"which", "which go", DecisionAllow, reasonReadCmd},
		{"git status", "git status --short", DecisionAllow, reasonReadCmd},
		{"git diff", "git diff HEAD", DecisionAllow, reasonReadCmd},
		{"git log", "git log -n 3", DecisionAllow, reasonReadCmd},
		{"git show", "git show HEAD:README.md", DecisionAllow, reasonReadCmd},
		{"git rev-parse", "git rev-parse --show-toplevel", DecisionAllow, reasonReadCmd},
		{"git ls-files", "git ls-files", DecisionAllow, reasonReadCmd},
		{"git branch bare", "git branch", DecisionAllow, reasonReadCmd},
		{"git branch -a", "git branch -a", DecisionAllow, reasonReadCmd},
		{"git branch --list", "git branch --list", DecisionAllow, reasonReadCmd},
		{"git branch create", "git branch feature", DecisionAsk, reasonBashAsk},
		{"git branch delete", "git branch -D main", DecisionAsk, reasonBashAsk},
		{"git push outbound", "git push origin main", DecisionAsk, reasonOutbound},
		{"git commit", "git commit -m x", DecisionAsk, reasonBashAsk},
		{"git bare", "git", DecisionAsk, reasonBashAsk},
		{"git -C", "git -C /tmp status", DecisionAsk, reasonBashAsk},
		{"git diff output write", "git diff --output=leak.txt", DecisionAsk, reasonBashAsk},
		{"git diff ext-diff", "git diff --ext-diff", DecisionAsk, reasonBashAsk},
		{"rg pre exec", "rg --pre=sh foo", DecisionAsk, reasonBashAsk},
		{"find always ask", "find . -name x", DecisionAsk, reasonBashAsk},
		{"curl outbound", "curl https://example.com", DecisionAsk, reasonOutbound},
		{"wget outbound", "wget https://example.com", DecisionAsk, reasonOutbound},
		{"ssh outbound", "ssh host", DecisionAsk, reasonOutbound},
		{"scp outbound", "scp a host:b", DecisionAsk, reasonOutbound},
		{"nc outbound", "nc example.com 80", DecisionAsk, reasonOutbound},
		{"npm publish outbound", "npm publish", DecisionAsk, reasonOutbound},
		{"docker push outbound", "docker push img", DecisionAsk, reasonOutbound},
		{"pip upload outbound", "pip upload dist", DecisionAsk, reasonOutbound},
		{"rm not allowed", "rm -rf build", DecisionAsk, reasonBashAsk},
		{"absolute arg", "cat /etc/hosts", DecisionAsk, reasonBashAsk},
		{"home arg", "cat ~/.ssh/id", DecisionAsk, reasonOutbound},
		{"parent traversal arg", "cat ../secret", DecisionAsk, reasonBashAsk},
		{"flag with slash", "grep -f/etc/passwd x", DecisionAsk, reasonBashAsk},
		{"redirect", "echo hi > out.txt", DecisionAsk, reasonBashAsk},
		{"pipe", "ls | sh", DecisionAsk, reasonBashAsk},
		{"semicolon", "ls; rm -rf x", DecisionAsk, reasonBashAsk},
		{"ampersand", "ls & rm x", DecisionAsk, reasonBashAsk},
		{"dollar expansion", "echo $HOME", DecisionAsk, reasonBashAsk},
		{"backtick", "echo `id`", DecisionAsk, reasonBashAsk},
		{"subshell", "echo (id)", DecisionAsk, reasonBashAsk},
		{"glob", "ls *", DecisionAsk, reasonBashAsk},
		{"quote", "echo 'hi'", DecisionAsk, reasonBashAsk},
		{"double quote", "echo \"hi\"", DecisionAsk, reasonBashAsk},
		{"backslash", "echo a\\b", DecisionAsk, reasonBashAsk},
		{"newline injection", "ls\nrm x", DecisionAsk, reasonBashAsk},
		{"carriage return", "ls\rrm x", DecisionAsk, reasonBashAsk},
		{"brace expansion", "echo {a,b}", DecisionAsk, reasonBashAsk},
		{"history bang", "echo !!", DecisionAsk, reasonBashAsk},
		{"tilde", "ls ~", DecisionAsk, reasonBashAsk},
		{"empty", "", DecisionDeny, reasonBashNone},
		{"whitespace only", "   \t ", DecisionDeny, reasonBashNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": tc.command}}, fx.project)
			if verdict.Decision != tc.decision || verdict.Reason != tc.reason {
				t.Fatalf("Classify(%q) = %+v, want %s/%q", tc.command, verdict, tc.decision, tc.reason)
			}
		})
	}
}

func TestClassifyBashMissingCommandInput(t *testing.T) {
	fx := newPolicyFixture(t)
	verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": 7}}, fx.project)
	if verdict.Decision != DecisionDeny {
		t.Fatalf("got %+v, want deny", verdict)
	}
}

func TestClassifyBashSymlinkArgumentEscapes(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.Symlink(fx.outside, filepath.Join(fx.project, "link")); err != nil {
		t.Fatal(err)
	}
	verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": "ls link"}}, fx.project)
	if verdict.Decision != DecisionAsk {
		t.Fatalf("got %+v, want ask", verdict)
	}
}
