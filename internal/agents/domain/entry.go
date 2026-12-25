package domain

import "time"

type BlockKind string

const (
	BlockText       BlockKind = "text"
	BlockToolUse    BlockKind = "tool_use"
	BlockToolResult BlockKind = "tool_result"
)

type Block struct {
	Kind      BlockKind
	Text      string
	ToolName  string
	ToolUseID string
	Activity  ActivityKind
	Detail    string
	IsError   bool
}

type Entry struct {
	Role      string
	MessageID string
	Model     string
	Cwd       string
	GitBranch string
	Timestamp time.Time
	Usage     *TokenUsage
	Fast      bool
	Blocks    []Block

	Request      string
	SessionTitle string
	Renamed      bool

	StopReason  string
	StartsTurn  bool
	EndsTurn    bool
	Interrupted bool
}
