package domain

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
)

const (
	sandboxScopePrefix = "sb-"
	sandboxScopeBytes  = 6
	sandboxIDSeparator = "."
)

// InSandbox scopes the ids, so a sandbox cannot write into the sessions of another source.
func (s Source) InSandbox(name string) Source {
	sum := sha256.Sum256([]byte(name))
	scope := sandboxScopePrefix + hex.EncodeToString(sum[:sandboxScopeBytes]) + sandboxIDSeparator
	s.Sandbox = name
	s.SessionID = scope + s.SessionID
	if s.AgentID != "" {
		s.AgentID = scope + s.AgentID
	}
	return s
}

func NewAgent(source Source) *Agent {
	agent := NewSubagent(source.AgentID, source.SessionID, source.ProjectDir)
	if source.Kind == SourceMain {
		agent = NewLead(source.SessionID, source.ProjectDir)
	}
	agent.Sandbox = source.Sandbox
	agent.Tool = cmp.Or(source.Tool, ToolClaudeCode)
	return agent
}
