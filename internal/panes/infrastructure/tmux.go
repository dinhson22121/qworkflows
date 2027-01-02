package infrastructure

import (
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const (
	tmuxBin        = "tmux"
	okWord         = "ok"
	goneWord       = "gone"
	busyFlag       = "1"
	socketFlag     = "-L"
	formatFlag     = "-F"
	printFlag      = "-p"
	targetFlag     = "-t"
	paneWidthQuery = "#{pane_width}"
	paneModeQuery  = "#{pane_in_mode}"
)

var (
	paneIDPattern  = regexp.MustCompile(`^%[0-9]{1,12}$`)
	commandPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

type Tmux struct {
	Runner Runner
	Socket string
}

func (t Tmux) run(ctx context.Context, stdin io.Reader, args ...string) ([]byte, error) {
	if t.Socket != "" {
		args = append([]string{socketFlag, t.Socket}, args...)
	}
	return t.Runner.Run(ctx, tmuxBin, stdin, args...)
}

func (t Tmux) query(ctx context.Context, paneID, format string) (string, error) {
	out, err := t.run(ctx, nil, "display", printFlag, targetFlag, paneID, format)
	return strings.TrimSpace(string(out)), err
}

func (t Tmux) requireIdle(ctx context.Context, target domain.Target) error {
	mode, err := t.query(ctx, target.PaneID, paneModeQuery)
	if err != nil {
		return application.ErrUnavailable
	}
	if mode == busyFlag {
		return application.ErrPaneBusy
	}
	return nil
}

func (t Tmux) guarded(ctx context.Context, target domain.Target, onTrue, cleanup string) (bool, error) {
	falseBranch := displayWord(goneWord)
	if cleanup != "" {
		falseBranch = cleanup + " ; " + falseBranch
	}
	out, err := t.run(ctx, nil, "if-shell", formatFlag, targetFlag, target.PaneID, guardFormat(target),
		onTrue+" ; "+displayWord(okWord), falseBranch)
	if err != nil {
		return false, application.ErrUnavailable
	}
	return strings.TrimSpace(string(out)) == okWord, nil
}

func displayWord(word string) string {
	return "display-message " + printFlag + " " + word
}

func guardFormat(target domain.Target) string {
	return "#{&&:#{==:#{pane_pid}," + strconv.Itoa(target.PanePID) +
		"},#{==:#{pane_current_command}," + target.Command + "}}"
}

func validTarget(target domain.Target) bool {
	return paneIDPattern.MatchString(target.PaneID) && target.PanePID > 0 && commandPattern.MatchString(target.Command)
}

func parseWidth(raw string) int {
	width, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return width
}
