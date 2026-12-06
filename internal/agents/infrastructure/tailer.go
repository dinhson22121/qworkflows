package infrastructure

import (
	"fmt"
	"os"
	"sync"
)

type tailState struct {
	offset int64
	info   os.FileInfo
}

type Tailer struct {
	mu     sync.Mutex
	states map[string]tailState
}

func NewTailer() *Tailer {
	return &Tailer{states: map[string]tailState{}}
}

func (t *Tailer) Read(path string) ([][]byte, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, false, fmt.Errorf("open transcript: %w", err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("stat transcript: %w", err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	prev, seen := t.states[path]
	offset, reset := startOffset(prev, seen, info)
	lines, consumed, err := readLines(file, offset)
	if err != nil {
		return nil, false, err
	}
	t.states[path] = tailState{offset: offset + consumed, info: info}
	return lines, reset, nil
}

func (t *Tailer) Forget(path string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.states, path)
}

func startOffset(prev tailState, seen bool, info os.FileInfo) (int64, bool) {
	if !seen {
		return 0, false
	}
	if !os.SameFile(prev.info, info) || info.Size() < prev.offset {
		return 0, true
	}
	return prev.offset, false
}
