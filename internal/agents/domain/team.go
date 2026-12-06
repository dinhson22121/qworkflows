package domain

import (
	"path"
	"slices"
)

const (
	TeamLead  = "lead"
	TeamOther = "other"
	TeamQgate = "qgate"
)

type TeamRule struct {
	Pattern string
	Team    string
}

type TeamResolver struct {
	rules []TeamRule
}

func NewTeamResolver(rules []TeamRule) TeamResolver {
	return TeamResolver{rules: slices.Clone(rules)}
}

func (r TeamResolver) Resolve(agentType string) string {
	if agentType == "" {
		return TeamOther
	}
	for _, rule := range r.rules {
		if matchesPattern(rule.Pattern, agentType) {
			return rule.Team
		}
	}
	return TeamOther
}

func matchesPattern(pattern, agentType string) bool {
	matched, err := path.Match(pattern, agentType)
	return err == nil && matched
}
