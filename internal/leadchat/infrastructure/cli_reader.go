package infrastructure

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"log"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	maxLineBytes    = 4 << 20
	headLineBytes   = 512
	eventBufferSize = 256
	toolResultType  = `{"type":"user"`
	toolResultKey   = `"tool_result"`
)

func (p *cliProcess) readLoop(r io.ReadCloser) {
	defer close(p.events)
	defer func() { _ = r.Close() }()
	reader := bufio.NewReader(r)
	seen := make(map[string]struct{})
	for {
		line, tooLong, err := readCappedLine(reader)
		if tooLong {
			if !p.skipOversized(line) {
				break
			}
		} else if len(line) > 0 {
			p.dispatch(line, seen)
		}
		if err != nil {
			break
		}
	}
	p.emit(application.ProcessEvent{Kind: application.ProcExited})
}

func (p *cliProcess) skipOversized(head []byte) bool {
	if isToolResultHead(head) {
		p.emit(application.ProcessEvent{Kind: application.ProcWarning, Text: application.CodeLineTooLargeSkipped})
		return true
	}
	p.failOversized()
	return false
}

func isToolResultHead(head []byte) bool {
	return bytes.HasPrefix(head, []byte(toolResultType)) && bytes.Contains(head, []byte(toolResultKey))
}

func (p *cliProcess) failOversized() {
	log.Printf("leadchat: lead stdout line exceeded %d bytes, stopping lead process", maxLineBytes)
	p.emit(application.ProcessEvent{Kind: application.ProcError, Text: application.CodeLineTooLarge})
	go p.stopOnce.Do(p.stop)
}

func (p *cliProcess) dispatch(line []byte, seen map[string]struct{}) {
	for _, ev := range parseLine(line, seen) {
		p.dispatchEvent(ev, seen)
	}
}

func (p *cliProcess) dispatchEvent(ev application.ProcessEvent, seen map[string]struct{}) {
	if isDuplicateToolUse(ev, seen) {
		return
	}
	if ev.Kind == application.ProcPermissionRequest {
		p.remember(ev.RequestID, ev.Input)
	}
	p.emit(ev)
}

func isDuplicateToolUse(ev application.ProcessEvent, seen map[string]struct{}) bool {
	if ev.Kind != application.ProcToolUse || ev.ToolUseID == "" {
		return false
	}
	return markSeen(seen, ev.ToolUseID)
}

func (p *cliProcess) emit(ev application.ProcessEvent) {
	select {
	case p.events <- ev:
		return
	default:
	}
	select {
	case p.events <- ev:
	case <-p.done:
	}
}

func readCappedLine(r *bufio.Reader) ([]byte, bool, error) {
	var line []byte
	size := 0
	tooLong := false
	for {
		chunk, err := r.ReadSlice('\n')
		size += len(chunk)
		if !tooLong && size > maxLineBytes {
			tooLong = true
			line = append([]byte(nil), line[:min(len(line), headLineBytes)]...)
		}
		if tooLong {
			line = appendHead(line, chunk)
		} else {
			line = append(line, chunk...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return line, tooLong, err
	}
}

func appendHead(head, chunk []byte) []byte {
	room := headLineBytes - len(head)
	if room <= 0 {
		return head
	}
	return append(head, chunk[:min(room, len(chunk))]...)
}
