package infrastructure

import (
	"bufio"
	"errors"
	"io"
	"log"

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
	seen := make(map[string]struct{})
	for {
		line, tooLong, err := readCappedLine(reader)
		if tooLong {
			p.failOversized()
			break
		}
		if len(line) > 0 {
			p.dispatch(line, seen)
		}
		if err != nil {
			break
		}
	}
	p.emit(application.ProcessEvent{Kind: application.ProcExited})
}

func (p *cliProcess) failOversized() {
	log.Printf("leadchat: lead stdout line exceeded %d bytes, stopping lead process", maxLineBytes)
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
