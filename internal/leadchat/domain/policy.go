package domain

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	reasonReadOnlyTool   = "read-only tool"
	reasonReadOutside    = "reads outside project"
	reasonReadGit        = "reads .git directory requires approval"
	reasonSecretRead     = "reads secret-looking file requires approval"
	reasonGlobPath       = "glob characters in path require approval"
	reasonWriteMissing   = "write target path missing"
	reasonWriteOutside   = "write outside project directory"
	reasonWriteGit       = "write into .git directory"
	reasonWriteInside    = "write inside project requires approval"
	reasonExternal       = "outbound or external tool requires approval"
	reasonUnknown        = "unknown tool requires approval"
	mcpToolPrefix        = "mcp__"
	parentSegment        = ".."
	homePrefix           = "~"
	grepTool             = "Grep"
	reasonUnscopedSearch = "search is not limited to a single file and may read secrets"
)

var (
	readOnlyTools     = toSet("Read", "Glob", "Grep", "LS", "NotebookRead", "TodoWrite", "Task", "Agent", "ToolSearch", "AskUserQuestion")
	writeTools        = toSet("Write", "Edit", "MultiEdit", "NotebookEdit")
	externalTools     = toSet("WebFetch", "WebSearch")
	readPathKeys      = []string{"file_path", "path", "notebook_path"}
	searchPatternKeys = []string{"pattern", "glob"}
	globPatternKey    = "glob"
	writePathKeys     = []string{"file_path", "notebook_path"}
)

func Classify(req ToolRequest, projectDir string) Verdict {
	switch {
	case readOnlyTools[req.ToolName]:
		return classifyReadTool(req.ToolName, req.Input, projectDir)
	case writeTools[req.ToolName]:
		return classifyWrite(req.Input, projectDir)
	case req.ToolName == bashTool:
		return classifyBash(req.Input, projectDir)
	case externalTools[req.ToolName] || strings.HasPrefix(req.ToolName, mcpToolPrefix):
		return ask(reasonExternal)
	default:
		return ask(reasonUnknown)
	}
}

func classifyReadTool(tool string, input map[string]any, projectDir string) Verdict {
	if tool == grepTool && !isScopedToFile(input, projectDir) {
		return ask(reasonUnscopedSearch)
	}
	for _, key := range readPathKeys {
		raw, present := input[key]
		if !present {
			continue
		}
		path, isString := raw.(string)
		if !isString {
			return ask(reasonReadOutside)
		}
		if reason := readPathReason(path, projectDir); reason != "" {
			return ask(reason)
		}
	}
	for _, key := range searchPatternKeys {
		if pattern, ok := input[key].(string); ok {
			if reason := patternReason(key, pattern); reason != "" {
				return ask(reason)
			}
		}
	}
	return allow(reasonReadOnlyTool)
}

func readPathReason(path, projectDir string) string {
	if path == "" {
		return ""
	}
	if hasGlobChars(path) {
		return reasonGlobPath
	}
	resolved, inside := resolveInside(path, projectDir)
	switch {
	case !inside:
		return reasonReadOutside
	case hasSegment(resolved.rel, gitDirName):
		return reasonReadGit
	case isSecretPath(resolved.rel):
		return reasonSecretRead
	default:
		return ""
	}
}

func patternReason(key, pattern string) string {
	switch {
	case isEscapingPattern(pattern):
		return reasonReadOutside
	case hasSegment(pattern, gitDirName):
		return reasonReadGit
	case key == globPatternKey && isSecretPath(pattern):
		return reasonSecretRead
	default:
		return ""
	}
}

func isEscapingPattern(pattern string) bool {
	return strings.HasPrefix(pattern, homePrefix) || strings.HasPrefix(pattern, "/") ||
		filepath.IsAbs(pattern) || hasSegment(pattern, parentSegment)
}

func classifyWrite(input map[string]any, projectDir string) Verdict {
	path := filePathInput(input)
	if path == "" {
		return deny(reasonWriteMissing)
	}
	resolved, inside := resolveInside(path, projectDir)
	switch {
	case !inside:
		return deny(reasonWriteOutside)
	case hasSegment(resolved.rel, gitDirName):
		return deny(reasonWriteGit)
	case hasGlobChars(path):
		return ask(reasonGlobPath)
	default:
		return ask(reasonWriteInside)
	}
}

func filePathInput(input map[string]any) string {
	for _, key := range writePathKeys {
		if path, ok := input[key].(string); ok && path != "" {
			return path
		}
	}
	return ""
}

func allow(reason string) Verdict {
	return Verdict{Decision: DecisionAllow, Reason: reason}
}

func ask(reason string) Verdict {
	return Verdict{Decision: DecisionAsk, Reason: reason}
}

func deny(reason string) Verdict {
	return Verdict{Decision: DecisionDeny, Reason: reason}
}

func toSet(items ...string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		set[item] = true
	}
	return set
}

func isScopedToFile(input map[string]any, projectDir string) bool {
	path, ok := input["path"].(string)
	if !ok || path == "" {
		return false
	}
	resolved := path
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(projectDir, resolved)
	}
	info, err := os.Stat(resolved)
	return err == nil && info.Mode().IsRegular()
}
