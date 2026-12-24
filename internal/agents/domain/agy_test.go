package domain

import (
	"testing"
	"time"
)

const agyRoot = "/home/u/.gemini/antigravity-cli/brain"

func TestClassifyAgySource(t *testing.T) {
	tests := map[string]struct {
		path string
		want Source
		ok   bool
	}{
		"transcript":      {"/c1/.system_generated/logs/transcript.jsonl", Source{Kind: SourceMain, Tool: ToolAgy, ProjectDir: ToolAgy, SessionID: "c1"}, true},
		"subagent":        {"/c1/.system_generated/subagents/s1.json", Source{Kind: SourceSubagentMeta, Tool: ToolAgy, ProjectDir: ToolAgy, SessionID: "c1", AgentID: "s1"}, true},
		"full transcript": {"/c1/.system_generated/logs/transcript_full.jsonl", Source{}, false},
		"step output":     {"/c1/.system_generated/steps/3/output.txt", Source{}, false},
		"nameless":        {"/c1/.system_generated/subagents/.json", Source{}, false},
		"outside":         {"/../.system_generated/logs/transcript.jsonl", Source{}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := ClassifyAgySource(agyRoot, agyRoot+tt.path)
			if ok != tt.ok || got != tt.want {
				t.Errorf("ClassifyAgySource() = %+v, %v, want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestIsAgyDirWatchedSkipsStepOutput(t *testing.T) {
	watched := []string{"", "/c1", "/c1/.system_generated", "/c1/.system_generated/logs", "/c1/.system_generated/subagents"}
	skipped := []string{"/c1/scratch", "/c1/.system_generated/steps", "/c1/.system_generated/messages", "/c1/.system_generated/logs/chunks"}
	for _, dir := range watched {
		if !IsAgyDirWatched(agyRoot, agyRoot+dir) {
			t.Errorf("%q is not watched", dir)
		}
	}
	for _, dir := range skipped {
		if IsAgyDirWatched(agyRoot, agyRoot+dir) {
			t.Errorf("%q is watched", dir)
		}
	}
}

func agyAgent(t *testing.T, lines ...string) *Agent {
	t.Helper()
	agent := NewAgent(Source{Kind: SourceMain, Tool: ToolAgy, ProjectDir: ToolAgy, SessionID: "c1"})
	for _, line := range lines {
		entry, ok := ParseEntry([]byte(line))
		if !ok {
			t.Fatalf("ParseEntry(%s) was rejected", line)
		}
		agent.ApplyEntry(entry)
	}
	return agent
}

const (
	agyPrompt = `{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","status":"DONE","created_at":"2026-12-24T10:00:00Z","content":"<USER_REQUEST>\nfix it\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nx\n</ADDITIONAL_METADATA>"}`
	agyCalls  = `{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-24T10:00:05Z","model":"gemini-4-neon-medium","input_tokens":10,"cache_read_tokens":100,"output_tokens":5,"tool_calls":[{"name":"read_file","args":{"Path":"\"/w/a.go\"","StartLine":"1"}},{"name":"run_command","args":{"CommandLine":"\"cd /w/wt \u0026\u0026 go test ./...\"","toolSummary":"\"Run tests\""}}]}`
	agyRead   = `{"step_index":3,"source":"MODEL","type":"GENERIC","status":"DONE","created_at":"2026-12-24T10:00:05Z","content":"Created At: 2026-12-24T17:00:05+07:00\nCompleted At: 2026-12-24T17:00:06+07:00\npackage a"}`
	agyTests  = `{"step_index":4,"source":"MODEL","type":"RUN_COMMAND","status":"DONE","exit_code":1,"created_at":"2026-12-24T10:00:06Z","content":"Created At: 2026-12-24T17:00:06+07:00\nCompleted At: 2026-12-24T17:20:00+07:00\nFAIL"}`
	agyAnswer = `{"step_index":5,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-24T10:20:01Z","model":"gemini-4-neon-medium","output_tokens":7,"content":"Done"}`
)

func TestAgyTurnShowsTheRunningTool(t *testing.T) {
	agent := agyAgent(t, agyPrompt, agyCalls, agyRead)

	activity := agent.Activity()
	if activity.Kind != ActivityTesting || activity.Detail != "Run tests" {
		t.Errorf("activity = %+v", activity)
	}
	if agent.Status(at("2026-12-24T10:15:00Z")) != StatusRunning {
		t.Error("agent with an open command is not running")
	}
	if agent.Cwd != "/w/wt" || agent.Model != "gemini-4-neon-medium" || ModelFamily(agent.Model) != FamilyGemini {
		t.Errorf("cwd %q, model %q", agent.Cwd, agent.Model)
	}
	if agent.Tool != ToolAgy || agent.Messages[0].Text != "fix it" || agent.Messages[1].Result != "package a" || agent.Messages[1].Text != "/w/a.go" {
		t.Errorf("tool %q, messages %+v", agent.Tool, agent.Messages)
	}
}

func TestAgyAnswerEndsTheTurn(t *testing.T) {
	agent := agyAgent(t, agyPrompt, agyCalls, agyRead, agyTests, agyAnswer)

	if got := agent.Activity().Kind; got != ActivityReplied {
		t.Errorf("activity = %q", got)
	}
	if agent.Status(at("2026-12-24T10:30:00Z")) != StatusFinished {
		t.Error("answered agent still runs")
	}
	if failed := agent.Messages[2]; !failed.IsError || failed.Result != "FAIL" {
		t.Errorf("failed command = %+v", failed)
	}
	if got := agent.TotalTokens(); got != (TokenUsage{Input: 10, Output: 12, CacheRead: 100}) {
		t.Errorf("tokens = %+v", got)
	}
}

func TestAgyResultCountsAsActivityWhenItCompletes(t *testing.T) {
	agent := agyAgent(t, agyPrompt, agyCalls, agyRead, agyTests)

	if !agent.LastActivity.Equal(at("2026-12-24T10:20:00Z")) || agent.Activity().Kind != ActivityThinking {
		t.Errorf("last activity %v, %+v", agent.LastActivity, agent.Activity())
	}
}

func TestAgySystemRecords(t *testing.T) {
	message := `{"step_index":1,"source":"SYSTEM","type":"SYSTEM_MESSAGE","status":"DONE","created_at":"2026-12-24T10:00:00Z","content":"Not sent by the user.\n\n<SYSTEM_MESSAGE>\n[Message] timestamp=x sender=y content=Review this\n</SYSTEM_MESSAGE>"}`
	agent := agyAgent(t, message, agyCalls,
		`{"step_index":6,"source":"SYSTEM","type":"CHECKPOINT","status":"DONE","created_at":"2026-12-24T10:01:00Z","output_tokens":3,"content":"summary"}`)
	if len(agent.Messages) != 3 || agent.Messages[0].Text != "Review this" {
		t.Errorf("messages = %+v", agent.Messages)
	}
	if got := agent.Tokens["gemini-4-neon-medium"].Output; got != 8 {
		t.Errorf("checkpoint tokens were not added to the model in use: %d", got)
	}
	entry, _ := ParseEntry([]byte(`{"step_index":7,"source":"SYSTEM","type":"ERROR_MESSAGE","status":"DONE"}`))
	agent.ApplyEntry(entry)
	if agent.Activity().Kind != ActivityReplied {
		t.Errorf("activity after an error = %+v", agent.Activity())
	}
	if _, ok := ParseEntry([]byte(`{"step_index":8,"source":"SYSTEM","type":"SOMETHING"}`)); ok {
		t.Error("unknown system record was accepted")
	}
	if _, ok := ParseEntry([]byte(`{"step_index":9,"content":{}}`)); ok {
		t.Error("malformed record was accepted")
	}
}

func TestAgyWorkingDir(t *testing.T) {
	tests := map[string]struct {
		args map[string]string
		want string
	}{
		"quoted":   {map[string]string{"command": `cd "/w/my app" && ls`}, "/w/my app"},
		"argument": {map[string]string{"command": "ls", "Cwd": "/w/b/"}, "/w/b"},
		"relative": {map[string]string{"command": "cd src && ls"}, ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := agyWorkingDir(agyRunCommand, tt.args); got != tt.want {
				t.Errorf("agyWorkingDir() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseAgyMeta(t *testing.T) {
	meta, err := ParseMeta([]byte(`{"conversationId":"s1","subagentDescriptor":{"typeName":"research","role":"Auditor"},"workspaceUris":["https://x/y","file:///w/my%20app"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if meta != (SubagentMeta{AgentType: "research", Description: "Auditor", Workspace: "/w/my app"}) {
		t.Errorf("meta = %+v", meta)
	}
	agent := agyAgent(t, agyPrompt)
	agent.AttachTo("parent")
	agent.ApplyMeta(meta)
	if agent.Kind != KindSubagent || agent.ParentID != "parent" || agent.Project != "my app" || agent.Cwd != "/w/my app" {
		t.Errorf("agent = %+v", agent)
	}
}

func at(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return parsed
}
