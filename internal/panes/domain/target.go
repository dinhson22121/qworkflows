package domain

const (
	ToolClaudeCode = "claude_code"
	ToolAgy        = "agy"
)

type Target struct {
	PaneID     string
	Name       string
	PanePID    int
	SessionPID int
	Command    string
	Tool       string
}
