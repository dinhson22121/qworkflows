package infrastructure

import (
	"os"
	"path/filepath"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

var _ application.TranscriptLoader = FileTranscriptLoader{}

type FileTranscriptLoader struct {
	SandboxesDir string
}

func (l FileTranscriptLoader) LoadMessages(sandbox, path string) ([]domain.Message, error) {
	file, err := l.open(sandbox, path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	tmp := domain.NewLead("", "")
	apply := func(line []byte) {
		if entry, ok := domain.ParseEntry(line); ok {
			tmp.ApplyEntry(entry)
		}
	}
	_, err = streamLines(file, 0, func(line []byte) {
		terminated := tmp.LastSeq()
		apply(line)
		markUnterminated(tmp.Messages, terminated)
	}, func(line []byte, _ int64) { apply(line) })
	if err != nil {
		return nil, err
	}
	return tmp.Messages, nil
}

func markUnterminated(messages []domain.Message, afterSeq int64) {
	for i := len(messages) - 1; i >= 0 && messages[i].Seq > afterSeq; i-- {
		messages[i].Unterminated = true
	}
}

func (l FileTranscriptLoader) stat(sandbox, path string) (fileStamp, error) {
	file, err := l.open(sandbox, path)
	if err != nil {
		return fileStamp{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fileStamp{}, err
	}
	return fileStamp{size: info.Size(), modTime: info.ModTime()}, nil
}

func (l FileTranscriptLoader) open(sandbox, path string) (*os.File, error) {
	if sandbox == "" {
		return openRegularFile(path)
	}
	return openInside(filepath.Join(l.SandboxesDir, sandbox), path)
}
