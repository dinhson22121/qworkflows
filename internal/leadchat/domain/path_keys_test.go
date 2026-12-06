package domain

import (
	"testing"
)

const (
	testSafeNotebook = "safe.ipynb"
	testGitConfig    = ".git/config"
)

func TestClassifyRejectsAmbiguousOrMisplacedPathKeys(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []struct {
		name   string
		tool   string
		input  map[string]any
		reason string
	}{
		{
			name:   "write tool carries file and notebook path",
			tool:   "Write",
			input:  map[string]any{"file_path": testSafeNotebook, "notebook_path": testGitConfig},
			reason: reasonAmbiguousPaths,
		},
		{
			name:   "notebook edit carries file and notebook path",
			tool:   "NotebookEdit",
			input:  map[string]any{"file_path": testSafeNotebook, "notebook_path": testGitConfig},
			reason: reasonAmbiguousPaths,
		},
		{
			name:   "read carries file and path",
			tool:   "Read",
			input:  map[string]any{"file_path": "main.go", "path": ".git"},
			reason: reasonAmbiguousPaths,
		},
		{
			name:   "notebook edit with only file path is missing its target",
			tool:   "NotebookEdit",
			input:  map[string]any{"file_path": testSafeNotebook, "new_source": "x"},
			reason: reasonPathMissing,
		},
		{
			name:   "write with only notebook path is missing its target",
			tool:   "Write",
			input:  map[string]any{"notebook_path": testSafeNotebook, "content": "x"},
			reason: reasonPathMissing,
		},
		{
			name:   "notebook read with file path is missing its target",
			tool:   "NotebookRead",
			input:  map[string]any{"file_path": "main.go"},
			reason: reasonPathMissing,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: tc.tool, Input: tc.input}, fx.project)
			if verdict.Decision != DecisionDeny || verdict.Reason != tc.reason {
				t.Fatalf("Classify(%s) = %+v, want deny/%q", tc.tool, verdict, tc.reason)
			}
		})
	}
}

func TestClassifyNotebookEditUsesNotebookPath(t *testing.T) {
	fx := newPolicyFixture(t)
	verdict := Classify(ToolRequest{ToolName: "NotebookEdit", Input: map[string]any{"notebook_path": testGitConfig}}, fx.project)
	if verdict.Decision != DecisionDeny || verdict.Reason != reasonWriteGit {
		t.Fatalf("got %+v, want deny/%q", verdict, reasonWriteGit)
	}
}

func TestClassifyGrepPathWithPatternIsNotAmbiguous(t *testing.T) {
	fx := newPolicyFixture(t)
	verdict := Classify(ToolRequest{ToolName: "Grep", Input: map[string]any{"path": "main.go", "pattern": "x", "glob": "*.go"}}, fx.project)
	if verdict.Decision != DecisionAllow {
		t.Fatalf("got %+v, want allow", verdict)
	}
}

func TestClassifySecretFileNamesAsk(t *testing.T) {
	fx := newPolicyFixture(t)
	tests := []string{
		".pgpass",
		"ops/.pypirc",
		"web/.htpasswd",
		".kube/config",
		".docker/config.json",
		"infra/terraform.tfstate",
		"android/release.jks",
		"android/app.keystore",
		"certs/apns.p8",
	}
	for _, path := range tests {
		t.Run(path, func(t *testing.T) {
			verdict := Classify(ToolRequest{ToolName: "Read", Input: map[string]any{"file_path": path}}, fx.project)
			if verdict.Decision != DecisionAsk || verdict.Reason != reasonSecretRead {
				t.Fatalf("got %+v, want ask/%q", verdict, reasonSecretRead)
			}
		})
	}
}

func TestClassifyDockerDirectoryWithoutConfigAllowed(t *testing.T) {
	fx := newPolicyFixture(t)
	verdict := Classify(ToolRequest{ToolName: "Read", Input: map[string]any{"file_path": ".docker/daemon.json"}}, fx.project)
	if verdict.Decision != DecisionAllow {
		t.Fatalf("got %+v, want allow", verdict)
	}
}
