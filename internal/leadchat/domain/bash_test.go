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
	if err := os.MkdirAll(filepath.Join(fx.project, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		command  string
		decision Decision
		reason   string
	}{
		{"ls", "ls -la", DecisionAllow, reasonReadCmd},
		{"ls recursive flag", "ls -R", DecisionAsk, reasonBashAsk},
		{"ls combined unlisted flag", "ls -al", DecisionAsk, reasonBashAsk},
		{"ls secret directory", "ls .ssh", DecisionAsk, reasonSecretRead},
		{"pwd", "pwd", DecisionAllow, reasonReadCmd},
		{"cat relative", "cat README.md", DecisionAllow, reasonReadCmd},
		{"cat numbered", "cat -n README.md", DecisionAllow, reasonReadCmd},
		{"cat without file reads stdin", "cat", DecisionAsk, reasonBashAsk},
		{"cat dash stdin", "cat -", DecisionAsk, reasonBashAsk},
		{"cat env secret", "cat .env", DecisionAsk, reasonSecretRead},
		{"cat pem secret", "cat certs/server.pem", DecisionAsk, reasonSecretRead},
		{"cat missing file", "cat missing.txt", DecisionAsk, reasonBashAsk},
		{"cat directory", "cat pkg", DecisionAsk, reasonBashAsk},
		{"head with flag", "head -n 5 README.md", DecisionAllow, reasonReadCmd},
		{"head bytes", "head -c 10 README.md", DecisionAllow, reasonReadCmd},
		{"head non digit count", "head -n x README.md", DecisionAsk, reasonBashAsk},
		{"head count missing", "head -n", DecisionAsk, reasonBashAsk},
		{"head attached count", "head -n5 README.md", DecisionAsk, reasonBashAsk},
		{"tail with count", "tail -n 5 README.md", DecisionAllow, reasonReadCmd},
		{"tail follow flag", "tail -f README.md", DecisionAsk, reasonBashAsk},
		{"wc", "wc -l README.md", DecisionAllow, reasonReadCmd},
		{"wc unlisted flag", "wc -m README.md", DecisionAsk, reasonBashAsk},
		{"grep", "grep -n TODO README.md", DecisionAllow, reasonReadCmd},
		{"grep recursive", "grep -rn TODO src", DecisionAsk, reasonBashAsk},
		{"grep long recursive", "grep --recursive TODO README.md", DecisionAsk, reasonBashAsk},
		{"grep dereference", "grep -R TODO README.md", DecisionAsk, reasonBashAsk},
		{"grep without file reads stdin", "grep TODO", DecisionAsk, reasonBashAsk},
		{"grep directory operand", "grep -n TODO pkg", DecisionAsk, reasonBashAsk},
		{"grep pattern file flag", "grep -f README.md README.md", DecisionAsk, reasonBashAsk},
		{"grep exec flag", "grep -e x README.md", DecisionAsk, reasonBashAsk},
		{"grep dash operand stdin", "grep x -", DecisionAsk, reasonBashAsk},
		{"rg", "rg -i needle README.md", DecisionAllow, reasonReadCmd},
		{"rg no file", "rg -i needle", DecisionAsk, reasonBashAsk},
		{"rg recursive flag", "rg --hidden needle README.md", DecisionAsk, reasonBashAsk},
		{"echo plain", "echo hello", DecisionAllow, reasonReadCmd},
		{"echo flag", "echo -n hi", DecisionAsk, reasonBashAsk},
		{"which", "which go", DecisionAllow, reasonReadCmd},
		{"which path", "which /bin/sh", DecisionAsk, reasonBashAsk},
		{"pwd with operand", "pwd x", DecisionAsk, reasonBashAsk},
		{"git status", "git status --short", DecisionAsk, reasonBashAsk},
		{"git diff", "git diff HEAD", DecisionAsk, reasonBashAsk},
		{"git log", "git log -n 3", DecisionAsk, reasonBashAsk},
		{"git show", "git show HEAD:README.md", DecisionAsk, reasonBashAsk},
		{"git rev-parse", "git rev-parse --show-toplevel", DecisionAsk, reasonBashAsk},
		{"git ls-files", "git ls-files", DecisionAsk, reasonBashAsk},
		{"git branch bare", "git branch", DecisionAsk, reasonBashAsk},
		{"git branch -a", "git branch -a", DecisionAsk, reasonBashAsk},
		{"git branch --list", "git branch --list", DecisionAsk, reasonBashAsk},
		{"git config read", "git config --list", DecisionAsk, reasonBashAsk},
		{"git dir read", "cat .git/config", DecisionAsk, reasonReadGit},
		{"git dir list", "ls .git", DecisionAsk, reasonReadGit},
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
		{"dotdot inside word", "cat a..b", DecisionAsk, reasonBashAsk},
		{"parent traversal arg", "cat ../secret", DecisionAsk, reasonBashAsk},
		{"flag with slash", "grep -f/etc/passwd x", DecisionAsk, reasonBashAsk},
		{"redirect", "echo hi > out.txt", DecisionAsk, reasonBashAsk},
		{"pipe", "ls | sh", DecisionAsk, reasonBashAsk},
		{"semicolon", "ls; rm -rf x", DecisionAsk, reasonBashAsk},
		{"bracket metachar", "cat .[.]/x", DecisionAsk, reasonBashAsk},
		{"closing bracket", "cat a]b", DecisionAsk, reasonBashAsk},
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

func TestClassifyBashSymlinkToGitOrSecretIsAsk(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.MkdirAll(filepath.Join(fx.project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.project, ".git"), filepath.Join(fx.project, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.project, "plain.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.project, ".env"), []byte("TOKEN=x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.project, ".env"), filepath.Join(fx.project, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		command string
		reason  string
	}{
		{"symlink into git dir", "cat alias/config", reasonReadGit},
		{"symlink to env file", "cat notes.txt", reasonSecretRead},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": tc.command}}, fx.project)
			if verdict.Decision != DecisionAsk || verdict.Reason != tc.reason {
				t.Fatalf("got %+v, want ask/%q", verdict, tc.reason)
			}
		})
	}
}

func TestClassifyBashUnsafeSeparatorsAsk(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []struct {
		name    string
		command string
	}{
		{"vertical tab", "ls\vx"},
		{"form feed", "ls\fx"},
		{"carriage return", "echo\rhi"},
		{"line feed", "echo\nhi"},
		{"nul", "echo\x00hi"},
		{"escape", "echo\x1bhi"},
		{"delete", "echo\x7fhi"},
		{"no-break space", "echo hi"},
		{"next line", "echo\u0085hi"},
		{"line separator", "echo hi"},
		{"paragraph separator", "echo hi"},
		{"em space", "echo hi"},
		{"ideographic space", "echo　hi"},
		{"leading no-break space", " echo hi"},
		{"only no-break space", " "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": tc.command}}, fx.project)
			if verdict.Decision != DecisionAsk || verdict.Reason != reasonBashAsk {
				t.Fatalf("Classify(%q) = %+v, want ask/%q", tc.command, verdict, reasonBashAsk)
			}
		})
	}
}

func TestClassifyBashSpaceAndTabSeparatorsStayAllowed(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []struct {
		name    string
		command string
	}{
		{"space", "echo hi there"},
		{"tab", "echo\thi\tthere"},
		{"mixed padding", " \techo hi \t"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Bash", Input: map[string]any{"command": tc.command}}, fx.project)
			if verdict.Decision != DecisionAllow || verdict.Reason != reasonReadCmd {
				t.Fatalf("Classify(%q) = %+v, want allow/%q", tc.command, verdict, reasonReadCmd)
			}
		})
	}
}
