package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	sessionID         = "00000000-0000-4000-8000-000000000001"
	scriptEnv         = "CLAUDE_FAKECLI_SCRIPT"
	noisyScript       = "noisy"
	hugeLineScript    = "huge-line"
	exitAfterInitMode = "exit-after-init"
	spawnChildMode    = "spawn-child"
	spawnExitMode     = "spawn-exit"
	spawnTrapTermMode = "spawn-trap-term"
	spawnIgnoreMode   = "spawn-ignore-term"
	markerEnv         = "CLAUDE_FAKECLI_MARKER"
	trapTermScript    = `trap 'sleep 0.3; echo clean > "$1"; exit 0' TERM; echo $$ > "$2"; while :; do sleep 0.05; done`
	ignoreTermScript  = `trap '' TERM; echo $$ > "$1"; exec sleep 300`
	readyPoll         = 5 * time.Millisecond
	pidFileEnv        = "CLAUDE_FAKECLI_PIDFILE"
	childSleepArg     = "300"
	ignoreTermEnv     = "CLAUDE_FAKECLI_IGNORE_TERM"
	writePrefix       = "write "
	bashPrefix        = "bash "
	sleepCommand      = "sleep"
	envCommand        = "env"
	echoPrefix        = "echo: "
	maxStdinLineBytes = 1 << 20
	noisePadBytes     = 1 << 20
	oversizePadBytes  = 4<<20 + 1
	sleepTick         = time.Minute
	toolWrite         = "Write"
	toolBash          = "Bash"
	writtenContent    = "hi"
	toolOKMessage     = "ok"
	bashNotExecuted   = "not executed (fake)"
	requestIDPrefix   = "00000000-0000-4000-8000-"
	typeUser          = "user"
	typeControlResp   = "control_response"
)

var envNames = strings.Fields("QW_SECRET QW_DB_TOKEN GOOGLE_CLIENT_SECRET AWS_ACCESS_KEY_ID GITHUB_TOKEN ANTHROPIC_API_KEY")

var turn int

type userLine struct {
	Type    string `json:"type"`
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
}

type controlResponseLine struct {
	Type     string `json:"type"`
	Response struct {
		RequestID string `json:"request_id"`
		Response  struct {
			Behavior string `json:"behavior"`
			Message  string `json:"message"`
		} `json:"response"`
	} `json:"response"`
}

func main() {
	mode := os.Getenv(scriptEnv)
	if isBackgroundMode(mode) {
		spawnBackgroundChild(mode)
	}
	lines := readLines()
	if !answerInitialize(<-lines) {
		return
	}
	if mode == hugeLineScript {
		emit(map[string]any{"type": "noise", "payload": strings.Repeat("a", oversizePadBytes)})
	}
	if exitsAfterInit(mode) {
		return
	}
	for line := range lines {
		handleLine(line, lines)
	}
}

func answerInitialize(line string) bool {
	var request struct {
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Request   struct {
			Subtype string `json:"subtype"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(line), &request) != nil || request.Type != "control_request" || request.Request.Subtype != "initialize" {
		return false
	}
	emit(map[string]any{"type": typeControlResp, "response": map[string]any{
		"subtype": "success", "request_id": request.RequestID, "response": map[string]any{},
	}})
	return true
}

func isBackgroundMode(mode string) bool {
	return mode == spawnChildMode || mode == spawnExitMode || mode == spawnTrapTermMode || mode == spawnIgnoreMode
}

func exitsAfterInit(mode string) bool {
	return mode == exitAfterInitMode || mode == spawnExitMode || mode == spawnTrapTermMode || mode == spawnIgnoreMode
}

func spawnBackgroundChild(mode string) {
	child := backgroundCommand(mode)
	child.Stdout = os.Stdout
	if err := child.Start(); err != nil {
		os.Exit(1)
	}
	if mode == spawnTrapTermMode || mode == spawnIgnoreMode {
		awaitChildReady(os.Getenv(pidFileEnv))
		return
	}
	_ = os.WriteFile(os.Getenv(pidFileEnv), []byte(strconv.Itoa(child.Process.Pid)), 0o600)
}

func awaitChildReady(pidFile string) {
	for {
		raw, err := os.ReadFile(pidFile)
		if err == nil && strings.HasSuffix(string(raw), "\n") {
			return
		}
		time.Sleep(readyPoll)
	}
}

func backgroundCommand(mode string) *exec.Cmd {
	switch mode {
	case spawnTrapTermMode:
		return exec.Command("sh", "-c", trapTermScript, "sh", os.Getenv(markerEnv), os.Getenv(pidFileEnv))
	case spawnIgnoreMode:
		return exec.Command("sh", "-c", ignoreTermScript, "sh", os.Getenv(pidFileEnv))
	default:
		return exec.Command(sleepCommand, childSleepArg)
	}
}

func readLines() <-chan string {
	ch := make(chan string)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 0, 64<<10), maxStdinLineBytes)
		for sc.Scan() {
			ch <- sc.Text()
		}
	}()
	return ch
}

func handleLine(line string, lines <-chan string) {
	var msg userLine
	if json.Unmarshal([]byte(line), &msg) != nil || msg.Type != typeUser {
		return
	}
	emit(map[string]any{"type": "system", "subtype": "init", "session_id": sessionID})
	text := msg.Message.Content
	if os.Getenv(scriptEnv) == noisyScript {
		emitNoise()
	}
	switch {
	case text == sleepCommand:
		sleepForever()
	case text == envCommand:
		replyWith(envReport())
	case strings.HasPrefix(text, writePrefix):
		runTool(lines, toolWrite, map[string]any{"file_path": strings.TrimPrefix(text, writePrefix), "content": writtenContent})
	case strings.HasPrefix(text, bashPrefix):
		runTool(lines, toolBash, map[string]any{"command": strings.TrimPrefix(text, bashPrefix)})
	default:
		replyWith(echoPrefix + text)
	}
	emitResult()
}

func replyWith(reply string) {
	emit(map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_think", "content": []any{map[string]any{"type": "thinking", "thinking": "pondering"}}}})
	emit(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "thinking_delta", "thinking": "pondering"}}})
	emit(map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": "allowed"}})
	for _, chunk := range strings.SplitAfter(reply, " ") {
		emit(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": chunk}}})
	}
	emit(map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_text", "content": []any{map[string]any{"type": "text", "text": reply}}}})
}

func envReport() string {
	parts := make([]string, 0, len(envNames))
	for _, name := range envNames {
		state := "absent"
		if _, ok := os.LookupEnv(name); ok {
			state = "present"
		}
		parts = append(parts, name+"="+state)
	}
	return strings.Join(parts, " ")
}

func runTool(lines <-chan string, name string, input map[string]any) {
	turn++
	toolUseID := fmt.Sprintf("toolu_%03d", turn)
	requestID := fmt.Sprintf("%s%012d", requestIDPrefix, turn)
	emit(map[string]any{"type": "assistant", "message": map[string]any{"id": "msg_tool", "content": []any{
		map[string]any{"type": "tool_use", "id": toolUseID, "name": name, "input": input},
	}}})
	emit(map[string]any{"type": "control_request", "request_id": requestID, "request": map[string]any{
		"subtype": "can_use_tool", "tool_name": name, "input": input, "tool_use_id": toolUseID,
	}})
	allowed, message := awaitDecision(lines, requestID)
	if !allowed {
		emitToolResult(toolUseID, message, true)
		return
	}
	result, err := applyTool(name, input)
	emitToolResult(toolUseID, result, err != nil)
}

func applyTool(name string, input map[string]any) (string, error) {
	if name == toolBash {
		return bashNotExecuted, nil
	}
	path, _ := input["file_path"].(string)
	if err := os.WriteFile(path, []byte(writtenContent), 0o600); err != nil {
		return err.Error(), err
	}
	return toolOKMessage, nil
}

func awaitDecision(lines <-chan string, requestID string) (bool, string) {
	for line := range lines {
		var resp controlResponseLine
		if json.Unmarshal([]byte(line), &resp) != nil || resp.Type != typeControlResp {
			continue
		}
		if resp.Response.RequestID != requestID {
			continue
		}
		return resp.Response.Response.Behavior == "allow", resp.Response.Response.Message
	}
	return false, "stdin closed"
}

func emitToolResult(toolUseID, content string, isError bool) {
	emit(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{
		map[string]any{"type": "tool_result", "tool_use_id": toolUseID, "content": content, "is_error": isError},
	}}})
}

func emitResult() {
	emit(map[string]any{"type": "result", "subtype": "success", "is_error": false, "session_id": sessionID})
}

func emitNoise() {
	_, _ = os.Stdout.WriteString("{not json\n")
	emit(map[string]any{"type": "noise", "payload": strings.Repeat("a", noisePadBytes)})
}

func sleepForever() {
	if os.Getenv(ignoreTermEnv) != "" {
		signal.Ignore(syscall.SIGTERM)
		for {
			time.Sleep(sleepTick)
		}
	}
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	<-term
	os.Exit(0)
}

func emit(v any) {
	line, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = os.Stdout.Write(append(line, '\n'))
}
