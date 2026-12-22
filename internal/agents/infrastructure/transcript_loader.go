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
	lines, _, err := NewTailer().Read(path, file)
	if err != nil {
		return nil, err
	}
	tmp := domain.NewLead("", "")
	for _, line := range lines {
		if entry, ok := domain.ParseEntry(line); ok {
			tmp.ApplyEntry(entry)
		}
	}
	return tmp.Messages, nil
}

func (l FileTranscriptLoader) open(sandbox, path string) (*os.File, error) {
	if sandbox == "" {
		return os.Open(path)
	}
	return openInside(filepath.Join(l.SandboxesDir, sandbox), path)
}
