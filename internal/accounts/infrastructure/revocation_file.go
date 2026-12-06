package infrastructure

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	revocationsFileMode = 0o600
	revocationsDirMode  = 0o700
)

type revocationRecord struct {
	ID        string    `json:"id"`
	ExpiresAt time.Time `json:"expires_at"`
}

func loadRevocations(path string, now time.Time) (map[string]time.Time, error) {
	entries := map[string]time.Time{}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return entries, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open revocations file: %w", err)
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		if record, live := parseRevocation(line, now); live {
			entries[record.ID] = record.ExpiresAt
		}
		if errors.Is(readErr, io.EOF) {
			return entries, nil
		}
		if readErr != nil {
			return nil, fmt.Errorf("read revocations file: %w", readErr)
		}
	}
}

func parseRevocation(line []byte, now time.Time) (revocationRecord, bool) {
	var record revocationRecord
	if err := json.Unmarshal(line, &record); err != nil || record.ID == "" {
		return revocationRecord{}, false
	}
	return record, now.Before(record.ExpiresAt)
}

func compactRevocations(path string, entries map[string]time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), revocationsDirMode); err != nil {
		return fmt.Errorf("create revocations dir: %w", err)
	}
	return replaceFile(path, func(file *os.File) error {
		return writeRevocationLines(file, entries)
	})
}

func writeRevocationLines(file *os.File, entries map[string]time.Time) error {
	encoder := json.NewEncoder(file)
	for _, id := range slices.Sorted(maps.Keys(entries)) {
		if err := encoder.Encode(revocationRecord{ID: id, ExpiresAt: entries[id]}); err != nil {
			return fmt.Errorf("write revocation record: %w", err)
		}
	}
	return nil
}

func replaceFile(path string, write func(*os.File) error) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp revocations file: %w", err)
	}
	if err := writeAndSync(temp, write); err != nil {
		_ = os.Remove(temp.Name())
		return err
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		_ = os.Remove(temp.Name())
		return fmt.Errorf("replace revocations file: %w", err)
	}
	return syncDir(dir)
}

func writeAndSync(file *os.File, write func(*os.File) error) error {
	if err := write(file); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync revocations file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close revocations file: %w", err)
	}
	return nil
}

func syncDir(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("open revocations dir: %w", err)
	}
	if err := handle.Sync(); err != nil {
		_ = handle.Close()
		return fmt.Errorf("sync revocations dir: %w", err)
	}
	return handle.Close()
}

func appendRevocation(path string, record revocationRecord) error {
	line, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal revocation record: %w", err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_RDWR|os.O_CREATE, revocationsFileMode)
	if err != nil {
		return fmt.Errorf("open revocations file: %w", err)
	}
	prefix, err := tornTailPrefix(file)
	if err != nil {
		_ = file.Close()
		return err
	}
	return writeAndSync(file, func(f *os.File) error {
		if _, err := f.Write(append(append(prefix, line...), '\n')); err != nil {
			return fmt.Errorf("append revocation record: %w", err)
		}
		return nil
	})
}

func tornTailPrefix(file *os.File) ([]byte, error) {
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat revocations file: %w", err)
	}
	if info.Size() == 0 {
		return nil, nil
	}
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, info.Size()-1); err != nil {
		return nil, fmt.Errorf("read revocations tail: %w", err)
	}
	if last[0] == '\n' {
		return nil, nil
	}
	return []byte{'\n'}, nil
}
