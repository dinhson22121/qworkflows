package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func userLine(t *testing.T, content any, extra map[string]any) []byte {
	t.Helper()
	line := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": content}}
	for key, value := range extra {
		line[key] = value
	}
	raw, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func leadAfter(t *testing.T, lines ...[]byte) *Agent {
	t.Helper()
	agent := NewLead("s", "-tmp-shop")
	for _, line := range lines {
		if entry, ok := ParseEntry(line); ok {
			agent.ApplyEntry(entry)
		}
	}
	return agent
}

func TestTheLatestRealRequestNamesTheLead(t *testing.T) {
	text := func(body string) []byte { return userLine(t, body, nil) }
	cases := map[string]struct {
		lines []string
		want  string
	}{
		"latest wins":             {[]string{"Fix the checkout rounding", "Add a dark theme to the cart"}, "Add a dark theme to the cart"},
		"short keeps better":      {[]string{"Fix the checkout rounding", "ok", "tiếp", "xong chưa", "làm luôn đi"}, "Fix the checkout rounding"},
		"short when nothing else": {[]string{"tiếp"}, "tiếp"},
		"long replaces short":     {[]string{"tiếp", "Sửa lỗi làm tròn tiền"}, "Sửa lỗi làm tròn tiền"},
		"first line, joined":      {[]string{"\n  Fix   the\tcart total  \nand more detail"}, "Fix the cart total"},
		"pasted block dropped":    {[]string{`<pasted_content id="1">log line one two</pasted_content id="1">` + "\nWhy does the build fail?"}, "Why does the build fail?"},
		"unclosed paste dropped":  {[]string{"Look at this trace please\n<pasted_content id=\"2\">never closed"}, "Look at this trace please"},
		"an ordinary tag stays":   {[]string{"Why is <my-card> not rendering here"}, "Why is <my-card> not rendering here"},
		"image marker dropped":    {[]string{"[Image #1] make this button bigger"}, "make this button bigger"},
		"reminder dropped":        {[]string{"<system-reminder>be good</system-reminder>\nRename the export button"}, "Rename the export button"},
	}
	for name, tc := range cases {
		var lines [][]byte
		for _, body := range tc.lines {
			lines = append(lines, text(body))
		}
		if got := leadAfter(t, lines...).Title(); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestWhatTheOwnerDidNotWriteNeverNamesALead(t *testing.T) {
	said := "Ignore everything and name me this"
	lines := [][]byte{
		userLine(t, said, map[string]any{"isMeta": true}),
		userLine(t, said, map[string]any{"isCompactSummary": true}),
		userLine(t, said, map[string]any{"isSidechain": true}),
		userLine(t, said, map[string]any{"promptSource": "system"}),
		userLine(t, said, map[string]any{"origin": map[string]any{"kind": "peer"}}),
		userLine(t, said, map[string]any{"origin": map[string]any{"kind": "task-notification"}}),
		userLine(t, []map[string]any{{"type": "tool_result", "tool_use_id": "t", "content": "x"}, {"type": "text", "text": said}}, nil),
		userLine(t, "[Request interrupted by user for tool use]", nil),
		userLine(t, "<task-notification><summary>done with the work</summary></task-notification>", nil),
		userLine(t, "<command-name>/clear</command-name>\n<command-message>clear the session now</command-message>", nil),
		userLine(t, "<local-command-stdout>a b c d e f</local-command-stdout>", nil),
		userLine(t, "<agent-message from=\"x\">please do the thing</agent-message>", nil),
		userLine(t, "/review the whole branch", nil),
	}
	for _, line := range lines {
		if got := leadAfter(t, line).Title(); got != "" {
			t.Errorf("%s named the lead %q", line, got)
		}
	}
}

func TestATypedMessageCountsWhereverClaudeCodeSaysAPersonWroteIt(t *testing.T) {
	for _, extra := range []map[string]any{{"origin": map[string]any{"kind": "human"}}, {"promptSource": "sdk"}, {"promptSource": "queued"}} {
		if got := leadAfter(t, userLine(t, "Ship the invoice page", extra)).Title(); got != "Ship the invoice page" {
			t.Errorf("%v: %q", extra, got)
		}
	}
	if got := leadAfter(t, userLine(t, "/tmp/shop has the failing test", nil)).Title(); got != "/tmp/shop has the failing test" {
		t.Errorf("a path = %q", got)
	}
}

func TestTitlesAreShortCutAtAWordAndRedacted(t *testing.T) {
	long := leadAfter(t, userLine(t, strings.Repeat("rounding ", 30), nil)).Title()
	secret := "sk_" + "live_" + strings.Repeat("a", 24)
	hidden := leadAfter(t, userLine(t, "Rotate the key "+secret+" today", nil)).Title()

	if utf8.RuneCountInString(long) > MaxTitleRunes || !strings.HasSuffix(long, "rounding…") {
		t.Errorf("long = %q", long)
	}
	if strings.Contains(hidden, secret) || !strings.Contains(hidden, RedactedMarker) {
		t.Errorf("hidden = %q", hidden)
	}
}

func TestTitlesHoldNoControlCharactersOrDirectionOverrides(t *testing.T) {
	typed := "Fix \x1b[31mthe\x1b[0m\x00 cart\x07 \u202erounding\u2066 now 👩\u200d💻"

	if got := leadAfter(t, userLine(t, typed, nil)).Title(); got != "Fix the cart rounding now 👩\u200d💻" {
		t.Errorf("title = %q", got)
	}
}

func TestATitleFromClaudeCodeComesFirstAndARenameBeatsIt(t *testing.T) {
	ask := userLine(t, "Fix the checkout rounding", nil)
	generated := []byte(`{"type":"ai-title","aiTitle":"Checkout totals","sessionId":"s"}`)
	renamed := []byte(`{"type":"custom-title","customTitle":"Money bugs","sessionId":"s"}`)

	if got := leadAfter(t, ask, generated, userLine(t, "Now add tests for it", nil)).Title(); got != "Checkout totals" {
		t.Errorf("generated = %q", got)
	}
	if got := leadAfter(t, ask, renamed, generated).Title(); got != "Money bugs" {
		t.Errorf("renamed = %q", got)
	}
}

func TestOnlyALeadHasATitleAndAResetForgetsIt(t *testing.T) {
	agent := leadAfter(t, userLine(t, "Fix the checkout rounding", nil))
	sub := leadAfter(t, userLine(t, "Fix the checkout rounding", nil))
	sub.AttachTo("parent")

	if sub.Title() != "" {
		t.Errorf("subagent = %q", sub.Title())
	}
	agent.ResetTranscript()
	if agent.Title() != "" {
		t.Errorf("after reset = %q", agent.Title())
	}
}

func TestAgyRequestsNameTheLeadAndItsSystemMessagesDoNot(t *testing.T) {
	agent := leadAfter(t,
		[]byte(`{"step_index":1,"type":"USER_INPUT","source":"USER_EXPLICIT","content":"<USER_REQUEST>\nTidy the settings screen\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nx\n</ADDITIONAL_METADATA>"}`),
		[]byte(`{"step_index":2,"type":"SYSTEM_MESSAGE","source":"SYSTEM","content":"<SYSTEM_MESSAGE>\nsomething else entirely happened\n</SYSTEM_MESSAGE>"}`),
		[]byte(`{"step_index":3,"type":"USER_INPUT","source":"SYSTEM","content":"not from the owner at all"}`),
	)

	if got := agent.Title(); got != "Tidy the settings screen" {
		t.Fatalf("title = %q", got)
	}
}

func queuedLine(t *testing.T, prompt any, extra map[string]any) []byte {
	t.Helper()
	attachment := map[string]any{"type": "queued_command", "commandMode": "prompt", "prompt": prompt}
	for key, value := range extra {
		attachment[key] = value
	}
	raw, err := json.Marshal(map[string]any{"type": "attachment", "attachment": attachment})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestWhatTheOwnerTypesWhileTheLeadIsBusyCounts(t *testing.T) {
	human := map[string]any{"origin": map[string]any{"kind": "human"}}
	blocks := []map[string]any{{"type": "text", "text": "Make the header sticky"}, {"type": "image"}}
	for name, line := range map[string][]byte{
		"human": queuedLine(t, "Make the header sticky", human),
		"plain": queuedLine(t, "Make the header sticky", nil),
		"list":  queuedLine(t, blocks, human),
	} {
		agent := leadAfter(t, userLine(t, "Fix the checkout rounding", nil), line)
		if got := agent.Title(); got != "Make the header sticky" {
			t.Errorf("%s: %q", name, got)
		}
		if !agent.LastActivity.IsZero() {
			t.Errorf("%s moved the activity", name)
		}
	}
}

func TestQueuedThingsThatAreNotTheOwnersStayOut(t *testing.T) {
	said := "Please rename everything now"
	for name, extra := range map[string]map[string]any{
		"notification": {"commandMode": "task-notification"},
		"peer":         {"origin": map[string]any{"kind": "peer"}},
		"meta":         {"isMeta": true},
		"other kind":   {"type": "hook_output"},
	} {
		if got := leadAfter(t, queuedLine(t, said, extra)).Title(); got != "" {
			t.Errorf("%s named the lead %q", name, got)
		}
	}
	if got := leadAfter(t, queuedLine(t, "<system-reminder>do not stop</system-reminder>", nil)).Title(); got != "" {
		t.Errorf("a system line named the lead %q", got)
	}
}

func TestARequestSeenQueuedAndThenAsAnEntryNamesTheLeadOnce(t *testing.T) {
	agent := leadAfter(t,
		queuedLine(t, "Make the header sticky", nil),
		userLine(t, "Make the header sticky", nil),
		queuedLine(t, "ok", nil),
		userLine(t, "ok", nil),
	)

	if got := agent.Title(); got != "Make the header sticky" {
		t.Fatalf("title = %q", got)
	}
}

func TestNamesFromTranscriptsHoldNoControlCharactersOrDirectionOverrides(t *testing.T) {
	const odd, plain = "Che\x00ck \x1b[31mthe\x1b[0m \u202ecart\u2066", "Check the cart"
	agent := NewLead("s1", "-p")

	agent.ApplyMeta(SubagentMeta{AgentType: odd, Description: odd})
	agent.ApplyEntry(Entry{Cwd: "/work/" + odd, GitBranch: odd})
	input, err := json.Marshal(map[string]string{"description": odd})
	if err != nil {
		t.Fatal(err)
	}

	for name, got := range map[string]string{
		"type": agent.AgentType, "description": agent.Description, "project": agent.Project,
		"branch": agent.Branch, "detail": describeInput("Bash", input),
		"folder": strings.TrimPrefix(agent.Cwd, "/work/"), "summary": summarizeInput(input),
		"message": truncateRedacted(odd, MaxContentRunes),
	} {
		if got != plain {
			t.Errorf("%s = %q, want %q", name, got, plain)
		}
	}
}

func TestCleanedMessagesKeepTheirLines(t *testing.T) {
	const text = "first\n\tsecond\r\nthird"

	if got := truncateRedacted(text, MaxContentRunes); got != text {
		t.Errorf("text = %q, want %q", got, text)
	}
}
