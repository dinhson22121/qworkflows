package infrastructure

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const stubPid = 1

func newReaderProcess() *cliProcess {
	return &cliProcess{
		events:  make(chan application.ProcessEvent, eventBufferSize),
		done:    make(chan struct{}),
		exited:  make(chan struct{}),
		pending: make(map[string]map[string]any),
	}
}

func drainEvents(t *testing.T, ch <-chan application.ProcessEvent) []application.ProcessEvent {
	t.Helper()
	var out []application.ProcessEvent
	timeout := time.After(eventTimeout)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-timeout:
			t.Fatal("events channel was not closed")
		}
	}
}

func TestReadLoopDedupesToolUseAndRemembersPermissionInput(t *testing.T) {
	toolUse := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Write","input":{"file_path":"/a"}}]}}`
	permission := `{"type":"control_request","request_id":"req-1","request":{"subtype":"can_use_tool","tool_name":"Write","input":{"file_path":"/a"},"tool_use_id":"toolu_1"}}`
	stream := toolUse + "\n" + toolUse + "\n" + permission + "\n"
	p := newReaderProcess()

	p.readLoop(nopReadCloser{strings.NewReader(stream)})

	events := drainEvents(t, p.events)
	kinds := kindsOf(events)
	want := []application.ProcessEventKind{application.ProcToolUse, application.ProcPermissionRequest, application.ProcExited}
	if !equalKinds(kinds, want) {
		t.Fatalf("kinds = %v, want %v", kinds, want)
	}
	if p.pending["req-1"]["file_path"] != "/a" {
		t.Fatalf("pending input not remembered: %v", p.pending)
	}
}

func TestReadLoopEmitsEveryToolBlockAndDedupesToolUseAcrossLines(t *testing.T) {
	multiUse := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"Write","input":{}},{"type":"tool_use","id":"toolu_2","name":"Read","input":{}}]}}`
	repeatUse := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_2","name":"Read","input":{}},{"type":"tool_use","id":"toolu_3","name":"Bash","input":{}}]}}`
	multiResult := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"a"},{"type":"tool_result","tool_use_id":"toolu_2","content":"b"}]}}`
	stream := multiUse + "\n" + repeatUse + "\n" + multiResult + "\n"
	p := newReaderProcess()

	p.readLoop(nopReadCloser{strings.NewReader(stream)})

	events := drainEvents(t, p.events)
	want := []application.ProcessEventKind{
		application.ProcToolUse, application.ProcToolUse,
		application.ProcToolUse,
		application.ProcToolResult, application.ProcToolResult,
		application.ProcExited,
	}
	if got := kindsOf(events); !equalKinds(got, want) {
		t.Fatalf("kinds = %v, want %v", got, want)
	}
	if events[2].ToolUseID != "toolu_3" {
		t.Fatalf("third tool use = %q, want toolu_3 after dedupe", events[2].ToolUseID)
	}
}

func TestReadLoopSkipsMalformedLinesBeforeOversizedLine(t *testing.T) {
	stream := "{broken\n" + `{"type":"result","is_error":false}` + "\n"
	p := newReaderProcess()

	p.readLoop(nopReadCloser{strings.NewReader(stream)})

	events := drainEvents(t, p.events)
	want := []application.ProcessEventKind{application.ProcResult, application.ProcExited}
	if !equalKinds(kindsOf(events), want) {
		t.Fatalf("kinds = %v, want %v", kindsOf(events), want)
	}
}

func TestReadLoopStopsLeadOnOversizedLineAndEmitsExit(t *testing.T) {
	oversized := `{"type":"noise","payload":"` + strings.Repeat("x", maxLineBytes+1) + `"}`
	stream := oversized + "\n" + `{"type":"result","is_error":false}` + "\n"
	killed := make(chan syscall.Signal, 4)
	p := newStoppableReaderProcess(killed)

	p.readLoop(nopReadCloser{strings.NewReader(stream)})

	events := drainEvents(t, p.events)
	want := []application.ProcessEventKind{application.ProcError, application.ProcExited}
	if !equalKinds(kindsOf(events), want) {
		t.Fatalf("kinds = %v, want %v", kindsOf(events), want)
	}
	if events[0].Text != application.CodeLineTooLarge {
		t.Fatalf("error code = %q, want %q", events[0].Text, application.CodeLineTooLarge)
	}
	select {
	case sig := <-killed:
		if sig != syscall.SIGTERM {
			t.Fatalf("first signal = %v, want SIGTERM", sig)
		}
	case <-time.After(eventTimeout):
		t.Fatal("process group was not signalled after oversized line")
	}
}

func TestReadLoopSkipsOversizedToolResultAndKeepsGoing(t *testing.T) {
	oversized := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_9","content":"` + strings.Repeat("z", maxLineBytes+1) + `"}]}}`
	stream := oversized + "\n" + `{"type":"result","is_error":false}` + "\n"
	killed := make(chan syscall.Signal, 4)
	p := newStoppableReaderProcess(killed)

	p.readLoop(nopReadCloser{strings.NewReader(stream)})

	events := drainEvents(t, p.events)
	want := []application.ProcessEventKind{application.ProcWarning, application.ProcResult, application.ProcExited}
	if !equalKinds(kindsOf(events), want) {
		t.Fatalf("kinds = %v, want %v", kindsOf(events), want)
	}
	if events[0].Text != application.CodeLineTooLargeSkipped {
		t.Fatalf("warning code = %q, want %q", events[0].Text, application.CodeLineTooLargeSkipped)
	}
	select {
	case sig := <-killed:
		t.Fatalf("lead was signalled with %v after skipped tool result", sig)
	default:
	}
}

func TestReadLoopFailsClosedOnOversizedNonToolResultLines(t *testing.T) {
	padding := strings.Repeat("p", maxLineBytes+1)
	cases := map[string]string{
		"control request":             `{"type":"control_request","request_id":"req-9","request":{"subtype":"can_use_tool","payload":"` + padding + `"}}`,
		"control response":            `{"type":"control_response","response":{"payload":"` + padding + `"}}`,
		"user without tool result":    `{"type":"user","message":{"content":"` + padding + `"}}`,
		"tool result key beyond head": `{"type":"user","message":{"content":"` + strings.Repeat("q", headLineBytes) + `","x":"tool_result"` + padding + `"}}`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			killed := make(chan syscall.Signal, 4)
			p := newStoppableReaderProcess(killed)

			p.readLoop(nopReadCloser{strings.NewReader(line + "\n")})

			events := drainEvents(t, p.events)
			want := []application.ProcessEventKind{application.ProcError, application.ProcExited}
			if !equalKinds(kindsOf(events), want) {
				t.Fatalf("kinds = %v, want %v", kindsOf(events), want)
			}
			select {
			case <-killed:
			case <-time.After(eventTimeout):
				t.Fatal("process group was not signalled")
			}
		})
	}
}

func TestIsToolResultHeadMatchesOnlyUserToolResultLines(t *testing.T) {
	cases := []struct {
		name string
		head string
		want bool
	}{
		{"user tool result", `{"type":"user","message":{"content":[{"type":"tool_result"`, true},
		{"control request", `{"type":"control_request","request":{"tool_result":true}}`, false},
		{"user without tool result", `{"type":"user","message":{"content":"hi"}}`, false},
		{"tool result before type", `{"message":{"type":"tool_result"},"type":"user"}`, false},
		{"empty", ``, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isToolResultHead([]byte(c.head)); got != c.want {
				t.Fatalf("isToolResultHead(%q) = %v, want %v", c.head, got, c.want)
			}
		})
	}
}

func newStoppableReaderProcess(killed chan<- syscall.Signal) *cliProcess {
	p := newReaderProcess()
	p.cmd = &exec.Cmd{Process: &os.Process{Pid: stubPid}}
	p.stdin = nopWriteCloser{io.Discard}
	p.leaderExited = make(chan struct{})
	close(p.leaderExited)
	p.hooks = sysHooks{killGroup: func(_ int, sig syscall.Signal) error {
		killed <- sig
		return nil
	}}
	return p
}

func TestReadLoopDoesNotBlockAfterDoneWithoutConsumer(t *testing.T) {
	stream := `{"type":"result","is_error":false}` + "\n"
	p := newReaderProcess()
	p.events = make(chan application.ProcessEvent)
	close(p.done)
	finished := make(chan struct{})

	go func() {
		p.readLoop(nopReadCloser{strings.NewReader(stream)})
		close(finished)
	}()

	select {
	case <-finished:
	case <-time.After(eventTimeout):
		t.Fatal("readLoop blocked after done without a consumer")
	}
	if _, ok := <-p.events; ok {
		t.Fatal("events channel must be closed")
	}
}

func TestReadCappedLineHandlesLongLinesAndEOF(t *testing.T) {
	long := strings.Repeat("y", maxLineBytes+5)
	reader := bufio.NewReaderSize(strings.NewReader("short\n"+long+"\nlast"), 16)

	first, firstTooLong, firstErr := readCappedLine(reader)
	second, secondTooLong, secondErr := readCappedLine(reader)
	third, thirdTooLong, thirdErr := readCappedLine(reader)

	if string(first) != "short\n" || firstTooLong || firstErr != nil {
		t.Fatalf("first = %q tooLong=%v err=%v", first, firstTooLong, firstErr)
	}
	if len(second) != headLineBytes || !secondTooLong || secondErr != nil {
		t.Fatalf("second len=%d tooLong=%v err=%v", len(second), secondTooLong, secondErr)
	}
	if string(third) != "last" || thirdTooLong || thirdErr == nil {
		t.Fatalf("third = %q tooLong=%v err=%v", third, thirdTooLong, thirdErr)
	}
}

func TestReadCappedLineKeepsOnlyLeadingBytesOfOversizedLine(t *testing.T) {
	head := `{"type":"user"` + strings.Repeat("h", headLineBytes)
	line := head + strings.Repeat("t", maxLineBytes) + "\n"
	reader := bufio.NewReaderSize(strings.NewReader(line+"next\n"), 4096)

	got, tooLong, err := readCappedLine(reader)

	if !tooLong || err != nil {
		t.Fatalf("tooLong=%v err=%v", tooLong, err)
	}
	if string(got) != head[:headLineBytes] {
		t.Fatalf("head = %d bytes, want first %d bytes of line", len(got), headLineBytes)
	}
	if cap(got) > 2*headLineBytes {
		t.Fatalf("head retains cap=%d, want bounded near %d", cap(got), headLineBytes)
	}
	next, nextTooLong, _ := readCappedLine(reader)
	if string(next) != "next\n" || nextTooLong {
		t.Fatalf("next line = %q tooLong=%v", next, nextTooLong)
	}
}

func TestReadCappedLineAcceptsLineExactlyAtLimit(t *testing.T) {
	line := strings.Repeat("e", maxLineBytes-1) + "\n"
	reader := bufio.NewReaderSize(strings.NewReader(line), 4096)

	got, tooLong, err := readCappedLine(reader)

	if tooLong || err != nil || len(got) != maxLineBytes {
		t.Fatalf("len=%d tooLong=%v err=%v", len(got), tooLong, err)
	}
}

func TestIsDuplicateToolUseIgnoresEmptyIDs(t *testing.T) {
	seen := map[string]struct{}{}
	withID := application.ProcessEvent{Kind: application.ProcToolUse, ToolUseID: "t1"}
	withoutID := application.ProcessEvent{Kind: application.ProcToolUse}

	if isDuplicateToolUse(withID, seen) || !isDuplicateToolUse(withID, seen) {
		t.Fatal("first occurrence must pass and second must be a duplicate")
	}
	first := isDuplicateToolUse(withoutID, seen)
	if first || isDuplicateToolUse(withoutID, seen) {
		t.Fatal("events without id must never be treated as duplicates")
	}
	if isDuplicateToolUse(application.ProcessEvent{Kind: application.ProcResult}, seen) {
		t.Fatal("non tool events must never be duplicates")
	}
}

type nopReadCloser struct {
	*strings.Reader
}

func (nopReadCloser) Close() error { return nil }

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }

func kindsOf(events []application.ProcessEvent) []application.ProcessEventKind {
	kinds := make([]application.ProcessEventKind, 0, len(events))
	for _, ev := range events {
		kinds = append(kinds, ev.Kind)
	}
	return kinds
}

func equalKinds(a, b []application.ProcessEventKind) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
