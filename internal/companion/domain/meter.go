package domain

import (
	"fmt"
	"time"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type Turn struct {
	Role       Role
	Content    string
	ToolCallID string
	ToolName   string
}

type Usage struct {
	ContextTokens int64
	InputTokens   int64
	OutputTokens  int64
	CachedTokens  int64
	CostUSD       float64
	Elapsed       time.Duration

	CacheCreationTokens int64
}

func (u Usage) TotalTokens() int64 {
	return max(u.InputTokens, 0) + max(u.CacheCreationTokens, 0) + max(u.CachedTokens, 0) + max(u.OutputTokens, 0)
}

type Meter struct {
	Steps         int
	ContextTokens int64
	InputTokens   int64
	OutputTokens  int64
	CachedTokens  int64
	CostUSD       float64
	Elapsed       time.Duration

	CacheCreationTokens int64
}

func (m *Meter) Add(u Usage) {
	m.Steps++
	if u.ContextTokens > m.ContextTokens {
		m.ContextTokens = u.ContextTokens
	}
	m.InputTokens += max(u.InputTokens, 0)
	m.OutputTokens += max(u.OutputTokens, 0)
	m.CachedTokens += max(u.CachedTokens, 0)
	m.CacheCreationTokens += max(u.CacheCreationTokens, 0)
	if u.CostUSD > 0 {
		m.CostUSD += u.CostUSD
	}
	if u.Elapsed > 0 {
		m.Elapsed += u.Elapsed
	}
}

func (m Meter) TotalTokens() int64 {
	return m.InputTokens + m.CacheCreationTokens + m.CachedTokens + m.OutputTokens
}

func (m Meter) Summary() string {
	return fmt.Sprintf(
		"steps=%d ctx=%d in=%d out=%d cached=%d cost=$%.4f elapsed=%dms",
		m.Steps, m.ContextTokens, m.InputTokens, m.OutputTokens, m.CachedTokens, m.CostUSD, m.Elapsed.Milliseconds(),
	)
}
