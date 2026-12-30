package infrastructure

import (
	"testing"
)

func TestParseLineMarksSubagentLines(t *testing.T) {
	tests := []struct {
		name string
		line string
		want []bool
	}{
		{
			name: "subagent stream delta",
			line: `{"type":"stream_event","parent_tool_use_id":"toolu_1","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"x"}}}`,
			want: []bool{true},
		},
		{
			name: "subagent assistant text",
			line: `{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"id":"m1","content":[{"type":"text","text":"hi"}]}}`,
			want: []bool{true},
		},
		{
			name: "subagent assistant tool use",
			line: `{"type":"assistant","parent_tool_use_id":"toolu_1","message":{"id":"m2","content":[{"type":"tool_use","id":"tu","name":"Read"}]}}`,
			want: []bool{true},
		},
		{
			name: "subagent tool result",
			line: `{"type":"user","parent_tool_use_id":"toolu_1","message":{"content":[{"type":"tool_result","tool_use_id":"tu","content":"ok"}]}}`,
			want: []bool{true},
		},
		{
			name: "lead assistant text has no parent",
			line: `{"type":"assistant","parent_tool_use_id":null,"message":{"id":"m3","content":[{"type":"text","text":"lead"}]}}`,
			want: []bool{false},
		},
		{
			name: "lead stream delta without the field",
			line: `{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"x"}}}`,
			want: []bool{false},
		},
		{
			name: "permission request of a subagent stays a permission request",
			line: `{"type":"control_request","request_id":"req-1","parent_tool_use_id":"toolu_1","request":{"subtype":"can_use_tool","tool_name":"Bash","tool_use_id":"tu","input":{}}}`,
			want: []bool{false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := parseLine([]byte(tt.line), newDedupeWindow())
			if len(events) != len(tt.want) {
				t.Fatalf("events = %+v, want %d", events, len(tt.want))
			}
			for i, ev := range events {
				if ev.FromSubagent != tt.want[i] {
					t.Fatalf("event %d FromSubagent = %v, want %v (%+v)", i, ev.FromSubagent, tt.want[i], ev)
				}
			}
		})
	}
}
