package infrastructure

import (
	"bufio"
	"bytes"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	maxParentDepth = 64
	agyCommand     = "agy"
	paneFieldCount = 4
	paneSeparator  = "\t"
)

var psLine = regexp.MustCompile(`^\s*(\d+)\s+(-?\d+)\s+(-?\d+)\s+(-?\d+)\s+(.*)$`)

type process struct {
	pid   int
	ppid  int
	pgid  int
	tpgid int
	comm  string
}

type pane struct {
	id      string
	pid     int
	command string
	name    string
}

func parseProcesses(out []byte) map[int]process {
	procs := map[int]process{}
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		m := psLine.FindStringSubmatch(scanner.Text())
		if m == nil {
			continue
		}
		p := process{pid: atoi(m[1]), ppid: atoi(m[2]), pgid: atoi(m[3]), tpgid: atoi(m[4]), comm: strings.TrimSpace(m[5])}
		procs[p.pid] = p
	}
	return procs
}

func parsePanes(out []byte) []pane {
	var panes []pane
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		fields := strings.SplitN(scanner.Text(), paneSeparator, paneFieldCount)
		if len(fields) != paneFieldCount {
			continue
		}
		panes = append(panes, pane{id: fields[0], pid: atoi(fields[1]), command: fields[2], name: fields[3]})
	}
	return panes
}

func parseLsofPIDs(out []byte) []int {
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		if pid, ok := strings.CutPrefix(line, "p"); ok {
			pids = append(pids, atoi(pid))
		}
	}
	return pids
}

func agyPIDs(procs map[int]process) []int {
	var pids []int
	for _, p := range procs {
		if filepath.Base(p.comm) == agyCommand {
			pids = append(pids, p.pid)
		}
	}
	return pids
}

func foregroundPane(procs map[int]process, sessionPID int, panes []pane) (pane, bool) {
	byPID := map[int]pane{}
	for _, p := range panes {
		byPID[p.pid] = p
	}
	pid := sessionPID
	for depth := 0; depth < maxParentDepth; depth++ {
		if found, ok := byPID[pid]; ok {
			return found, true
		}
		current, ok := procs[pid]
		if !ok || current.ppid <= 1 {
			break
		}
		pid = current.ppid
	}
	return pane{}, false
}

func joinPIDs(pids []int) string {
	parts := make([]string, 0, len(pids))
	for _, pid := range pids {
		parts = append(parts, strconv.Itoa(pid))
	}
	return strings.Join(parts, ",")
}

func inForeground(p process) bool {
	return p.pgid > 0 && p.pgid == p.tpgid
}

func atoi(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}
