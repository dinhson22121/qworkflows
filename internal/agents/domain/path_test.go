package domain

import "testing"

const transcriptRoot = "/home/u/.claude/projects"

func TestClassifySourceRecognisesTranscriptLayouts(t *testing.T) {
	tests := []struct {
		name string
		path string
		want Source
		ok   bool
	}{
		{
			name: "main session file",
			path: transcriptRoot + "/-Users-x-demo/abc.jsonl",
			want: Source{Kind: SourceMain, ProjectDir: "-Users-x-demo", SessionID: "abc"},
			ok:   true,
		},
		{
			name: "subagent transcript",
			path: transcriptRoot + "/-p/abc/subagents/agent-xyz.jsonl",
			want: Source{Kind: SourceSubagent, ProjectDir: "-p", SessionID: "abc", AgentID: "agent-xyz"},
			ok:   true,
		},
		{
			name: "subagent meta file",
			path: transcriptRoot + "/-p/abc/subagents/agent-xyz.meta.json",
			want: Source{Kind: SourceSubagentMeta, ProjectDir: "-p", SessionID: "abc", AgentID: "agent-xyz"},
			ok:   true,
		},
		{name: "main file with other extension", path: transcriptRoot + "/-p/abc.txt", ok: false},
		{name: "main file with empty session name", path: transcriptRoot + "/-p/.jsonl", ok: false},
		{name: "tool results directory", path: transcriptRoot + "/-p/abc/tool-results/out.txt", ok: false},
		{name: "subagent file without agent prefix", path: transcriptRoot + "/-p/abc/subagents/xyz.jsonl", ok: false},
		{name: "subagent file with empty agent id", path: transcriptRoot + "/-p/abc/subagents/agent-.jsonl", ok: false},
		{name: "subagent meta with empty agent id", path: transcriptRoot + "/-p/abc/subagents/agent-.meta.json", ok: false},
		{name: "subagent file with other extension", path: transcriptRoot + "/-p/abc/subagents/agent-x.txt", ok: false},
		{name: "depth three is not a transcript", path: transcriptRoot + "/-p/abc/agent-x.jsonl", ok: false},
		{name: "deeper than subagents is not a transcript", path: transcriptRoot + "/-p/abc/subagents/x/agent-x.jsonl", ok: false},
		{name: "root itself", path: transcriptRoot, ok: false},
		{name: "path escaping root", path: "/home/u/.claude/other/abc.jsonl", ok: false},
		{name: "session file directly under root", path: transcriptRoot + "/abc.jsonl", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ClassifySource(transcriptRoot, tt.path)

			if ok != tt.ok {
				t.Fatalf("ClassifySource(%q) ok = %v, want %v", tt.path, ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Fatalf("ClassifySource(%q) = %+v, want %+v", tt.path, got, tt.want)
			}
		})
	}
}

func TestClassifySourceAcceptsDirectoryNamedLikeParent(t *testing.T) {
	got, ok := ClassifySource(transcriptRoot, transcriptRoot+"/..hidden/abc.jsonl")

	if !ok || got.ProjectDir != "..hidden" {
		t.Fatalf("ClassifySource() = %+v, %v; a dir named ..hidden must stay inside root", got, ok)
	}
}

func TestClassifySourceRejectsUnrelatableRoot(t *testing.T) {
	_, ok := ClassifySource("relative/root", transcriptRoot+"/-p/abc.jsonl")

	if ok {
		t.Fatal("ClassifySource() accepted a path that cannot be made relative to the root")
	}
}

func TestProjectFromDirIsOnlyAFallbackLastSegment(t *testing.T) {
	tests := []struct {
		name    string
		dirName string
		want    string
	}{
		{name: "encoded cwd", dirName: "-Users-alice-Projects-demo", want: "demo"},
		{name: "dashed project name is lossy", dirName: "-home-alice-my-project", want: "project"},
		{name: "no leading dash", dirName: "plain-name", want: "name"},
		{name: "single segment", dirName: "solo", want: "solo"},
		{name: "only dash", dirName: "-", want: ""},
		{name: "empty", dirName: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ProjectFromDir(tt.dirName); got != tt.want {
				t.Fatalf("ProjectFromDir(%q) = %q, want %q", tt.dirName, got, tt.want)
			}
		})
	}
}
