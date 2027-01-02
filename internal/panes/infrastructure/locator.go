package infrastructure

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
	"github.com/dinhson22121/qworkflows/internal/shared/sessions"
)

const (
	psBin          = "ps"
	lsofBin        = "lsof"
	agyPresenceDir = "presence"
	agyLockSuffix  = ".lock"
	listPanesFmt   = "#{pane_id}\t#{pane_pid}\t#{pane_current_command}\t#{session_name}"
)

var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

type Locator struct {
	Tmux      Tmux
	Runner    Runner
	ClaudeDir string
	AgyDir    string
}

func (l Locator) Find(ctx context.Context, sessionID string) (domain.Target, error) {
	if !sessionIDPattern.MatchString(sessionID) {
		return domain.Target{}, application.ErrNotFound
	}
	procs, err := l.processes(ctx)
	if err != nil {
		return domain.Target{}, err
	}
	session, tool, err := l.sessionProcess(ctx, sessionID, procs)
	if err != nil {
		return domain.Target{}, err
	}
	if !inForeground(procs[session]) {
		return domain.Target{}, application.ErrNotFound
	}
	panes, err := l.panes(ctx)
	if err != nil {
		return domain.Target{}, err
	}
	home, ok := foregroundPane(procs, session, panes)
	if !ok {
		return domain.Target{}, application.ErrNotFound
	}
	return domain.Target{
		PaneID: home.id, Name: home.name, PanePID: home.pid, SessionPID: session,
		Command: home.command, Tool: tool,
	}, nil
}

func (l Locator) sessionProcess(ctx context.Context, sessionID string, procs map[int]process) (int, string, error) {
	for _, s := range sessions.ClaudeSessions(l.ClaudeDir) {
		if s.SessionID == sessionID {
			if _, alive := procs[s.PID]; alive {
				return s.PID, domain.ToolClaudeCode, nil
			}
		}
	}
	pid, err := l.agyHolder(ctx, sessionID, procs)
	if err != nil {
		return 0, "", err
	}
	return pid, domain.ToolAgy, nil
}

func (l Locator) agyHolder(ctx context.Context, sessionID string, procs map[int]process) (int, error) {
	pids := agyPIDs(procs)
	if l.AgyDir == "" || len(pids) == 0 {
		return 0, application.ErrNotFound
	}
	lock := filepath.Join(l.AgyDir, agyPresenceDir, sessionID+agyLockSuffix)
	out, err := l.Runner.Run(ctx, lsofBin, nil, "-a", "-p", joinPIDs(pids), "-Fp", "--", lock)
	for _, pid := range parseLsofPIDs(out) {
		if _, ok := procs[pid]; ok {
			return pid, nil
		}
	}
	if err != nil {
		return 0, notFoundOrUnavailable(err)
	}
	return 0, application.ErrNotFound
}

func (l Locator) processes(ctx context.Context) (map[int]process, error) {
	out, err := l.Runner.Run(ctx, psBin, nil, "-axo", "pid=,ppid=,pgid=,tpgid=,comm=")
	if err != nil {
		return nil, application.ErrUnavailable
	}
	return parseProcesses(out), nil
}

func (l Locator) panes(ctx context.Context) ([]pane, error) {
	out, err := l.Tmux.run(ctx, nil, "list-panes", "-a", formatFlag, listPanesFmt)
	if err != nil {
		return nil, notFoundOrUnavailable(err)
	}
	panes := parsePanes(out)
	if len(panes) == 0 {
		return nil, application.ErrNotFound
	}
	return panes, nil
}

func notFoundOrUnavailable(err error) error {
	var exit *exec.ExitError
	if errors.Is(err, errMissingCommand) || (errors.As(err, &exit) && exit.Exited()) {
		return application.ErrNotFound
	}
	return application.ErrUnavailable
}
