package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAgentSnapshotRoundTripPreservesEveryFieldAndNoSecrets(t *testing.T) {
	secret := "sk-" + "live-" + strings.Repeat("Z", 24)
	lines := [][]byte{
		[]byte(`{"type":"progress","timestamp":"2026-12-24T23:55:00Z","data":{"output":"ignored ` + secret + `"}}`),
		[]byte(`{"type":"user","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-24T23:58:00Z","message":{"role":"user","content":"run with ` + secret + `"}}`),
		[]byte(`{"type":"assistant","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-24T23:59:00Z","message":{"id":"m1","model":"claude-sonnet-5-5","stop_reason":"tool_use","content":[{"type":"tool_use","id":"tu1","name":"Bash","input":{"command":"curl -u admin:` + secret + ` https://x"}}],"usage":{"input_tokens":500,"output_tokens":100,"cache_read_input_tokens":50}}}`),
		[]byte(`{"type":"user","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-25T00:02:00Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tu1","is_error":true,"content":"failed ` + secret + `"}]}}`),
		[]byte(`{"type":"assistant","cwd":"/Users/dev/proj","gitBranch":"feat/` + secret + `","timestamp":"2026-12-25T00:03:00Z","message":{"id":"m2","model":"claude-opus-5-6","stop_reason":"end_turn","content":[{"type":"text","text":"done ` + secret + `"}],"usage":{"input_tokens":800,"output_tokens":200}}}`),
	}

	full := NewLead("sess-1", "-Users-dev-proj")
	full.TranscriptPath = "/tmp/sess-1.jsonl"
	for _, line := range lines {
		if e, ok := ParseEntry(line); ok {
			full.ApplyEntry(e)
		}
	}
	full.CompactMessages()

	summary := NewLead("sess-1", "-Users-dev-proj")
	summary.TranscriptPath = "/tmp/sess-1.jsonl"
	for _, line := range lines {
		if e, ok := ParseEntrySummary(line); ok {
			summary.ApplyEntry(e)
		}
	}
	summary.CompactMessages()

	snap := full.Snapshot()
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("snapshot leaked secret: %s", string(raw))
	}

	var decoded AgentSnapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	restored := RestoreAgent(decoded)

	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	for _, pair := range []struct {
		name string
		got  *Agent
	}{
		{"summary-parse", summary},
		{"restored-snapshot", restored},
	} {
		g := pair.got
		if g.ID != full.ID || g.Project != full.Project || g.Branch != full.Branch || g.Model != full.Model {
			t.Fatalf("%s identity mismatch: got=%+v want=%+v", pair.name, g, full)
		}
		if !g.FirstSeen.Equal(full.FirstSeen) || !g.LastActivity.Equal(full.LastActivity) || !g.LastFailureAt.Equal(full.LastFailureAt) {
			t.Fatalf("%s timestamps mismatch", pair.name)
		}
		if g.TotalTokens() != full.TotalTokens() || g.IsPartial() != full.IsPartial() || g.LastSeq() != full.LastSeq() {
			t.Fatalf("%s totals/seq mismatch: got=%+v/%v/%d want=%+v/%v/%d", pair.name, g.TotalTokens(), g.IsPartial(), g.LastSeq(), full.TotalTokens(), full.IsPartial(), full.LastSeq())
		}
		if g.Status(now) != full.Status(now) || g.Activity() != full.Activity() {
			t.Fatalf("%s status/activity mismatch: got=%v/%+v want=%v/%+v", pair.name, g.Status(now), g.Activity(), full.Status(now), full.Activity())
		}
		gotDays := g.UsageByLocalDay(time.UTC)
		wantDays := full.UsageByLocalDay(time.UTC)
		if len(gotDays) != len(wantDays) {
			t.Fatalf("%s usageByDay len=%d want=%d", pair.name, len(gotDays), len(wantDays))
		}
	}
}
