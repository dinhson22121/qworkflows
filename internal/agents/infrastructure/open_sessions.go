package infrastructure

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dinhson22121/qworkflows/internal/shared/sessions"
)

const (
	openSessionsTTL = 2 * time.Second
	agyPresenceDir  = "presence"
	agyLockSuffix   = ".lock"
)

type OpenSessions struct {
	AgyDir    string
	ClaudeDir string
	Now       func() time.Time

	mu        sync.Mutex
	cached    map[string]bool
	checkedAt time.Time
}

func (s *OpenSessions) Open() map[string]bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if elapsed := now.Sub(s.checkedAt); s.cached != nil && elapsed >= 0 && elapsed < openSessionsTTL {
		return s.cached
	}
	s.cached = s.scan()
	s.checkedAt = now
	return s.cached
}

func (s *OpenSessions) now() time.Time {
	if s.Now == nil {
		return time.Now()
	}
	return s.Now()
}

func (s *OpenSessions) scan() map[string]bool {
	open := map[string]bool{}
	markAgyPresence(open, s.AgyDir)
	markClaudeSessions(open, s.ClaudeDir)
	return open
}

func markAgyPresence(open map[string]bool, agyDir string) {
	if agyDir == "" {
		return
	}
	dir := filepath.Join(agyDir, agyPresenceDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		id, isLock := strings.CutSuffix(entry.Name(), agyLockSuffix)
		if !isLock || id == "" || !entry.Type().IsRegular() {
			continue
		}
		if flockHeld(filepath.Join(dir, entry.Name())) {
			open[id] = true
		}
	}
}

func flockHeld(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	return errors.Is(err, syscall.EWOULDBLOCK)
}

func markClaudeSessions(open map[string]bool, claudeDir string) {
	for _, session := range sessions.ClaudeSessions(claudeDir) {
		if session.SessionID != "" && processAlive(session.PID) {
			open[session.SessionID] = true
		}
	}
}

func processAlive(pid int) bool {
	if pid <= 1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
