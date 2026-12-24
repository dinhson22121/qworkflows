package domain

import "time"

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

type Message struct {
	Seq       int64
	Role      string
	Text      string
	ToolName  string
	ToolUseID string
	Result    string
	HasResult bool
	IsError   bool
	Time      time.Time

	Unterminated bool
}
