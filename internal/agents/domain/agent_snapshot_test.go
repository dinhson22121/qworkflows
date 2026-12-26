package domain

import (
	"encoding/json"
	"reflect"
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

func TestAgentSnapshotCoversAllAgentFields(t *testing.T) {
	omittedReasons := map[string]string{
		"Tokens":            "derived from usageByMessage and unkeyedUsage",
		"Messages":          "compacted and loaded on demand from transcript",
		"MessagesCompacted": "derived from TranscriptPath on restore",
		"seenBlocks":        "cleared on compaction",
	}
	snapType := reflect.TypeOf(AgentSnapshot{})
	snapFields := map[string]bool{}
	for i := range snapType.NumField() {
		snapFields[strings.ToLower(snapType.Field(i).Name)] = true
	}
	agentType := reflect.TypeOf(Agent{})
	for i := range agentType.NumField() {
		name := agentType.Field(i).Name
		if _, allowed := omittedReasons[name]; allowed {
			continue
		}
		if !snapFields[strings.ToLower(name)] {
			t.Errorf("Agent field %q missing from AgentSnapshot", name)
		}
	}
}

func TestTitlesMatchAcrossFullSummaryAndSnapshotAndRedactSecrets(t *testing.T) {
	secret := "sk_" + "live_" + strings.Repeat("Q", 24)
	lines := [][]byte{
		[]byte(`{"type":"user","cwd":"/proj","timestamp":"2026-12-25T00:01:00Z","message":{"role":"user","content":"Implement a very long feature description with token ` + secret + ` across modules"}}`),
		[]byte(`{"type":"attachment","attachment":{"type":"queued_command","commandMode":"prompt","prompt":"Follow up with another long queued request containing ` + secret + `"}}`),
		[]byte(`{"type":"ai-title","aiTitle":"Auto title for ` + secret + ` work"}`),
		[]byte(`{"type":"custom-title","customTitle":"Renamed title for ` + secret + ` release"}`),
	}

	full := NewLead("sess-t", "-proj")
	summary := NewLead("sess-t", "-proj")
	for _, line := range lines {
		if e, ok := ParseEntry(line); ok {
			full.ApplyEntry(e)
		}
		if e, ok := ParseEntrySummary(line); ok {
			summary.ApplyEntry(e)
		}
	}
	raw, err := json.Marshal(full.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("snapshot leaked secret in title: %s", string(raw))
	}
	var decoded AgentSnapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	restored := RestoreAgent(decoded)
	if full.Title() == "" || summary.Title() != full.Title() || restored.Title() != full.Title() {
		t.Fatalf("titles mismatch: full=%q summary=%q restored=%q", full.Title(), summary.Title(), restored.Title())
	}
	if summary.request != full.request || restored.request != full.request || summary.sessionTitle != full.sessionTitle || restored.sessionTitle != full.sessionTitle || summary.renamed != full.renamed || restored.renamed != full.renamed || summary.requestSaysEnough != full.requestSaysEnough || restored.requestSaysEnough != full.requestSaysEnough {
		t.Fatalf("title state mismatch: full=(%q,%q,%v,%v) summary=(%q,%q,%v,%v) restored=(%q,%q,%v,%v)",
			full.sessionTitle, full.request, full.renamed, full.requestSaysEnough,
			summary.sessionTitle, summary.request, summary.renamed, summary.requestSaysEnough,
			restored.sessionTitle, restored.request, restored.renamed, restored.requestSaysEnough)
	}
}
