package domain

import "strings"

const (
	reasonReadOnlyTool = "read-only tool"
	reasonReadOutside  = "reads outside project"
	reasonWriteMissing = "write target path missing"
	reasonWriteOutside = "write outside project directory"
	reasonWriteInside  = "write inside project requires approval"
	reasonExternal     = "outbound or external tool requires approval"
	reasonUnknown      = "unknown tool requires approval"
	mcpToolPrefix      = "mcp__"
)

var (
	readOnlyTools = toSet("Read", "Glob", "Grep", "LS", "NotebookRead", "TodoWrite", "Task", "Agent", "ToolSearch", "AskUserQuestion")
	writeTools    = toSet("Write", "Edit", "MultiEdit", "NotebookEdit")
	externalTools = toSet("WebFetch", "WebSearch")
	readPathKeys  = []string{"file_path", "path", "notebook_path"}
	writePathKeys = []string{"file_path", "notebook_path"}
)

func Classify(req ToolRequest, projectDir string) Verdict {
	switch {
	case readOnlyTools[req.ToolName]:
		return classifyRead(req.Input, projectDir)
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

func classifyRead(input map[string]any, projectDir string) Verdict {
	for _, key := range readPathKeys {
		raw, present := input[key]
		if present && !pathInside(raw, projectDir) {
			return ask(reasonReadOutside)
		}
	}
	return allow(reasonReadOnlyTool)
}

func classifyWrite(input map[string]any, projectDir string) Verdict {
	path := filePathInput(input)
	switch {
	case path == "":
		return deny(reasonWriteMissing)
	case !insideProject(path, projectDir):
		return deny(reasonWriteOutside)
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

func pathInside(raw any, projectDir string) bool {
	path, isString := raw.(string)
	if !isString {
		return false
	}
	return path == "" || insideProject(path, projectDir)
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
