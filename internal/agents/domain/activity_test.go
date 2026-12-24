package domain

import (
	"fmt"
	"testing"
	"time"
)

var activityStart = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func applyLines(t *testing.T, agent *Agent, lines ...string) {
	t.Helper()
	for index, line := range lines {
		stamped := fmt.Sprintf(line, activityStart.Add(time.Duration(index)*time.Second).Format(time.RFC3339))
		entry, ok := ParseEntry([]byte(stamped))
		if !ok {
			t.Fatalf("line %d does not parse: %s", index, stamped)
		}
		agent.ApplyEntry(entry)
	}
}

const (
	askLine       = `{"type":"user","timestamp":"%s","message":{"content":"please fix it"}}`
	bashLine      = `{"type":"assistant","timestamp":"%s","message":{"id":"m1","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"go test ./...","description":"Run the tests"}}]}}`
	resultLine    = `{"type":"user","timestamp":"%s","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`
	replyLine     = `{"type":"assistant","timestamp":"%s","message":{"id":"m2","stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}`
	questionLine  = `{"type":"assistant","timestamp":"%s","message":{"id":"m3","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t2","name":"AskUserQuestion","input":{}}]}}`
	handbackLine  = `{"type":"assistant","timestamp":"%s","message":{"id":"m4","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"SubagentHandback","input":{}}]}}`
	interruptLine = `{"type":"user","timestamp":"%s","message":{"content":[{"type":"text","text":"[Request interrupted by user]"}]}}`
	reminderLine  = `{"type":"user","isMeta":true,"timestamp":"%s","message":{"content":"<system-reminder>note</system-reminder>"}}`
	commandLine   = `{"type":"user","timestamp":"%s","message":{"content":"<command-name>/compact</command-name>"}}`
)

func TestActivityFollowsTheTurn(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  Activity
	}{
		{name: "a new request is thinking", lines: []string{askLine}, want: Activity{Kind: ActivityThinking, Since: activityStart}},
		{name: "a running command", lines: []string{askLine, bashLine}, want: Activity{Kind: ActivityTesting, Detail: "Run the tests", Since: activityStart.Add(time.Second)}},
		{name: "thinking after the result", lines: []string{askLine, bashLine, resultLine}, want: Activity{Kind: ActivityThinking, Since: activityStart.Add(2 * time.Second)}},
		{name: "replied at the end of the turn", lines: []string{askLine, bashLine, resultLine, replyLine}, want: Activity{Kind: ActivityReplied, Since: activityStart.Add(3 * time.Second)}},
		{name: "a question waits for the user", lines: []string{askLine, questionLine}, want: Activity{Kind: ActivityWaiting, Detail: "AskUserQuestion", Since: activityStart.Add(time.Second)}},
		{name: "an interruption drops the running command", lines: []string{askLine, bashLine, interruptLine}, want: Activity{Kind: ActivityReplied, Since: activityStart.Add(2 * time.Second)}},
		{name: "a reminder does not start a turn", lines: []string{askLine, replyLine, reminderLine}, want: Activity{Kind: ActivityReplied, Since: activityStart.Add(2 * time.Second)}},
		{name: "a local command does not start a turn", lines: []string{askLine, replyLine, commandLine}, want: Activity{Kind: ActivityReplied, Since: activityStart.Add(2 * time.Second)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agent := NewLead("s", "p")
			applyLines(t, agent, tt.lines...)

			if got := agent.Activity(); got != tt.want {
				t.Errorf("Activity() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestStatusUsesTheTurnInsteadOfSilence(t *testing.T) {
	tests := []struct {
		name  string
		agent *Agent
		lines []string
		after time.Duration
		want  Status
	}{
		{name: "lead inside a long command", agent: NewLead("s", "p"), lines: []string{askLine, bashLine}, after: 20 * time.Minute, want: StatusRunning},
		{name: "command that never came back", agent: NewLead("s", "p"), lines: []string{askLine, bashLine}, after: time.Hour, want: StatusFinished},
		{name: "lead that thinks for long", agent: NewLead("s", "p"), lines: []string{askLine}, after: 10 * time.Minute, want: StatusRunning},
		{name: "lead just replied", agent: NewLead("s", "p"), lines: []string{askLine, replyLine}, after: time.Minute, want: StatusRunning},
		{name: "lead replied a while ago", agent: NewLead("s", "p"), lines: []string{askLine, replyLine}, after: 3 * time.Minute, want: StatusFinished},
		{name: "subagent that handed back", agent: NewSubagent("a", "s", "p"), lines: []string{askLine, handbackLine, resultLine}, after: 5 * time.Second, want: StatusFinished},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			applyLines(t, tt.agent, tt.lines...)

			if got := tt.agent.Status(activityStart.Add(tt.after)); got != tt.want {
				t.Errorf("Status() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReviewersReadingCodeAreReviewing(t *testing.T) {
	agent := NewSubagent("a", "s", "p")
	agent.AgentType = "code-reviewer"
	applyLines(t, agent, `{"type":"assistant","timestamp":"%s","message":{"id":"m","stop_reason":"tool_use","content":[{"type":"tool_use","id":"t","name":"Read","input":{"file_path":"/repo/internal/main.go"}}]}}`)

	if got := agent.Activity(); got.Kind != ActivityReviewing || got.Detail != "main.go" {
		t.Errorf("Activity() = %+v, want reviewing main.go", got)
	}
}

func TestClassifyTool(t *testing.T) {
	tests := []struct {
		tool, command string
		want          ActivityKind
	}{
		{"Read", "", ActivityReading},
		{"Edit", "", ActivityEditing},
		{"WebSearch", "", ActivityWeb},
		{"Agent", "", ActivityDelegating},
		{"mcp__atlassian__createJiraIssue", "", ActivityTool},
		{"Bash", "cd repo && FOO=1 go test ./... 2>&1 | tail", ActivityTesting},
		{"Bash", "cd repo; cargo build --release", ActivityBuilding},
		{"Bash", "git add . && git commit -m 'run go test; later'", ActivityVersioning},
		{"Bash", "grep -n 'a|b' file.go | head -3", ActivityReading},
		{"Bash", "ls -la ~/x 2>&1 | head; cat a.json 2>/dev/null", ActivityReading},
		{"Bash", "/usr/bin/curl -s http://x", ActivityWeb},
		{"Bash", "cat > note.md <<'E'\ngo test\nE\nls", ActivityReading},
		{"Bash", "python3 script.py", ActivityRunning},
		{"Bash", "sleep 5", ActivityRunning},
		{"Bash", "", ActivityRunning},
	}
	for _, tt := range tests {
		t.Run(tt.tool+" "+tt.command, func(t *testing.T) {
			if got := classifyTool(tt.tool, tt.command); got != tt.want {
				t.Errorf("classifyTool() = %q, want %q", got, tt.want)
			}
		})
	}
}
