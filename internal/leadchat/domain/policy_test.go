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
	if err := os.WriteFile(filepath.Join(project, "main.go"), []byte("package main"), 0o600); err != nil {
		t.Fatal(err)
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
		{"grep empty path is unscoped", "Grep", map[string]any{"path": ""}, DecisionAsk},
		{"grep without path is unscoped", "Grep", map[string]any{"pattern": "x"}, DecisionAsk},
		{"grep on a directory is unscoped", "Grep", map[string]any{"pattern": "x", "path": "."}, DecisionAsk},
		{"grep on a single project file", "Grep", map[string]any{"pattern": "x", "path": "main.go"}, DecisionAllow},
		{"read outside absolute path", "Read", map[string]any{"file_path": outsideFile}, DecisionAsk},
		{"read sibling prefix trick", "Grep", map[string]any{"path": fx.outside}, DecisionAsk},
		{"read parent traversal", "Read", map[string]any{"file_path": "../secret.txt"}, DecisionAsk},
		{"read notebook outside", "NotebookRead", map[string]any{"notebook_path": outsideFile}, DecisionAsk},
		{"read non string path", "LS", map[string]any{"path": 42}, DecisionAsk},
		{"todo write allowed", "TodoWrite", map[string]any{"todos": []any{}}, DecisionAllow},
		{"task needs approval", "Task", map[string]any{"prompt": "x"}, DecisionAsk},
		{"agent needs approval", "Agent", map[string]any{"prompt": "x"}, DecisionAsk},
		{"tool search allowed", "ToolSearch", map[string]any{"query": "x"}, DecisionAllow},
		{"ask user needs an answer", "AskUserQuestion", map[string]any{}, DecisionAsk},
		{"glob absolute pattern", "Glob", map[string]any{"pattern": "/etc/*"}, DecisionAsk},
		{"glob home pattern", "Glob", map[string]any{"pattern": "~/.ssh/*"}, DecisionAsk},
		{"grep parent pattern", "Grep", map[string]any{"pattern": "../x", "glob": "*.go"}, DecisionAsk},
		{"glob git pattern", "Glob", map[string]any{"pattern": ".git/config"}, DecisionAsk},
		{"grep glob reads env", "Grep", map[string]any{"pattern": "KEY", "glob": "**/.env*"}, DecisionAsk},
		{"grep glob reads data", "Grep", map[string]any{"pattern": "x", "glob": "data/**"}, DecisionAsk},
		{"glob pattern reads env", "Glob", map[string]any{"pattern": "**/.env*"}, DecisionAsk},
		{"glob pattern reads pem", "Glob", map[string]any{"pattern": "**/*.pem"}, DecisionAsk},
		{"glob pattern clean allowed", "Glob", map[string]any{"pattern": "**/*.go"}, DecisionAllow},
		{"grep content word token allowed", "Grep", map[string]any{"pattern": "token", "path": "main.go"}, DecisionAllow},
		{"glob chars in read path", "Read", map[string]any{"file_path": "*.go"}, DecisionAsk},
		{"grep path with brackets", "Grep", map[string]any{"path": "src[1]"}, DecisionAsk},
		{"read env file", "Read", map[string]any{"file_path": ".env"}, DecisionAsk},
		{"read env variant", "Read", map[string]any{"file_path": "config/.env.production"}, DecisionAsk},
		{"read pem key", "Read", map[string]any{"file_path": "certs/server.PEM"}, DecisionAsk},
		{"read private key suffix", "Read", map[string]any{"file_path": "deploy/tls.key"}, DecisionAsk},
		{"read pkcs12", "Read", map[string]any{"file_path": "a.p12"}, DecisionAsk},
		{"read pfx", "Read", map[string]any{"file_path": "a.pfx"}, DecisionAsk},
		{"read ssh key", "Read", map[string]any{"file_path": "keys/id_ed25519"}, DecisionAsk},
		{"read netrc", "Read", map[string]any{"file_path": ".netrc"}, DecisionAsk},
		{"read npmrc", "Read", map[string]any{"file_path": "web/.npmrc"}, DecisionAsk},
		{"read aws dir", "Read", map[string]any{"file_path": ".aws/credentials"}, DecisionAsk},
		{"read ssh dir", "Read", map[string]any{"file_path": ".ssh/config"}, DecisionAsk},
		{"read data dir", "Read", map[string]any{"file_path": "data/users.csv"}, DecisionAsk},
		{"read secret named segment", "Read", map[string]any{"file_path": "config/Client_Secret.yaml"}, DecisionAsk},
		{"read credential segment", "Read", map[string]any{"file_path": "credentials/x.json"}, DecisionAsk},
		{"read token segment", "Read", map[string]any{"file_path": "auth/token_store.go"}, DecisionAsk},
		{"read git config", "Read", map[string]any{"file_path": ".git/config"}, DecisionAsk},
		{"read git config mixed case", "Read", map[string]any{"file_path": ".Git/config"}, DecisionAsk},
		{"read nested git dir", "Grep", map[string]any{"path": "sub/.git"}, DecisionAsk},
		{"read gitignore allowed", "Read", map[string]any{"file_path": ".gitignore"}, DecisionAllow},
		{"read data prefix name allowed", "Read", map[string]any{"file_path": "database.go"}, DecisionAllow},
		{"read envelope name allowed", "Read", map[string]any{"file_path": "envelope.go"}, DecisionAllow},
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
		{"write git config", "Write", map[string]any{"file_path": ".git/config"}, DecisionDeny, reasonWriteGit},
		{"write git dir different case", "Write", map[string]any{"file_path": ".GIT/config"}, DecisionDeny, reasonWriteGit},
		{"write nested git hook", "Edit", map[string]any{"file_path": "sub/.git/hooks/pre-commit"}, DecisionDeny, reasonWriteGit},
		{"write gitignore allowed", "Write", map[string]any{"file_path": ".gitignore"}, DecisionAsk, reasonWriteInside},
		{"write notebook into git", "NotebookEdit", map[string]any{"notebook_path": ".git/x.ipynb"}, DecisionDeny, reasonWriteGit},
		{"write glob path", "Write", map[string]any{"file_path": "a*.go"}, DecisionAsk, reasonGlobPath},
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

func TestClassifyReadSymlinkToGitAndSecret(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.MkdirAll(filepath.Join(fx.project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.project, ".git"), filepath.Join(fx.project, "repo")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fx.project, ".env"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.project, ".env"), filepath.Join(fx.project, "plain.txt")); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		path   string
		reason string
	}{
		{"symlink reads git", "repo/config", reasonReadGit},
		{"symlink reads env", "plain.txt", reasonSecretRead},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Read", Input: map[string]any{"file_path": tc.path}}, fx.project)
			if verdict.Decision != DecisionAsk || verdict.Reason != tc.reason {
				t.Fatalf("got %+v, want ask/%q", verdict, tc.reason)
			}
		})
	}
}

func TestClassifyWriteSymlinkIntoGitDenies(t *testing.T) {
	fx := newPolicyFixture(t)
	if err := os.MkdirAll(filepath.Join(fx.project, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fx.project, ".git"), filepath.Join(fx.project, "alias")); err != nil {
		t.Fatal(err)
	}
	verdict := Classify(ToolRequest{ToolName: "Write", Input: map[string]any{"file_path": "alias/hooks/pre-push"}}, fx.project)
	if verdict.Decision != DecisionDeny || verdict.Reason != reasonWriteGit {
		t.Fatalf("got %+v, want deny/%q", verdict, reasonWriteGit)
	}
}

func TestClassifyAutoAllowRequiresKnownParameters(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []struct {
		name     string
		tool     string
		input    map[string]any
		decision Decision
		reason   string
	}{
		{"read with offset and limit", "Read", map[string]any{"file_path": "main.go", "offset": 1.0, "limit": 10.0}, DecisionAllow, reasonReadOnlyTool},
		{"read with unknown key asks", "Read", map[string]any{"file_path": "main.go", "extra": true}, DecisionAsk, reasonUnknownParam},
		{"glob with unknown key asks", "Glob", map[string]any{"pattern": "**/*.go", "sandbox": false}, DecisionAsk, reasonUnknownParam},
		{"grep with known flags allowed", "Grep", map[string]any{"pattern": "x", "path": "main.go", "-i": true, "output_mode": "content", "head_limit": 5.0}, DecisionAllow, reasonReadOnlyTool},
		{"grep with unknown key asks", "Grep", map[string]any{"pattern": "x", "path": "main.go", "dangerouslyScan": true}, DecisionAsk, reasonUnknownParam},
		{"todo write with unknown key asks", "TodoWrite", map[string]any{"todos": []any{}, "skip": true}, DecisionAsk, reasonUnknownParam},
		{"bash read with description and timeout allowed", "Bash", map[string]any{"command": "ls", "description": "list", "timeout": 5000.0}, DecisionAllow, reasonReadCmd},
		{"bash read with background run asks", "Bash", map[string]any{"command": "ls", "run_in_background": true}, DecisionAsk, reasonUnknownParam},
		{"bash read with sandbox flag asks", "Bash", map[string]any{"command": "ls", "dangerouslyDisableSandbox": true}, DecisionAsk, reasonUnknownParam},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: tc.input}, fx.project)

			if verdict.Decision != tc.decision || verdict.Reason != tc.reason {
				t.Fatalf("Classify() = %+v, want %s %q", verdict, tc.decision, tc.reason)
			}
		})
	}
}
