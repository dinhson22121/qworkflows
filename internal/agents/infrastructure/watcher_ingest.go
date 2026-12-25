package infrastructure

import (
	"cmp"
	"context"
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
	maxMetaBytes         = 1 << 20
	compactSizeThreshold = 512 << 10
	metaRank             = 0
	transcriptRank       = 1
)

var errMetaTooLarge = errors.New("meta file exceeds size limit")

func (w *Watcher) ingestTree(ctx context.Context, dir string) {
	recent, stale := splitByAge(w.listFiles(dir), w.cutoff())
	w.skipStale(stale)
	w.ingest(ctx, recent)
}

func (w *Watcher) skipStale(files []fileEntry) {
	for _, file := range files {
		source, ok := w.classify(file.path)
		if !ok || source.Kind == domain.SourceSubagentMeta {
			continue
		}
		w.seekStale(file.path)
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

func (w *Watcher) ingest(ctx context.Context, files []fileEntry) {
	slices.SortStableFunc(files, func(a, b fileEntry) int {
		if r := cmp.Compare(w.ingestRank(a.path), w.ingestRank(b.path)); r != 0 {
			return r
		}
		return b.modTime.Compare(a.modTime)
	})
	totalBytes := sumFileSizes(files)
	if w.Reading != nil && totalBytes > 0 {
		w.Reading.Begin(totalBytes)
		defer w.Reading.Finish()
	}
	for _, file := range files {
		if ctx.Err() != nil {
			return
		}
		w.handleFile(file.path, w.isCompactOnly(file))
		if w.Reading != nil && totalBytes > 0 {
			w.Reading.Advance(file.size)
		}
	}
}

func sumFileSizes(files []fileEntry) int64 {
	var total int64
	for _, f := range files {
		if f.size > 0 {
			total += f.size
		}
	}
	return total
}

func (w *Watcher) isCompactOnly(file fileEntry) bool {
	if w.CompactAfter <= 0 {
		return false
	}
	if !file.modTime.IsZero() && w.now().Sub(file.modTime) > w.CompactAfter {
		return true
	}
	return file.size > compactSizeThreshold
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
	w.handleFile(path, false)
}

func (w *Watcher) handleFile(path string, compactOnly bool) {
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
	w.ingestTranscriptMode(source, path, file, compactOnly)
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
	w.ingestTranscriptMode(source, path, file, false)
}

func (w *Watcher) ingestTranscriptMode(source domain.Source, path string, file *os.File, compactOnly bool) {
	if w.tryRestoreSnapshot(path, file) {
		return
	}
	err := w.Tailer.ReadBatches(path, file, w.batchBytes(), func(lines [][]byte, reset, more bool) {
		w.Transcripts.Execute(application.IngestInput{Source: source, Path: path, Lines: lines, Reset: reset, More: more, CompactOnly: compactOnly})
	})
	if err != nil {
		w.logf("read transcript %s: %v", path, err)
		return
	}
	w.recordSnapshot(source, path, file)
}

func (w *Watcher) tryRestoreSnapshot(path string, file *os.File) bool {
	if w.Snapshots == nil || w.Restore == nil {
		return false
	}
	if _, tracked := w.Tailer.Offset(path); tracked {
		return false
	}
	snap, ok := w.Snapshots.Lookup(path)
	if !ok || snap.Offset <= 0 {
		return false
	}
	info, err := file.Stat()
	if err != nil || info.Size() < snap.Offset {
		return false
	}
	head, tail, err := HashFileRange(file, snap.Offset)
	if err != nil || head != snap.HeadHash || tail != snap.TailHash {
		return false
	}
	w.Restore.Execute(snap.Agent)
	w.Tailer.Seed(path, snap.Offset, info)
	w.Snapshots.Record(path, snap.Agent.ID, snap.Offset, info.Size(), head, tail)
	return info.Size() == snap.Offset
}

func (w *Watcher) recordSnapshot(source domain.Source, path string, file *os.File) {
	if w.Snapshots == nil {
		return
	}
	offset, ok := w.Tailer.Offset(path)
	if !ok || offset <= 0 {
		return
	}
	info, err := file.Stat()
	if err != nil {
		return
	}
	head, tail, err := HashFileRange(file, offset)
	if err != nil {
		return
	}
	agentID := source.SessionID
	if source.Kind == domain.SourceSubagent {
		agentID = source.AgentID
	}
	w.Snapshots.Record(path, agentID, offset, info.Size(), head, tail)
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
