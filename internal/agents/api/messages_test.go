package api

import (
	"encoding/json"
	"net/http"
	"slices"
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

func manyMessages(count int) []domain.Message {
	messages := make([]domain.Message, 0, count)
	for seq := 1; seq <= count; seq++ {
		messages = append(messages, domain.Message{Seq: int64(seq), Role: domain.RoleUser, Text: "m"})
	}
	return messages
}

func seqsOf(messages []messageJSON) []int64 {
	seqs := make([]int64, 0, len(messages))
	for _, msg := range messages {
		seqs = append(seqs, msg.Seq)
	}
	return seqs
}

func TestMessagesEndpointLimitReturnsLatestAscending(t *testing.T) {
	tests := []struct {
		name      string
		target    string
		total     int
		wantCount int
		wantFirst int64
		wantLast  int64
	}{
		{name: "default limit is 500", target: "/api/agents/agent-1/messages", total: 600, wantCount: 500, wantFirst: 101, wantLast: 600},
		{name: "explicit limit keeps the tail", target: "/api/agents/agent-1/messages?limit=2", total: 10, wantCount: 2, wantFirst: 9, wantLast: 10},
		{name: "limit above max is clamped to 2000", target: "/api/agents/agent-1/messages?limit=5000", total: 2500, wantCount: 2000, wantFirst: 501, wantLast: 2500},
		{name: "limit above count returns all", target: "/api/agents/agent-1/messages?limit=50", total: 3, wantCount: 3, wantFirst: 1, wantLast: 3},
		{name: "cursor applies before limit", target: "/api/agents/agent-1/messages?after=5&limit=3", total: 10, wantCount: 3, wantFirst: 8, wantLast: 10},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestHandler(t, messagesDeps(manyMessages(tc.total)...))

			rec := get(t, mux, tc.target)

			var body messagesBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if len(body.Messages) != tc.wantCount {
				t.Fatalf("count = %d, want %d", len(body.Messages), tc.wantCount)
			}
			seqs := seqsOf(body.Messages)
			if seqs[0] != tc.wantFirst || seqs[len(seqs)-1] != tc.wantLast {
				t.Fatalf("seq range = %d..%d, want %d..%d", seqs[0], seqs[len(seqs)-1], tc.wantFirst, tc.wantLast)
			}
			if !slices.IsSorted(seqs) {
				t.Fatalf("seqs not ascending: %v", seqs)
			}
		})
	}
}

func TestMessagesEndpointRejectsInvalidLimit(t *testing.T) {
	tests := []struct {
		name   string
		target string
	}{
		{name: "zero limit", target: "/api/agents/agent-1/messages?limit=0"},
		{name: "negative limit", target: "/api/agents/agent-1/messages?limit=-4"},
		{name: "non numeric limit", target: "/api/agents/agent-1/messages?limit=many"},
		{name: "empty limit", target: "/api/agents/agent-1/messages?limit="},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mux := newTestHandler(t, messagesDeps())

			rec := get(t, mux, tc.target)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestMessagesEndpointRedactsAgentDescription(t *testing.T) {
	detail := testDetail()
	detail.Summary.Description = "deploy with " + testSecret
	mux := newTestHandler(t, Deps{Get: fakeGet{details: map[string]application.AgentDetail{testAgentID: detail}}})

	rec := get(t, mux, "/api/agents/agent-1/messages")

	if strings.Contains(rec.Body.String(), testSecret) {
		t.Fatalf("description secret leaked: %s", rec.Body.String())
	}
}
