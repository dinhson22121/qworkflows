package infrastructure

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func holdLock(t *testing.T, path string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("hold lock: %v", err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func deadPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func TestAgyPresenceIsOpenOnlyWhileALockIsHeld(t *testing.T) {
	agyDir := t.TempDir()
	held := filepath.Join(agyDir, "presence", "lead-held.lock")
	free := filepath.Join(agyDir, "presence", "lead-free.lock")
	writeFile(t, free, "")
	holdLock(t, held)

	open := (&OpenSessions{AgyDir: agyDir}).Open()

	if !open["lead-held"] {
		t.Errorf("lead-held not open: %v", open)
	}
	if open["lead-free"] {
		t.Errorf("lead-free open without a lock: %v", open)
	}
	for _, path := range []string{held, free} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("lock file %s was touched: %v", path, err)
		}
	}
}

func TestAgyPresenceIgnoresNonLockEntries(t *testing.T) {
	agyDir := t.TempDir()
	writeFile(t, filepath.Join(agyDir, "presence", "lead-x.txt"), "")
	writeFile(t, filepath.Join(agyDir, "presence", ".lock"), "")
	if err := os.Mkdir(filepath.Join(agyDir, "presence", "lead-dir.lock"), 0o755); err != nil {
		t.Fatal(err)
	}

	if open := (&OpenSessions{AgyDir: agyDir}).Open(); len(open) != 0 {
		t.Fatalf("open = %v, want none", open)
	}
}

func TestFlockHeldReportsMissingFileAsNotOpen(t *testing.T) {
	if flockHeld(filepath.Join(t.TempDir(), "absent.lock")) {
		t.Fatal("missing lock file reported as open")
	}
}

func TestClaudeSessionIsOpenWhileItsProcessLives(t *testing.T) {
	claudeDir := t.TempDir()
	writeFile(t, filepath.Join(claudeDir, "sessions", "1.json"), `{"pid": `+strconv.Itoa(os.Getpid())+`, "sessionId": "s-alive"}`)
	writeFile(t, filepath.Join(claudeDir, "sessions", "2.json"), `{"pid": `+strconv.Itoa(deadPID(t))+`, "sessionId": "s-dead"}`)

	open := (&OpenSessions{ClaudeDir: claudeDir}).Open()

	if !open["s-alive"] {
		t.Errorf("s-alive not open: %v", open)
	}
	if open["s-dead"] {
		t.Errorf("s-dead open after its process exited: %v", open)
	}
}

const maxClaudeSessionFile = 64 << 10

func TestClaudeSessionFileRulesAreStrict(t *testing.T) {
	claudeDir := t.TempDir()
	alive := strconv.Itoa(os.Getpid())
	sessions := filepath.Join(claudeDir, "sessions")
	writeFile(t, filepath.Join(sessions, "broken.json"), `{"pid": `+alive+`, "sessionId": `)
	writeFile(t, filepath.Join(sessions, "root.json"), `{"pid": 1, "sessionId": "s-root"}`)
	writeFile(t, filepath.Join(sessions, "zero.json"), `{"pid": 0, "sessionId": "s-zero"}`)
	writeFile(t, filepath.Join(sessions, "noid.json"), `{"pid": `+alive+`}`)
	writeFile(t, filepath.Join(sessions, "notes.txt"), `{"pid": `+alive+`, "sessionId": "s-txt"}`)
	writeFile(t, filepath.Join(sessions, "big.json"), `{"pid": `+alive+`, "sessionId": "s-big", "pad": "`+strings.Repeat("x", maxClaudeSessionFile)+`"}`)

	open := (&OpenSessions{ClaudeDir: claudeDir}).Open()

	if len(open) != 0 {
		t.Fatalf("open = %v, want none", open)
	}
}

func TestMissingDirectoriesMeanNothingOpen(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")

	for _, sessions := range []*OpenSessions{
		{AgyDir: missing, ClaudeDir: missing},
		{},
	} {
		open := sessions.Open()
		if open == nil || len(open) != 0 {
			t.Fatalf("open = %v, want an empty map", open)
		}
	}
}

func TestProcessAliveTable(t *testing.T) {
	tests := []struct {
		name string
		pid  int
		want bool
	}{
		{"own process is alive", os.Getpid(), true},
		{"pid zero is never a session", 0, false},
		{"init is never a session", 1, false},
		{"negative pid is never a session", -5, false},
		{"exited process is dead", deadPID(t), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := processAlive(tt.pid); got != tt.want {
				t.Fatalf("processAlive(%d) = %v, want %v", tt.pid, got, tt.want)
			}
		})
	}
}

func TestOpenSessionsCachesForTwoSeconds(t *testing.T) {
	agyDir := t.TempDir()
	lock := filepath.Join(agyDir, "presence", "lead-a.lock")
	writeFile(t, lock, "")
	base := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	now := base
	sessions := &OpenSessions{AgyDir: agyDir, Now: func() time.Time { return now }}
	holdLock(t, lock)

	if !sessions.Open()["lead-a"] {
		t.Fatal("first scan: lead-a should be open")
	}
	released := filepath.Join(agyDir, "presence", "lead-b.lock")
	writeFile(t, released, "")
	now = base.Add(openSessionsTTL - time.Millisecond)
	if sessions.Open()["lead-b"] {
		t.Fatal("within the TTL the result must come from the cache")
	}
	now = base.Add(openSessionsTTL)
	holdLock(t, released)
	if !sessions.Open()["lead-b"] {
		t.Fatal("after the TTL the directory must be scanned again")
	}
}

func TestOpenSessionsRescansWhenTheClockGoesBackwards(t *testing.T) {
	base := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	now := base
	sessions := &OpenSessions{Now: func() time.Time { return now }}
	sessions.Open()

	now = base.Add(-time.Hour)
	if sessions.Open() == nil {
		t.Fatal("rescan after clock moved back returned nil")
	}
}
