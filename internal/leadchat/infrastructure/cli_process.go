package infrastructure

import (
	"fmt"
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

type sysHooks struct {
	awaitExit   func(pid int) error
	killGroup   func(pgid int, sig syscall.Signal) error
	beforeReady func(*cliProcess)
}

var defaultSysHooks = sysHooks{
	awaitExit: awaitLeaderExit,
	killGroup: signalProcessGroup,
}

type cliProcess struct {
	cmd          *exec.Cmd
	stdin        io.WriteCloser
	events       chan application.ProcessEvent
	done         chan struct{}
	exited       chan struct{}
	leaderExited chan struct{}
	grace        graceConfig
	hooks        sysHooks
	writeMu      sync.Mutex
	stopOnce     sync.Once
	groupOnce    sync.Once
}

func startCLIProcess(cmd *exec.Cmd, grace graceConfig, hooks sysHooks) (*cliProcess, error) {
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
		cmd:          cmd,
		stdin:        stdin,
		events:       make(chan application.ProcessEvent, eventBufferSize),
		done:         make(chan struct{}),
		exited:       make(chan struct{}),
		leaderExited: make(chan struct{}),
		grace:        grace,
		hooks:        hooks,
	}
	go p.waitLoop()
	go p.readLoop(stdoutR)
	if hooks.beforeReady != nil {
		hooks.beforeReady(p)
	}
	if err := p.requestReady(); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("initialize lead process: %w", err)
	}
	return p, nil
}

func closeAll(closers ...io.Closer) {
	for _, c := range closers {
		_ = c.Close()
	}
}

func (p *cliProcess) requestReady() error {
	line, err := encodeInitialize()
	if err != nil {
		return err
	}
	return p.writeLine(line)
}

func (p *cliProcess) Send(text string) error {
	line, err := encodeUserMessage(text)
	if err != nil {
		return err
	}
	return p.writeLine(line)
}

func (p *cliProcess) Respond(requestID string, allow bool, message string, input map[string]any) error {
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

func (p *cliProcess) stop() {
	close(p.done)
	_ = p.stdin.Close()
	p.terminateGroupOnce()
}

func (p *cliProcess) waitLoop() {
	if err := p.hooks.awaitExit(p.cmd.Process.Pid); err != nil {
		p.reapThenTerminate()
		return
	}
	close(p.leaderExited)
	p.terminateGroupOnce()
	p.reap()
}

func (p *cliProcess) reapThenTerminate() {
	_ = p.cmd.Wait()
	close(p.leaderExited)
	p.terminateGroupOnce()
	close(p.exited)
}

func (p *cliProcess) reap() {
	_ = p.cmd.Wait()
	close(p.exited)
}

func (p *cliProcess) terminateGroupOnce() {
	p.groupOnce.Do(p.terminateGroup)
}

func (p *cliProcess) terminateGroup() {
	_ = waitClosed(p.leaderExited, p.grace.exit)
	p.signalGroup(syscall.SIGTERM)
	time.Sleep(p.grace.term)
	p.signalGroup(syscall.SIGKILL)
}

func (p *cliProcess) signalGroup(sig syscall.Signal) {
	_ = p.hooks.killGroup(p.cmd.Process.Pid, sig)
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
