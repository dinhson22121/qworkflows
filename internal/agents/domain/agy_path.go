package domain

import (
	"path/filepath"
	"strings"
)

const (
	agySystemDir      = ".system_generated"
	agyLogsDir        = "logs"
	agyTranscriptFile = "transcript.jsonl"
	agyMetaExt        = ".json"
	agyPathDepth      = 4
)

// ClassifyAgySource reads <conversation>/.system_generated/{logs/transcript.jsonl,subagents/<id>.json}.
func ClassifyAgySource(root, path string) (Source, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return Source{}, false
	}
	parts := strings.Split(filepath.ToSlash(rel), pathSeparator)
	if len(parts) != agyPathDepth || parts[0] == parentDir || parts[1] != agySystemDir {
		return Source{}, false
	}
	source := Source{Kind: SourceMain, Tool: ToolAgy, ProjectDir: ToolAgy, SessionID: parts[0]}
	if parts[2] == agyLogsDir && parts[3] == agyTranscriptFile {
		return source, true
	}
	agentID, isMeta := strings.CutSuffix(parts[3], agyMetaExt)
	if parts[2] != subagentsDir || !isMeta || agentID == "" {
		return Source{}, false
	}
	source.Kind = SourceSubagentMeta
	source.AgentID = agentID
	return source, true
}

// IsAgyDirWatched keeps the watch away from the thousands of step output folders.
func IsAgyDirWatched(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	parts := strings.Split(filepath.ToSlash(rel), pathSeparator)
	switch len(parts) {
	case 1:
		return true
	case 2:
		return parts[1] == agySystemDir
	case 3:
		return parts[1] == agySystemDir && (parts[2] == agyLogsDir || parts[2] == subagentsDir)
	default:
		return false
	}
}
