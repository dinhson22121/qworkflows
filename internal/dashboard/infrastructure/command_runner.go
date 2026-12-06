package infrastructure

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"time"
)

const (
	commandTimeout = 4 * time.Second
	waitGrace      = time.Second
	maxOutputBytes = 1 << 20
)

var nonInteractiveEnv = []string{
	"GIT_TERMINAL_PROMPT=0",
	"GH_PROMPT_DISABLED=1",
	"GIT_OPTIONAL_LOCKS=0",
}

type CommandRunner interface {
	Run(ctx context.Context, dir, name string, args ...string) ([]byte, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	var stdout bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), nonInteractiveEnv...)
	cmd.Stdout = &cappedWriter{buffer: &stdout, remaining: maxOutputBytes}
	cmd.WaitDelay = waitGrace
	err := cmd.Run()
	return stdout.Bytes(), err
}
