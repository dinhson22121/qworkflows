package infrastructure

import (
	"reflect"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const psSample = `  101     1   101   101 /sbin/launchd
  500     1   500   500 /bin/zsh
  501   500   501   501 /usr/bin/tmux
  600   500   600   600 /bin/sh
  601   600   600   601 claude
  602   601   602   601 /usr/local/bin/agy
 -1 not valid
`

func TestParseProcessesReadsEveryField(t *testing.T) {
	procs := parseProcesses([]byte(psSample))
	got := procs[601]
	want := process{pid: 601, ppid: 600, pgid: 600, tpgid: 601, comm: "claude"}
	if got != want {
		t.Fatalf("process 601 = %+v, want %+v", got, want)
	}
	if _, ok := procs[-1]; ok || len(procs) != 6 {
		t.Fatalf("malformed line must be skipped, got %d processes", len(procs))
	}
}

func TestParsePanesSplitsOnTabAndKeepsNameLast(t *testing.T) {
	out := []byte("%3\t600\tclaude\tclaude-pro\nbroken\n%5\t7\tcat\tname\twith\ttabs\n")
	want := []pane{
		{id: "%3", pid: 600, command: "claude", name: "claude-pro"},
		{id: "%5", pid: 7, command: "cat", name: "name\twith\ttabs"},
	}
	if got := parsePanes(out); !reflect.DeepEqual(got, want) {
		t.Fatalf("panes = %+v, want %+v", got, want)
	}
}

func TestParseLsofPIDsReadsPidLines(t *testing.T) {
	got := parseLsofPIDs([]byte("p602\nf9\np700\n"))
	if !reflect.DeepEqual(got, []int{602, 700}) {
		t.Fatalf("pids = %v", got)
	}
}

func TestAgyPIDsMatchesTheCommandName(t *testing.T) {
	procs := parseProcesses([]byte(psSample))
	got := agyPIDs(procs)
	if len(got) != 1 || got[0] != 602 {
		t.Fatalf("agy pids = %v", got)
	}
}

func TestForegroundPaneWalksUpToThePaneShell(t *testing.T) {
	procs := parseProcesses([]byte(psSample))
	panes := []pane{{id: "%3", pid: 600, command: "claude", name: "claude-pro"}}
	found, ok := foregroundPane(procs, 601, panes)
	if !ok || found.id != "%3" {
		t.Fatalf("found = %+v, %v", found, ok)
	}
	if _, ok := foregroundPane(procs, 500, []pane{{id: "%9", pid: 999}}); ok {
		t.Fatal("session outside every pane must not be found")
	}
	if _, ok := foregroundPane(procs, 4242, panes); ok {
		t.Fatal("unknown session pid must not be found")
	}
}

func TestForegroundNeedsTheSessionInTheTerminalForeground(t *testing.T) {
	if !inForeground(process{pgid: 5, tpgid: 5}) {
		t.Error("same group must be foreground")
	}
	if inForeground(process{pgid: 5, tpgid: 6}) || inForeground(process{pgid: 0, tpgid: 0}) {
		t.Error("background or groupless process must not be foreground")
	}
}

func TestJoinPIDsAndAtoi(t *testing.T) {
	if got := joinPIDs([]int{1, 22, 333}); got != "1,22,333" {
		t.Errorf("joinPIDs = %q", got)
	}
	if atoi("x") != 0 {
		t.Error("atoi must return 0 for garbage")
	}
}

func TestNotFoundOrUnavailableMapsFailures(t *testing.T) {
	if err := notFoundOrUnavailable(errMissingCommand); err != application.ErrNotFound {
		t.Errorf("missing command = %v", err)
	}
	if err := notFoundOrUnavailable(errOutputTooLarge); err != application.ErrUnavailable {
		t.Errorf("other failure = %v", err)
	}
}

func TestGuardFormatComparesPaneAndCommand(t *testing.T) {
	target := domain.Target{PanePID: 600, Command: "claude"}
	want := "#{&&:#{==:#{pane_pid},600},#{==:#{pane_current_command},claude}}"
	if got := guardFormat(target); got != want {
		t.Fatalf("guardFormat = %q", got)
	}
}

func TestValidTargetRejectsUnsafeValues(t *testing.T) {
	good := domain.Target{PaneID: "%3", PanePID: 600, Command: "claude-2.0"}
	if !validTarget(good) {
		t.Fatal("valid target rejected")
	}
	bad := []domain.Target{
		{PaneID: "3", PanePID: 600, Command: "claude"},
		{PaneID: "%3", PanePID: 0, Command: "claude"},
		{PaneID: "%3", PanePID: 600, Command: "cl}aude"},
		{PaneID: "%3", PanePID: 600, Command: ""},
	}
	for _, target := range bad {
		if validTarget(target) {
			t.Errorf("unsafe target accepted: %+v", target)
		}
	}
}
