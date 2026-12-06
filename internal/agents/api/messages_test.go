package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type messagesBody struct {
	Agent    agentJSON     `json:"agent"`
	Messages []messageJSON `json:"messages"`
}

func messagesDeps(messages ...domain.Message) Deps {
	return Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: testDetail(messages...)}}}
}

func TestMessagesEndpointRedactsTextAndResult(t *testing.T) {
	mux := newTestHandler(t, messagesDeps(domain.Message{
		Seq:       1,
		Role:      domain.RoleTool,
		Text:      "token " + testSecret,
		ToolName:  "Bash",
		Result:    "leaked " + testSecret,
		HasResult: true,
	}))

	rec := get(t, mux, "/api/agents/agent-1/messages")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	raw := rec.Body.String()
	if strings.Contains(raw, testSecret) {
		t.Fatalf("secret leaked in body: %s", raw)
	}
	var body messagesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Messages) != 1 || body.Messages[0].ToolName != "Bash" || !body.Messages[0].HasResult {
		t.Fatalf("messages = %+v", body.Messages)
	}
}

func TestMessagesEndpointHonoursAfterCursor(t *testing.T) {
	mux := newTestHandler(t, messagesDeps(
		domain.Message{Seq: 1, Role: domain.RoleUser, Text: "one"},
		domain.Message{Seq: 2, Role: domain.RoleAssistant, Text: "two"},
		domain.Message{Seq: 3, Role: domain.RoleAssistant, Text: "three"},
	))

	rec := get(t, mux, "/api/agents/agent-1/messages?after=1")

	var body messagesBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(body.Messages) != 2 || body.Messages[0].Seq != 2 || body.Messages[1].Seq != 3 {
		t.Fatalf("messages = %+v, want seqs 2 and 3", body.Messages)
	}
	if body.Agent.ID != testAgentID || body.Agent.TokensTotal != 1235 || body.Agent.Epoch != 3 || body.Agent.Team != domain.TeamQgate {
		t.Fatalf("agent = %+v", body.Agent)
	}
}

func TestMessagesEndpointReturnsEmptyArrayAndHeaders(t *testing.T) {
	mux := newTestHandler(t, messagesDeps())

	rec := get(t, mux, "/api/agents/agent-1/messages")

	if !strings.Contains(rec.Body.String(), `"messages":[]`) {
		t.Fatalf("body = %s, want empty messages array", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestMessagesEndpointRejectsBadRequests(t *testing.T) {
	tests := []struct {
		name   string
		target string
		want   int
	}{
		{name: "non numeric cursor", target: "/api/agents/agent-1/messages?after=abc", want: http.StatusBadRequest},
		{name: "negative cursor", target: "/api/agents/agent-1/messages?after=-1", want: http.StatusBadRequest},
		{name: "empty cursor", target: "/api/agents/agent-1/messages?after=", want: http.StatusBadRequest},
		{name: "unknown agent", target: "/api/agents/missing/messages", want: http.StatusNotFound},
		{name: "invalid agent id", target: "/api/agents/bad%20id/messages", want: http.StatusNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestHandler(t, messagesDeps())

			rec := get(t, mux, tc.target)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
