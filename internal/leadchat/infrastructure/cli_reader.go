package infrastructure

import (
	"bufio"
	"errors"
	"io"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

const (
	maxLineBytes    = 4 << 20
	eventBufferSize = 256
)

func (p *cliProcess) readLoop(r io.ReadCloser) {
	defer close(p.events)
	defer func() { _ = r.Close() }()
	reader := bufio.NewReader(r)
	seenTools := make(map[string]struct{})
	for {
		line, tooLong, err := readCappedLine(reader)
		if !tooLong && len(line) > 0 {
			p.dispatch(line, seenTools)
		}
		if err != nil {
			break
		}
	}
	p.emit(application.ProcessEvent{Kind: application.ProcExited})
}

func (p *cliProcess) dispatch(line []byte, seenTools map[string]struct{}) {
	for _, ev := range parseLine(line) {
		p.dispatchEvent(ev, seenTools)
	}
}

func (p *cliProcess) dispatchEvent(ev application.ProcessEvent, seenTools map[string]struct{}) {
	if isDuplicateToolUse(ev, seenTools) {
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
	if _, dup := seen[ev.ToolUseID]; dup {
		return true
	}
	seen[ev.ToolUseID] = struct{}{}
	return false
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
	tooLong := false
	for {
		chunk, err := r.ReadSlice('\n')
		if !tooLong {
			line = append(line, chunk...)
			tooLong = len(line) > maxLineBytes
			if tooLong {
				line = nil
			}
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return line, tooLong, err
	}
}
