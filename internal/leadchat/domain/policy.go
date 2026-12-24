package domain

import (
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
	globTool             = "Glob"
	reasonUnscopedSearch = "search is not limited to a single file and may read secrets"
	reasonAmbiguousPaths = "ambiguous path inputs"
	reasonPathMissing    = "target path missing"
	reasonHiddenChars    = "input contains hidden or control characters requires approval"
	reasonUnknownParam   = "input has parameters outside the known set requires approval"
)

var (
	autoAllowParams = map[string]map[string]bool{
		"Read":            toSet("file_path", "offset", "limit"),
		"Glob":            toSet("pattern", "path"),
		"Grep":            toSet("pattern", "path", "glob", "type", "output_mode", "-i", "-n", "-A", "-B", "-C", "multiline", "head_limit"),
		"LS":              toSet("path"),
		"NotebookRead":    toSet("notebook_path"),
		"TodoWrite":       toSet("todos"),
		"ToolSearch":      toSet("query", "max_results"),
		"AskUserQuestion": toSet("questions", "answers"),
		bashTool:          toSet(commandInputKey, "description", "timeout"),
	}
	readOnlyTools     = toSet("Read", "Glob", "Grep", "LS", "NotebookRead", "TodoWrite", "ToolSearch", "AskUserQuestion")
	writeTools        = toSet("Write", "Edit", "MultiEdit", "NotebookEdit")
	externalTools     = toSet("WebFetch", "WebSearch")
	searchPatternKeys = []string{"pattern", "glob"}
	globPatternKey    = "glob"
	pathLikeKeys      = []string{"file_path", "notebook_path", "path"}
	toolPathKeys      = map[string]string{
		"Read":         "file_path",
		"Write":        "file_path",
		"Edit":         "file_path",
		"MultiEdit":    "file_path",
		"NotebookRead": "notebook_path",
		"NotebookEdit": "notebook_path",
		"Grep":         "path",
		"Glob":         "path",
		"LS":           "path",
	}
)

func Classify(req ToolRequest, projectDir string) Verdict {
	verdict := classifyByTool(req, projectDir)
	if verdict.Decision != DecisionAllow {
		return verdict
	}
	if containsHiddenChars(req.Input) {
		return ask(reasonHiddenChars)
	}
	if hasUnknownParam(req) {
		return ask(reasonUnknownParam)
	}
	return verdict
}

func hasUnknownParam(req ToolRequest) bool {
	known := autoAllowParams[req.ToolName]
	for key := range req.Input {
		if !known[key] {
			return true
		}
	}
	return false
}

func classifyByTool(req ToolRequest, projectDir string) Verdict {
	switch {
	case readOnlyTools[req.ToolName]:
		return classifyReadTool(req.ToolName, req.Input, projectDir)
	case writeTools[req.ToolName]:
		return classifyWrite(req.ToolName, req.Input, projectDir)
	case req.ToolName == bashTool:
		return classifyBash(req.Input, projectDir)
	case externalTools[req.ToolName] || strings.HasPrefix(req.ToolName, mcpToolPrefix):
		return ask(reasonExternal)
	default:
		return ask(reasonUnknown)
	}
}

func classifyReadTool(tool string, input map[string]any, projectDir string) Verdict {
	if reason := pathKeyReason(tool, input); reason != "" {
		return deny(reason)
	}
	if tool == grepTool && !isScopedToFile(input, projectDir) {
		return ask(reasonUnscopedSearch)
	}
	if reason := readTargetReason(tool, input, projectDir); reason != "" {
		return ask(reason)
	}
	for _, key := range searchPatternKeys {
		if pattern, ok := input[key].(string); ok {
			if reason := patternReason(tool, key, pattern); reason != "" {
				return ask(reason)
			}
		}
	}
	return allow(reasonReadOnlyTool)
}

func readTargetReason(tool string, input map[string]any, projectDir string) string {
	raw, present := input[toolPathKeys[tool]]
	if !present {
		return ""
	}
	path, isString := raw.(string)
	if !isString {
		return reasonReadOutside
	}
	return readPathReason(path, projectDir)
}

func pathKeyReason(tool string, input map[string]any) string {
	present := presentPathKeys(input)
	switch {
	case len(present) > 1:
		return reasonAmbiguousPaths
	case len(present) == 1 && present[0] != toolPathKeys[tool]:
		return reasonPathMissing
	default:
		return ""
	}
}

func presentPathKeys(input map[string]any) []string {
	var present []string
	for _, key := range pathLikeKeys {
		if _, ok := input[key]; ok {
			present = append(present, key)
		}
	}
	return present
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

func patternReason(tool, key, pattern string) string {
	switch {
	case isEscapingPattern(pattern):
		return reasonReadOutside
	case hasSegment(pattern, gitDirName):
		return reasonReadGit
	case (tool == globTool || key == globPatternKey) && isSecretPath(pattern):
		return reasonSecretRead
	default:
		return ""
	}
}

func isEscapingPattern(pattern string) bool {
	return strings.HasPrefix(pattern, homePrefix) || strings.HasPrefix(pattern, "/") ||
		filepath.IsAbs(pattern) || hasSegment(pattern, parentSegment)
}

func classifyWrite(tool string, input map[string]any, projectDir string) Verdict {
	if reason := pathKeyReason(tool, input); reason != "" {
		return deny(reason)
	}
	path := targetPath(tool, input)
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

func targetPath(tool string, input map[string]any) string {
	return stringInput(input, toolPathKeys[tool])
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
	resolved, inside := resolveInside(path, projectDir)
	return inside && isRegularFile(resolved.abs)
}
