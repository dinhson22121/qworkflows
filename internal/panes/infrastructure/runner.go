package infrastructure

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"time"
)

const (
	commandTimeout = 2 * time.Second
	maxOutputBytes = 1 << 20
)

var (
	errMissingCommand = errors.New("command not found")
	errOutputTooLarge = errors.New("command output too large")
)

type Runner struct {
	Timeout   time.Duration
	MaxOutput int
}

func (r Runner) Run(ctx context.Context, name string, stdin io.Reader, args ...string) ([]byte, error) {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil, errMissingCommand
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout())
	defer cancel()
	out := &limitedBuffer{limit: r.maxOutput()}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = stdin
	cmd.Stdout = out
	err = cmd.Run()
	return out.data, err
}

func (r Runner) timeout() time.Duration {
	if r.Timeout > 0 {
		return r.Timeout
	}
	return commandTimeout
}

func (r Runner) maxOutput() int {
	if r.MaxOutput > 0 {
		return r.MaxOutput
	}
	return maxOutputBytes
}

type limitedBuffer struct {
	data  []byte
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(b.data)+len(p) > b.limit {
		return 0, errOutputTooLarge
	}
	b.data = append(b.data, p...)
	return len(p), nil
}
