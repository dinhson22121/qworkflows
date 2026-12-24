package domain

import (
	"path/filepath"
	"strings"
)

type SourceKind int

const (
	SourceMain SourceKind = iota
	SourceSubagent
	SourceSubagentMeta
)

type Source struct {
	Kind       SourceKind
	ProjectDir string
	SessionID  string
	AgentID    string
	Sandbox    string
	Tool       string
}

const (
	ToolClaudeCode = "claude_code"
	ToolAgy        = "agy"
)

const (
	sessionExt    = ".jsonl"
	metaSuffix    = ".meta.json"
	subagentsDir  = "subagents"
	agentPrefix   = "agent-"
	parentDir     = ".."
	pathSeparator = "/"
	mainDepth     = 2
	subagentDepth = 4
)

func ClassifySource(root, path string) (Source, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return Source{}, false
	}
	slashed := filepath.ToSlash(rel)
	if slashed == parentDir || strings.HasPrefix(slashed, parentDir+pathSeparator) {
		return Source{}, false
	}
	parts := strings.Split(slashed, pathSeparator)
	switch len(parts) {
	case mainDepth:
		return classifyMain(parts)
	case subagentDepth:
		return classifySubagent(parts)
	default:
		return Source{}, false
	}
}

func classifyMain(parts []string) (Source, bool) {
	projectDir, file := parts[0], parts[1]
	sessionID, ok := strings.CutSuffix(file, sessionExt)
	if !ok || projectDir == "" || sessionID == "" {
		return Source{}, false
	}
	return Source{Kind: SourceMain, ProjectDir: projectDir, SessionID: sessionID}, true
}

func classifySubagent(parts []string) (Source, bool) {
	projectDir, sessionID, folder, file := parts[0], parts[1], parts[2], parts[3]
	if folder != subagentsDir || projectDir == "" || sessionID == "" {
		return Source{}, false
	}
	base := Source{ProjectDir: projectDir, SessionID: sessionID}
	if agentID, ok := agentStem(file, metaSuffix); ok {
		base.Kind = SourceSubagentMeta
		base.AgentID = agentID
		return base, true
	}
	if agentID, ok := agentStem(file, sessionExt); ok {
		base.Kind = SourceSubagent
		base.AgentID = agentID
		return base, true
	}
	return Source{}, false
}

func agentStem(file, suffix string) (string, bool) {
	stem, ok := strings.CutSuffix(file, suffix)
	return stem, ok && len(stem) > len(agentPrefix) && strings.HasPrefix(stem, agentPrefix)
}

func ProjectFromDir(dirName string) string {
	trimmed := strings.TrimPrefix(dirName, "-")
	return trimmed[strings.LastIndex(trimmed, "-")+1:]
}
