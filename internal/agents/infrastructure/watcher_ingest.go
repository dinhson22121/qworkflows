package infrastructure

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	maxMetaBytes   = 1 << 20
	metaRank       = 0
	transcriptRank = 1
)

var errMetaTooLarge = errors.New("meta file exceeds size limit")

func (w *Watcher) ingestTree(dir string) {
	recent, stale := splitByAge(w.listFiles(dir), w.cutoff())
	w.skipStale(stale)
	w.ingest(recent)
}

func (w *Watcher) skipStale(paths []string) {
	for _, path := range paths {
		source, ok := w.classify(path)
		if !ok || source.Kind == domain.SourceSubagentMeta {
			continue
		}
		w.seekStale(path)
	}
}

func (w *Watcher) seekStale(path string) {
	file, err := w.open(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			w.logf("skip stale transcript %s: %v", path, err)
		}
		return
	}
	defer file.Close()
	if err := w.Tailer.SeekToEnd(path, file); err != nil {
		w.logf("skip stale transcript %s: %v", path, err)
	}
}

func (w *Watcher) ingest(paths []string) {
	slices.SortStableFunc(paths, func(a, b string) int {
		return cmp.Compare(w.ingestRank(a), w.ingestRank(b))
	})
	for _, path := range paths {
		w.handle(path)
	}
}

func (w *Watcher) ingestRank(path string) int {
	if source, ok := w.classify(path); ok && source.Kind == domain.SourceSubagentMeta {
		return metaRank
	}
	return transcriptRank
}

func (w *Watcher) classify(path string) (domain.Source, bool) {
	classify := w.Classify
	if classify == nil {
		classify = domain.ClassifySource
	}
	source, ok := classify(w.Root, path)
	if ok && w.Sandbox != "" {
		source = source.InSandbox(w.Sandbox)
	}
	return source, ok
}

func (w *Watcher) handle(path string) {
	source, ok := w.classify(path)
	if !ok {
		return
	}
	file, err := w.open(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			w.logf("skip %s: %v", path, err)
		}
		return
	}
	defer file.Close()
	if source.Kind == domain.SourceSubagentMeta {
		w.ingestMeta(source, path, file)
		return
	}
	w.ingestTranscript(source, path, file)
}

func (w *Watcher) open(path string) (*os.File, error) {
	if w.Sandbox == "" {
		return openRegularFile(path)
	}
	return openInside(w.Root, path)
}

func (w *Watcher) ingestMeta(source domain.Source, path string, file *os.File) {
	data, err := readMeta(file)
	if err != nil {
		w.logf("skip meta file %s: %v", path, err)
		return
	}
	if err := w.Meta.Execute(source, data); err != nil {
		w.logf("ingest meta file %s: %v", path, err)
	}
}

func (w *Watcher) ingestTranscript(source domain.Source, path string, file *os.File) {
	err := w.Tailer.ReadBatches(path, file, w.batchBytes(), func(lines [][]byte, reset, more bool) {
		w.Transcripts.Execute(application.IngestInput{Source: source, Path: path, Lines: lines, Reset: reset, More: more})
	})
	if err != nil {
		w.logf("read transcript %s: %v", path, err)
	}
}

func readMeta(file *os.File) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(file, maxMetaBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read meta file: %w", err)
	}
	if len(data) > maxMetaBytes {
		return nil, errMetaTooLarge
	}
	return data, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (w *Watcher) isDirEntry(path string) bool {
	info, err := w.statEntry(path)
	return err == nil && info.IsDir()
}

func (w *Watcher) statEntry(path string) (fs.FileInfo, error) {
	if w.Sandbox == "" {
		return os.Stat(path)
	}
	return os.Lstat(path)
}
