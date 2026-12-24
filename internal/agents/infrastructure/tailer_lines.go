package infrastructure

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
)

const (
	maxLineBytes      = 8 << 20
	defaultBatchBytes = 4 << 20
	readBufferBytes   = 64 << 10
	lineTerminators   = "\r\n"
)

func readBatches(file io.ReadSeeker, offset int64, limit int, onBatch func(lines [][]byte, more bool)) (int64, error) {
	if limit <= 0 {
		limit = defaultBatchBytes
	}
	var lines [][]byte
	var batchBytes int
	var delivered, pending int64
	consumed, err := streamLines(file, offset, nil, func(line []byte, end int64) {
		if len(lines) > 0 && batchBytes+len(line) > limit {
			onBatch(lines, true)
			delivered = pending
			lines = nil
			batchBytes = 0
		}
		lines = append(lines, line)
		batchBytes += len(line)
		pending = end
	})
	if err != nil {
		return delivered, err
	}
	if len(lines) > 0 {
		onBatch(lines, false)
	}
	return consumed, nil
}

func streamLines(file io.ReadSeeker, offset int64, onUnterminated func(line []byte), onLine func(line []byte, end int64)) (int64, error) {
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return 0, fmt.Errorf("seek transcript: %w", err)
	}
	reader := bufio.NewReaderSize(file, readBufferBytes)
	var consumed int64
	for {
		line, size, tooLong, err := readLine(reader)
		if errors.Is(err, io.EOF) {
			if onUnterminated != nil && !tooLong && len(line) > 0 {
				onUnterminated(line)
			}
			return consumed, nil
		}
		if err != nil {
			return 0, fmt.Errorf("read transcript: %w", err)
		}
		consumed += size
		if !tooLong && len(line) > 0 {
			onLine(line, consumed)
		}
	}
}

func readLine(reader *bufio.Reader) ([]byte, int64, bool, error) {
	var line []byte
	var size int64
	tooLong := false
	for {
		chunk, err := reader.ReadSlice('\n')
		size += int64(len(chunk))
		if !tooLong {
			if int64(len(line)+len(chunk)) > maxLineBytes {
				tooLong = true
				line = nil
			} else {
				line = append(line, chunk...)
			}
		}
		switch {
		case err == nil:
			return bytes.TrimRight(line, lineTerminators), size, tooLong, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return bytes.TrimRight(line, lineTerminators), size, tooLong, err
		default:
			return nil, 0, false, err
		}
	}
}
