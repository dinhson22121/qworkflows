package infrastructure

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

const maxHistoryLineBytes = 8 << 20

var _ application.WorkspaceLocator = (*AgyWorkspaces)(nil)

// AgyWorkspaces reads the prompt history of agy, the only file that names the folder of a conversation.
type AgyWorkspaces struct {
	HistoryPath string

	mu      sync.Mutex
	stamp   fileStamp
	folders map[string]string
}

func (w *AgyWorkspaces) Workspace(sessionID string) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	info, err := os.Stat(w.HistoryPath)
	if err != nil {
		return ""
	}
	stamp := fileStamp{size: info.Size(), modTime: info.ModTime()}
	if w.folders == nil || stamp != w.stamp {
		w.folders = readWorkspaces(w.HistoryPath)
		w.stamp = stamp
	}
	return w.folders[sessionID]
}

func readWorkspaces(path string) map[string]string {
	folders := map[string]string{}
	file, err := os.Open(path)
	if err != nil {
		return folders
	}
	defer file.Close()
	eachBoundedLine(bufio.NewReader(file), func(line []byte) {
		var row struct {
			ConversationID string `json:"conversationId"`
			Workspace      string `json:"workspace"`
		}
		if json.Unmarshal(line, &row) == nil && row.ConversationID != "" && filepath.IsAbs(row.Workspace) {
			folders[row.ConversationID] = row.Workspace
		}
	})
	return folders
}

func eachBoundedLine(reader *bufio.Reader, visit func(line []byte)) {
	var line []byte
	tooLong := false
	for {
		chunk, err := reader.ReadSlice('\n')
		if !tooLong {
			if len(line)+len(chunk) > maxHistoryLineBytes {
				tooLong, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case err == nil:
			if !tooLong {
				visit(line)
			}
			line, tooLong = line[:0], false
		default:
			if !tooLong && len(line) > 0 {
				visit(line)
			}
			return
		}
	}
}
