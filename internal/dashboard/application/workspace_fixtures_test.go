package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

type fakeLimits struct {
	limits domain.UsageLimits
	err    error
}

func (f fakeLimits) Load() (domain.UsageLimits, error) {
	return f.limits, f.err
}

func demoLead(id string, status agentsdomain.Status, last time.Time) agentsapp.Summary {
	return agentsapp.Summary{
		ID:           id,
		Kind:         string(agentsdomain.KindLead),
		Project:      "demo",
		Team:         "lead",
		Model:        "claude-opus-5",
		ModelFamily:  agentsdomain.FamilyOpus,
		Status:       string(status),
		FirstSeen:    testNow.Add(-time.Hour),
		LastActivity: last,
	}
}

func demoSub(id, parent string, status agentsdomain.Status, first, last time.Time) agentsapp.Summary {
	return agentsapp.Summary{
		ID:           id,
		ParentID:     parent,
		Kind:         string(agentsdomain.KindSubagent),
		Project:      "demo",
		Team:         "dev",
		AgentType:    "dev-agent",
		Model:        "claude-sonnet-5",
		ModelFamily:  agentsdomain.FamilySonnet,
		Status:       string(status),
		FirstSeen:    first,
		LastActivity: last,
	}
}
