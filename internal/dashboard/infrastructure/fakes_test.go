package infrastructure

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	revParseCommand = "git rev-parse --git-dir --git-common-dir --show-toplevel"
	prViewPrefix    = "gh pr view "
	prViewSuffix    = " --json number,state,statusCheckRollup"
)

type scriptedResponse struct {
	out []byte
	err error
}

type fakeRunner struct {
	responses map[string]scriptedResponse
	calls     []string
}

func (f *fakeRunner) Run(_ context.Context, _, name string, args ...string) ([]byte, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, line)
	response, ok := f.responses[line]
	if !ok {
		return nil, errors.New("unscripted command: " + line)
	}
	return response.out, response.err
}

func (f *fakeRunner) callsContaining(fragment string) int {
	count := 0
	for _, call := range f.calls {
		if strings.Contains(call, fragment) {
			count++
		}
	}
	return count
}

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func prCommand(branch string) string {
	return prViewPrefix + branch + prViewSuffix
}
