package infrastructure

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

func TestParseLineMapsProtocolLines(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantOK   bool
		wantKind application.ProcessEventKind
		check    func(t *testing.T, ev application.ProcessEvent)
	}{
		{
			name:     "system init carries session id",
			line:     `{"type":"system","subtype":"init","session_id":"s-1"}`,
			wantOK:   true,
			wantKind: application.ProcInit,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.SessionID != "s-1" {
					t.Fatalf("SessionID = %q", ev.SessionID)
				}
			},
		},
		{
			name:     "answer to initialize means ready",
			line:     `{"type":"control_response","response":{"subtype":"success","request_id":"qworkflows-initialize"}}`,
			wantOK:   true,
			wantKind: application.ProcReady,
		},
		{
			name:     "failed initialize is an error",
			line:     `{"type":"control_response","response":{"subtype":"error","request_id":"qworkflows-initialize","error":"no"}}`,
			wantOK:   true,
			wantKind: application.ProcError,
		},
		{name: "other control response is ignored", line: `{"type":"control_response","response":{"subtype":"success","request_id":"x"}}`, wantOK: false},
		{
			name:   "system status is ignored",
			line:   `{"type":"system","subtype":"status"}`,
			wantOK: false,
		},
		{
			name:     "text delta is emitted",
			line:     `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hel"}}}`,
			wantOK:   true,
			wantKind: application.ProcTextDelta,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.Text != "hel" {
					t.Fatalf("Text = %q", ev.Text)
				}
			},
		},
		{
			name:   "thinking delta is ignored",
			line:   `{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hmm"}}}`,
			wantOK: false,
		},
		{
			name:   "other stream event is ignored",
			line:   `{"type":"stream_event","event":{"type":"message_start"}}`,
			wantOK: false,
		},
		{
			name:   "stream event without event payload is ignored",
			line:   `{"type":"stream_event"}`,
			wantOK: false,
		},
		{
			name:     "assistant text block",
			line:     `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"hi alice"}]}}`,
			wantOK:   true,
			wantKind: application.ProcAssistantText,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.Text != "hi alice" {
					t.Fatalf("Text = %q", ev.Text)
				}
			},
		},
		{
			name:   "assistant thinking block is ignored",
			line:   `{"type":"assistant","message":{"id":"m1","content":[{"type":"thinking","thinking":"secret plan"}]}}`,
			wantOK: false,
		},
		{
			name:     "assistant tool_use block",
			line:     `{"type":"assistant","message":{"id":"m2","content":[{"type":"tool_use","id":"toolu_1","name":"Write","input":{"file_path":"/tmp/x"}}]}}`,
			wantOK:   true,
			wantKind: application.ProcToolUse,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.ToolName != "Write" || ev.ToolUseID != "toolu_1" || ev.Input["file_path"] != "/tmp/x" {
					t.Fatalf("unexpected tool use: %+v", ev)
				}
			},
		},
		{
			name:     "tool_result with string content",
			line:     `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"done","is_error":false}]}}`,
			wantOK:   true,
			wantKind: application.ProcToolResult,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.ToolUseID != "toolu_1" || ev.Text != "done" || ev.IsError {
					t.Fatalf("unexpected tool result: %+v", ev)
				}
			},
		},
		{
			name:     "tool_result with array content keeps only text parts",
			line:     `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_2","content":[{"type":"text","text":"line one"},{"type":"image","source":"x"},{"type":"text","text":"line two"}],"is_error":true}]}}`,
			wantOK:   true,
			wantKind: application.ProcToolResult,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.Text != "line one\nline two" || !ev.IsError {
					t.Fatalf("unexpected tool result: %+v", ev)
				}
			},
		},
		{
			name:     "tool_result with empty content",
			line:     `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_3"}]}}`,
			wantOK:   true,
			wantKind: application.ProcToolResult,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.Text != "" {
					t.Fatalf("Text = %q", ev.Text)
				}
			},
		},
		{
			name:   "user prompt with string content is ignored",
			line:   `{"type":"user","message":{"role":"user","content":"hello"}}`,
			wantOK: false,
		},
		{
			name:   "assistant text block is not a user tool result",
			line:   `{"type":"user","message":{"content":[{"type":"text","text":"sneaky"}]}}`,
			wantOK: false,
		},
		{
			name:   "tool_use block inside user line is ignored",
			line:   `{"type":"user","message":{"content":[{"type":"tool_use","id":"t","name":"Bash"}]}}`,
			wantOK: false,
		},
		{
			name:     "can_use_tool control request",
			line:     `{"type":"control_request","request_id":"req-1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"},"tool_use_id":"toolu_9"}}`,
			wantOK:   true,
			wantKind: application.ProcPermissionRequest,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.RequestID != "req-1" || ev.ToolName != "Bash" || ev.ToolUseID != "toolu_9" || ev.Input["command"] != "ls" {
					t.Fatalf("unexpected permission request: %+v", ev)
				}
			},
		},
		{
			name:   "control request with other subtype is ignored",
			line:   `{"type":"control_request","request_id":"req-2","request":{"subtype":"interrupt"}}`,
			wantOK: false,
		},
		{
			name:   "control request without request id is ignored",
			line:   `{"type":"control_request","request":{"subtype":"can_use_tool","tool_name":"Write"}}`,
			wantOK: false,
		},
		{
			name:     "result success",
			line:     `{"type":"result","subtype":"success","is_error":false}`,
			wantOK:   true,
			wantKind: application.ProcResult,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if ev.IsError {
					t.Fatal("IsError = true")
				}
			},
		},
		{
			name:     "result error",
			line:     `{"type":"result","subtype":"error_max_turns","is_error":true}`,
			wantOK:   true,
			wantKind: application.ProcResult,
			check: func(t *testing.T, ev application.ProcessEvent) {
				t.Helper()
				if !ev.IsError {
					t.Fatal("IsError = false")
				}
			},
		},
		{name: "rate limit event is ignored", line: `{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}`, wantOK: false},
		{name: "unknown type is ignored", line: `{"type":"something_new"}`, wantOK: false},
		{name: "malformed json is skipped", line: `{"type":"result"`, wantOK: false},
		{name: "non object json is skipped", line: `[1,2,3]`, wantOK: false},
		{name: "empty line is skipped", line: ``, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := parseLine([]byte(tt.line), nil)
			if ok := len(events) > 0; ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (events %+v)", ok, tt.wantOK, events)
			}
			if !tt.wantOK {
				return
			}
			ev := events[0]
			if ev.Kind != tt.wantKind {
				t.Fatalf("Kind = %q, want %q", ev.Kind, tt.wantKind)
			}
			if tt.check != nil {
				tt.check(t, ev)
			}
		})
	}
}

func TestParseLineTruncatesToolResultToRunes(t *testing.T) {
	long := strings.Repeat("é", maxToolResultRunes+10)
	line := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t","content":"` + long + `"}]}}`

	events := parseLine([]byte(line), nil)

	if len(events) != 1 {
		t.Fatalf("events = %+v, want one tool result", events)
	}
	if got := len([]rune(events[0].Text)); got != maxToolResultRunes {
		t.Fatalf("rune length = %d, want %d", got, maxToolResultRunes)
	}
}

func TestParseLineKeepsShortToolResultIntact(t *testing.T) {
	events := parseLine([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t","content":"short"}]}}`), nil)

	if len(events) != 1 || events[0].Text != "short" {
		t.Fatalf("got %+v", events)
	}
}

func TestParseLineSkipsThinkingAndKeepsMappableBlocksInOrder(t *testing.T) {
	line := `{"type":"assistant","message":{"id":"m","content":[{"type":"thinking","thinking":"x"},{"type":"text","text":"first"},{"type":"text","text":"second"}]}}`

	events := parseLine([]byte(line), nil)

	want := []application.ProcessEvent{
		{Kind: application.ProcAssistantText, Text: "first"},
		{Kind: application.ProcAssistantText, Text: "second"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %+v, want %+v", events, want)
	}
}

func TestParseLineEmitsEveryToolUseBlockInOrder(t *testing.T) {
	line := `{"type":"assistant","message":{"content":[` +
		`{"type":"text","text":"working"},` +
		`{"type":"tool_use","id":"toolu_a","name":"Write","input":{"file_path":"/a"}},` +
		`{"type":"tool_use","id":"toolu_b","name":"Bash","input":{"command":"ls"}},` +
		`{"type":"tool_use","id":"toolu_c","name":"Read","input":{"file_path":"/c"}}]}}`

	events := parseLine([]byte(line), nil)

	wantIDs := []string{"", "toolu_a", "toolu_b", "toolu_c"}
	if len(events) != len(wantIDs) {
		t.Fatalf("events = %+v, want %d", events, len(wantIDs))
	}
	for i, id := range wantIDs[1:] {
		if events[i+1].Kind != application.ProcToolUse || events[i+1].ToolUseID != id {
			t.Fatalf("event[%d] = %+v, want tool use %s", i+1, events[i+1], id)
		}
	}
	if events[1].ToolName != "Write" || events[3].ToolName != "Read" {
		t.Fatalf("tool names = %q, %q", events[1].ToolName, events[3].ToolName)
	}
}

func TestParseLineEmitsEveryToolResultBlockInOrder(t *testing.T) {
	line := `{"type":"user","message":{"content":[` +
		`{"type":"tool_result","tool_use_id":"toolu_a","content":"done","is_error":false},` +
		`{"type":"tool_result","tool_use_id":"toolu_b","content":[{"type":"text","text":"boom"}],"is_error":true},` +
		`{"type":"tool_result","tool_use_id":"toolu_c","content":"ok"}]}}`

	events := parseLine([]byte(line), nil)

	want := []application.ProcessEvent{
		{Kind: application.ProcToolResult, ToolUseID: "toolu_a", Text: "done"},
		{Kind: application.ProcToolResult, ToolUseID: "toolu_b", Text: "boom", IsError: true},
		{Kind: application.ProcToolResult, ToolUseID: "toolu_c", Text: "ok"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %+v, want %+v", events, want)
	}
}

func TestTruncateRunesBoundaries(t *testing.T) {
	tests := []struct {
		in   string
		max  int
		want string
	}{
		{"", 3, ""},
		{"abc", 3, "abc"},
		{"abcd", 3, "abc"},
		{"ééé", 2, "éé"},
	}
	for _, tt := range tests {
		if got := truncateRunes(tt.in, tt.max); got != tt.want {
			t.Errorf("truncateRunes(%q, %d) = %q, want %q", tt.in, tt.max, got, tt.want)
		}
	}
}

func TestEncodeUserMessageProducesSingleJSONLine(t *testing.T) {
	line, err := encodeUserMessage("hi\nthere")

	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	want := map[string]any{
		"type":    "user",
		"message": map[string]any{"role": "user", "content": "hi\nthere"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if strings.Contains(string(line), "\n") {
		t.Fatal("encoded line must not contain raw newline")
	}
}

func TestEncodeAllowEchoesOriginalInput(t *testing.T) {
	original := map[string]any{"file_path": "/tmp/alice.txt", "content": "hi"}

	line, err := encodeAllow("req-7", original)

	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	want := map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": "req-7",
			"response": map[string]any{
				"behavior":     "allow",
				"updatedInput": map[string]any{"file_path": "/tmp/alice.txt", "content": "hi"},
			},
		},
	}
	assertJSONEquals(t, line, want)
}

func TestEncodeAllowNilInputBecomesEmptyObject(t *testing.T) {
	line, err := encodeAllow("req-8", nil)

	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(line), `"updatedInput":{}`) {
		t.Fatalf("updatedInput must be an object, got %s", line)
	}
}

func TestEncodeDenyCarriesMessage(t *testing.T) {
	line, err := encodeDeny("req-9", "not allowed")

	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	want := map[string]any{
		"type": "control_response",
		"response": map[string]any{
			"subtype":    "success",
			"request_id": "req-9",
			"response": map[string]any{
				"behavior": "deny",
				"message":  "not allowed",
			},
		},
	}
	assertJSONEquals(t, line, want)
}

func TestEncodeResponseDispatchesOnDecision(t *testing.T) {
	allowed, err := encodeResponse("r", true, "ignored", map[string]any{"a": "b"})
	if err != nil || !strings.Contains(string(allowed), `"behavior":"allow"`) {
		t.Fatalf("allow: %s err=%v", allowed, err)
	}
	denied, err := encodeResponse("r", false, "nope", nil)
	if err != nil || !strings.Contains(string(denied), `"behavior":"deny"`) || !strings.Contains(string(denied), `"message":"nope"`) {
		t.Fatalf("deny: %s err=%v", denied, err)
	}
}

func assertJSONEquals(t *testing.T, raw []byte, want map[string]any) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseLineDedupesRepeatedAssistantTextLine(t *testing.T) {
	line := `{"type":"assistant","message":{"id":"msg_1","content":[{"type":"text","text":"hello"}]}}`
	seen := map[string]struct{}{}

	first := parseLine([]byte(line), seen)
	second := parseLine([]byte(line), seen)

	want := []application.ProcessEvent{{Kind: application.ProcAssistantText, Text: "hello"}}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("first delivery = %+v, want %+v", first, want)
	}
	if len(second) != 0 {
		t.Fatalf("repeated delivery = %+v, want none", second)
	}
}

func TestParseLineKeepsDistinctTextBlocksOfSameMessage(t *testing.T) {
	seen := map[string]struct{}{}
	one := `{"type":"assistant","message":{"id":"msg_1","content":[{"type":"text","text":"one"}]}}`
	two := `{"type":"assistant","message":{"id":"msg_1","content":[{"type":"text","text":"two"}]}}`
	otherMessage := `{"type":"assistant","message":{"id":"msg_2","content":[{"type":"text","text":"one"}]}}`

	var got []application.ProcessEvent
	for _, line := range []string{one, two, otherMessage} {
		got = append(got, parseLine([]byte(line), seen)...)
	}

	want := []application.ProcessEvent{
		{Kind: application.ProcAssistantText, Text: "one"},
		{Kind: application.ProcAssistantText, Text: "two"},
		{Kind: application.ProcAssistantText, Text: "one"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
}
