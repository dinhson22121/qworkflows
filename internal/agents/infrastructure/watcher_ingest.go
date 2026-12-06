package infrastructure

import (
	"cmp"
	"fmt"
	"io"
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

func (w *Watcher) ingest(paths []string) {
	slices.SortStableFunc(paths, func(a, b string) int {
		return cmp.Compare(w.ingestRank(a), w.ingestRank(b))
	})
	for _, path := range paths {
		w.handle(path)
	}
}

func (w *Watcher) ingestRank(path string) int {
	if source, ok := domain.ClassifySource(w.Root, path); ok && source.Kind == domain.SourceSubagentMeta {
		return metaRank
	}
	return transcriptRank
}

func (w *Watcher) handle(path string) {
	source, ok := domain.ClassifySource(w.Root, path)
	if !ok {
		return
	}
	if source.Kind == domain.SourceSubagentMeta {
		w.ingestMeta(source, path)
		return
	}
	w.ingestTranscript(source, path)
}

func (w *Watcher) ingestMeta(source domain.Source, path string) {
	data, err := readLimited(path, maxMetaBytes)
	if err != nil {
		return
	}
	_ = w.Meta.Execute(source, data)
}

func (w *Watcher) ingestTranscript(source domain.Source, path string) {
	lines, reset, err := w.Tailer.Read(path)
	if err != nil || (len(lines) == 0 && !reset) {
		return
	}
	w.Transcripts.Execute(application.IngestInput{Source: source, Lines: lines, Reset: reset})
}

func readLimited(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open meta file: %w", err)
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit))
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
