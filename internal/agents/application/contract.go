package application

import "github.com/dinhson22121/qworkflows/internal/agents/domain"

type (
	TokenUsage = domain.TokenUsage
	UsageRate  = domain.UsageRate
)

func ModelFamily(model string) string { return domain.ModelFamily(model) }

func ModelDisplayName(model string) string { return domain.ModelDisplayName(model) }

func Redact(text string) string { return domain.Redact(text) }

const (
	ToolClaudeCode = domain.ToolClaudeCode
	ToolAgy        = domain.ToolAgy

	LocalDayLayout = domain.LocalDayLayout

	KindLead     = string(domain.KindLead)
	KindSubagent = string(domain.KindSubagent)

	StatusRunning  = string(domain.StatusRunning)
	StatusFinished = string(domain.StatusFinished)

	ActivityThinking = string(domain.ActivityThinking)
	ActivityWaiting  = string(domain.ActivityWaiting)
	ActivityReplied  = string(domain.ActivityReplied)

	FamilyOpus   = domain.FamilyOpus
	FamilySonnet = domain.FamilySonnet
	FamilyHaiku  = domain.FamilyHaiku
	FamilyFable  = domain.FamilyFable
	FamilyMythos = domain.FamilyMythos
	FamilyGemini = domain.FamilyGemini
	FamilyOther  = domain.FamilyOther
)
