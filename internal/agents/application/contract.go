package application

import "github.com/dinhson22121/qworkflows/internal/agents/domain"

type TokenUsage = domain.TokenUsage

const (
	KindLead     = string(domain.KindLead)
	KindSubagent = string(domain.KindSubagent)

	StatusRunning  = string(domain.StatusRunning)
	StatusFinished = string(domain.StatusFinished)

	TeamLead  = domain.TeamLead
	TeamOther = domain.TeamOther
	TeamQgate = domain.TeamQgate

	FamilyOpus   = domain.FamilyOpus
	FamilySonnet = domain.FamilySonnet
	FamilyHaiku  = domain.FamilyHaiku
	FamilyOther  = domain.FamilyOther
)

func ModelFamily(model string) string {
	return domain.ModelFamily(model)
}
