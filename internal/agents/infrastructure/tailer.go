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
	mu        sync.Mutex
	states    map[string]tailState
	forgotten map[string]struct{}
}

func NewTailer() *Tailer {
	return &Tailer{
		states:    map[string]tailState{},
		forgotten: map[string]struct{}{},
	}
}

func (t *Tailer) Read(path string, file *os.File) ([][]byte, bool, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("stat transcript: %w", err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	offset, reset := t.startOffset(path, info)
	lines, consumed, err := readLines(file, offset)
	if err != nil {
		return nil, false, err
	}
	t.states[path] = tailState{offset: offset + consumed, info: info}
	return lines, reset, nil
}

func (t *Tailer) ReadBatches(path string, file *os.File, batchBytes int, onBatch func(lines [][]byte, reset, more bool)) error {
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat transcript: %w", err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	offset, reset := t.startOffset(path, info)
	emitted := false
	consumed, err := readBatches(file, offset, batchBytes, func(lines [][]byte, more bool) {
		batchReset := reset && !emitted
		emitted = true
		onBatch(lines, batchReset, more)
	})
	if err != nil {
		return err
	}
	t.states[path] = tailState{offset: offset + consumed, info: info}
	if !emitted && reset {
		onBatch(nil, true, false)
	}
	return nil
}

func (t *Tailer) SeekToEnd(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat transcript: %w", err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.states[path] = tailState{offset: info.Size(), info: info}
	delete(t.forgotten, path)
	return nil
}

func (t *Tailer) Forget(path string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, seen := t.states[path]; !seen {
		return
	}
	delete(t.states, path)
	t.forgotten[path] = struct{}{}
}

func (t *Tailer) ForgetAll() {
	t.mu.Lock()
	defer t.mu.Unlock()

	for path := range t.states {
		t.forgotten[path] = struct{}{}
	}
	clear(t.states)
}

func (t *Tailer) startOffset(path string, info os.FileInfo) (int64, bool) {
	prev, seen := t.states[path]
	if !seen {
		return 0, t.takeForgotten(path)
	}
	if !os.SameFile(prev.info, info) || info.Size() < prev.offset {
		return 0, true
	}
	return prev.offset, false
}

func (t *Tailer) takeForgotten(path string) bool {
	_, forgotten := t.forgotten[path]
	delete(t.forgotten, path)
	return forgotten
}
