package infrastructure

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

type graceConfig struct {
	exit time.Duration
	term time.Duration
}

type cliProcess struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	events   chan application.ProcessEvent
	done     chan struct{}
	exited   chan struct{}
	grace    graceConfig
	writeMu  sync.Mutex
	stateMu  sync.Mutex
	pending  map[string]map[string]any
	stopOnce sync.Once
}

func startCLIProcess(cmd *exec.Cmd, grace graceConfig) (*cliProcess, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		closeAll(stdin)
		return nil, err
	}
	cmd.Stdout = stdoutW
	if err := cmd.Start(); err != nil {
		closeAll(stdin, stdoutR, stdoutW)
		return nil, err
	}
	closeAll(stdoutW)
	p := &cliProcess{
		cmd:     cmd,
		stdin:   stdin,
		events:  make(chan application.ProcessEvent, eventBufferSize),
		done:    make(chan struct{}),
		exited:  make(chan struct{}),
		grace:   grace,
		pending: make(map[string]map[string]any),
	}
	go p.waitLoop()
	go p.readLoop(stdoutR)
	return p, nil
}

func closeAll(closers ...io.Closer) {
	for _, c := range closers {
		_ = c.Close()
	}
}

func (p *cliProcess) Send(text string) error {
	line, err := encodeUserMessage(text)
	if err != nil {
		return err
	}
	return p.writeLine(line)
}

func (p *cliProcess) Respond(requestID string, allow bool, message string) error {
	input, ok := p.takePending(requestID)
	if !ok {
		return application.ErrUnknownRequest
	}
	line, err := encodeResponse(requestID, allow, message, input)
	if err != nil {
		return err
	}
	return p.writeLine(line)
}

func (p *cliProcess) Events() <-chan application.ProcessEvent {
	return p.events
}

func (p *cliProcess) Close() error {
	p.stopOnce.Do(p.stop)
	<-p.exited
	return nil
}

func (p *cliProcess) writeLine(line []byte) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	if p.isStopped() {
		return application.ErrSessionStopped
	}
	_, err := p.stdin.Write(append(line, '\n'))
	return err
}

func (p *cliProcess) isStopped() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (p *cliProcess) remember(requestID string, input map[string]any) {
	p.stateMu.Lock()
	defer p.stateMu.Unlock()
	p.pending[requestID] = input
}

func (p *cliProcess) takePending(requestID string) (map[string]any, bool) {
	p.stateMu.Lock()
	defer p.stateMu.Unlock()
	input, ok := p.pending[requestID]
	if ok {
		delete(p.pending, requestID)
	}
	return input, ok
}

func (p *cliProcess) stop() {
	close(p.done)
	_ = p.stdin.Close()
	if waitClosed(p.exited, p.grace.exit) {
		return
	}
	p.signalGroup(syscall.SIGTERM)
	if waitClosed(p.exited, p.grace.term) {
		return
	}
	p.signalGroup(syscall.SIGKILL)
}

func (p *cliProcess) signalGroup(sig syscall.Signal) {
	select {
	case <-p.exited:
		return
	default:
	}
	_ = syscall.Kill(-p.cmd.Process.Pid, sig)
}

func (p *cliProcess) waitLoop() {
	_ = p.cmd.Wait()
	close(p.exited)
}

func waitClosed(ch <-chan struct{}, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ch:
		return true
	case <-timer.C:
		return false
	}
}
